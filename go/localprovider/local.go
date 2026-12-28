// Package localprovider implements a nexus provider with configs defined in code.
package localprovider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	nexus "github.com/lucasrochagit/nexus/go"
	"github.com/lucasrochagit/nexus/go/internal/config"
)

// Provider provides configs defined in code, so that an application can be
// tested without Redis. Its fields must not be changed while it is in use.
type Provider struct {
	Namespace map[string]any            // configs of the application
	Global    map[string]any            // configs of the global scope
	Scopes    map[string]map[string]any // configs of other scopes, by scope name
}

// Get implements nexus.Provider.
func (p Provider) Get(_ context.Context, group nexus.Group, key string) ([]byte, bool, error) {
	value, found := p.values(group)[key]
	if !found {
		return nil, false, nil
	}
	data, err := encodeConfig(value)
	if err != nil {
		return nil, false, fmt.Errorf("local config %q: %w", key, err)
	}
	return data, true, nil
}

// GetAll implements nexus.Provider.
func (p Provider) GetAll(_ context.Context, group nexus.Group) (map[string][]byte, error) {
	configs := make(map[string][]byte)
	for key, value := range p.values(group) {
		data, err := encodeConfig(value)
		if err != nil {
			return nil, fmt.Errorf("local config %q: %w", key, err)
		}
		configs[key] = data
	}
	return configs, nil
}

// Subscribe implements nexus.Subscriber. The configs never change, so there is nothing
// to notify.
func (p Provider) Subscribe(context.Context, []nexus.Group, func()) error {
	return nil
}

func (p Provider) values(group nexus.Group) map[string]any {
	switch {
	case group.Kind == nexus.GroupNamespace:
		return p.Namespace
	case group.Name == nexus.GlobalScope:
		return p.Global
	default:
		return p.Scopes[group.Name]
	}
}

// encodeConfig returns value as the JSON text of a config. The config type is
// deduced from the JSON that value generates.
func encodeConfig(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}

	var typ config.Type
	switch raw[0] {
	case 'n':
		return nil, errors.New("null is not a valid value")
	case 't', 'f':
		typ = config.TypeBoolean
	case '"':
		typ = config.TypeString
	case '{':
		typ = config.TypeObject
	case '[':
		typ = config.TypeArray
	default:
		typ = config.TypeInteger
		if reflect.ValueOf(value).CanFloat() {
			typ = config.TypeFloat
		}
	}
	return json.Marshal(map[string]any{"type": typ, "value": json.RawMessage(raw)})
}
