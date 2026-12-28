package nexus

import (
	"context"
	"encoding/json"
	"fmt"
)

// Reader reads the configs of a namespace or scope.
//
// If a config does not exist, has another type or cannot be read, the Get
// methods log the reason and return the fallback.
type Reader struct {
	client *Client
	group  Group
}

func (r Reader) GetBool(ctx context.Context, key string, fallback bool) bool {
	return r.read(ctx, key, fallback, func(cfg config) (bool, error) {
		return valueAs[bool](cfg, "boolean")
	})
}

func (r Reader) GetInt(ctx context.Context, key string, fallback int) int {
	return r.read(ctx, key, fallback, func(cfg config) (int, error) {
		n, err := valueAs[int64](cfg, "integer")
		if err == nil && int64(int(n)) != n { // int may have 32 bits
			err = fmt.Errorf("%w: value does not fit int", errTypeMismatch)
		}
		return int(n), err
	})
}

func (r Reader) GetFloat(ctx context.Context, key string, fallback float64) float64 {
	return r.read(ctx, key, fallback, func(cfg config) (float64, error) {
		if n, ok := cfg.value.(int64); ok {
			return float64(n), nil
		}
		return valueAs[float64](cfg, "float")
	})
}

func (r Reader) GetString(ctx context.Context, key string, fallback string) string {
	return r.read(ctx, key, fallback, func(cfg config) (string, error) {
		return valueAs[string](cfg, "string")
	})
}

// GetObject reads an object or array config and decodes it into T, following
// the rules of encoding/json. T is usually inferred from the fallback:
//
//	limits := client.GetObject(ctx, "limits", Limits{MaxItems: 10})
func (r Reader) GetObject[T any](ctx context.Context, key string, fallback T) T {
	return r.read(ctx, key, fallback, func(cfg config) (T, error) {
		var object T
		raw, err := valueAs[json.RawMessage](cfg, "object")
		if err == nil && json.Unmarshal(raw, &object) != nil {
			err = fmt.Errorf("%w: %s does not fit %T", errTypeMismatch, cfg.typ, object)
		}
		return object, err
	})
}

// Get reads a config of any type and converts it to T, following the rules of
// encoding/json. T is inferred from the fallback, so its type matters: with a
// fallback of 1, T is int and a config of 0.5 returns the fallback; with 1.0, T
// is float64.
func (r Reader) Get[T any](ctx context.Context, key string, fallback T) T {
	return r.read(ctx, key, fallback, func(cfg config) (T, error) {
		var value T
		raw, err := json.Marshal(cfg.value)
		if err == nil {
			err = json.Unmarshal(raw, &value)
		}
		if err != nil {
			return value, fmt.Errorf("%w: %s does not fit %T", errTypeMismatch, cfg.typ, value)
		}
		return value, nil
	})
}

// read finds a config and converts it to T. If either step fails, it logs the
// reason and returns fallback.
func (r Reader) read[T any](ctx context.Context, key string, fallback T, convert func(config) (T, error)) T {
	cfg, err := r.client.find(ctx, r.group, key)
	if err == nil {
		var value T
		if value, err = convert(cfg); err == nil {
			return value
		}
	}
	r.client.fallbackLog.add(r.group, key, err)
	return fallback
}

// valueAs returns the config value if its type is T. want is the name of the
// type for the error.
func valueAs[T any](cfg config, want string) (T, error) {
	value, ok := cfg.value.(T)
	if !ok {
		return value, fmt.Errorf("%w: %s config read as %s", errTypeMismatch, cfg.typ, want)
	}
	return value, nil
}
