package nexus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
)

// LocalProvider provides configs defined in code, so that an application can be
// tested without Redis. Its fields must not be changed while it is in use.
type LocalProvider struct {
	Namespace map[string]any            // configs of the application
	Global    map[string]any            // configs of the global scope
	Scopes    map[string]map[string]any // configs of other scopes, by scope name
}

// Get implements Provider.
func (p LocalProvider) Get(_ context.Context, group Group, key string) ([]byte, bool, error) {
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

// GetAll implements Provider.
func (p LocalProvider) GetAll(_ context.Context, group Group) (map[string][]byte, error) {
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

// Subscribe implements Subscriber. The configs never change, so there is nothing
// to notify.
func (p LocalProvider) Subscribe(context.Context, []Group, func()) error {
	return nil
}

func (p LocalProvider) values(group Group) map[string]any {
	switch {
	case group.Kind == GroupNamespace:
		return p.Namespace
	case group.Name == globalScope:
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

	var typ configType
	switch raw[0] {
	case 'n':
		return nil, errors.New("null is not a valid value")
	case 't', 'f':
		typ = typeBoolean
	case '"':
		typ = typeString
	case '{':
		typ = typeObject
	case '[':
		typ = typeArray
	default:
		typ = typeInteger
		if reflect.ValueOf(value).CanFloat() {
			typ = typeFloat
		}
	}
	return json.Marshal(map[string]any{"type": typ, "value": json.RawMessage(raw)})
}
