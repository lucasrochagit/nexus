package nexus

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
)

var (
	_ Provider   = LocalProvider{}
	_ Subscriber = LocalProvider{}

	testNamespace = Group{Kind: GroupNamespace, Name: "checkout-api"}
	testGlobal    = Group{Kind: GroupScope, Name: "global"}
	testPayments  = Group{Kind: GroupScope, Name: "payments"}
)

func TestLocalProviderGet(t *testing.T) {
	provider := LocalProvider{
		Namespace: map[string]any{"key": "from namespace"},
		Global:    map[string]any{"key": "from global"},
		Scopes:    map[string]map[string]any{"payments": {"key": "from payments"}},
	}

	t.Run("Should return the config of the requested group", func(t *testing.T) {
		tests := []struct {
			group Group
			want  string
		}{
			{testNamespace, "from namespace"},
			{testGlobal, "from global"},
			{testPayments, "from payments"},
		}
		for _, test := range tests {
			data, found, err := provider.Get(context.Background(), test.group, "key")
			assert.NoError(t, err)
			assert.True(t, found)

			cfg, err := parseConfig(data)
			assert.NoError(t, err)
			assert.Equal(t, config{typeString, test.want}, cfg)
		}
	})
	t.Run("Should return not found if the config or the group does not exist", func(t *testing.T) {
		_, found, err := provider.Get(context.Background(), testNamespace, "other")
		assert.NoError(t, err)
		assert.False(t, found)

		_, found, err = provider.Get(context.Background(), Group{Kind: GroupScope, Name: "other"}, "key")
		assert.NoError(t, err)
		assert.False(t, found)
	})
	t.Run("Should return an error if the value cannot be a config", func(t *testing.T) {
		provider := LocalProvider{Namespace: map[string]any{"key": nil}}
		_, _, err := provider.Get(context.Background(), testNamespace, "key")
		assert.ErrorContains(t, err, `"key"`)
	})
}

func TestLocalProviderGetAll(t *testing.T) {
	t.Run("Should return all configs of the group", func(t *testing.T) {
		provider := LocalProvider{
			Namespace: map[string]any{"enabled": true, "timeout_ms": 3000},
			Global:    map[string]any{"maintenance": false},
		}
		configs, err := provider.GetAll(context.Background(), testNamespace)
		assert.NoError(t, err)
		assert.Len(t, configs, 2)
		assert.JSONEq(t, `{"type":"boolean","value":true}`, string(configs["enabled"]))
		assert.JSONEq(t, `{"type":"integer","value":3000}`, string(configs["timeout_ms"]))
	})
	t.Run("Should return no configs if the group does not exist", func(t *testing.T) {
		configs, err := LocalProvider{}.GetAll(context.Background(), testPayments)
		assert.NoError(t, err)
		assert.Empty(t, configs)
	})
	t.Run("Should return an error if a value cannot be a config", func(t *testing.T) {
		provider := LocalProvider{Global: map[string]any{"key": func() {}}}
		_, err := provider.GetAll(context.Background(), testGlobal)
		assert.ErrorContains(t, err, `"key"`)
	})
}

func TestEncodeConfig(t *testing.T) {
	type limits struct {
		MaxItems int `json:"max_items"`
	}

	t.Run("Should generate a valid config with the type of the value", func(t *testing.T) {
		tests := []struct {
			value any
			want  config
		}{
			{true, config{typeBoolean, true}},
			{3000, config{typeInteger, int64(3000)}},
			{uint8(1), config{typeInteger, int64(1)}},
			{0.5, config{typeFloat, 0.5}},
			{3.0, config{typeFloat, 3.0}},
			{float32(3), config{typeFloat, 3.0}},
			{"info", config{typeString, "info"}},
			{limits{MaxItems: 10}, config{typeObject, json.RawMessage(`{"max_items":10}`)}},
			{map[string]int{"a": 1}, config{typeObject, json.RawMessage(`{"a":1}`)}},
			{[]string{"pix", "card"}, config{typeArray, json.RawMessage(`["pix","card"]`)}},
		}
		for _, test := range tests {
			data, err := encodeConfig(test.value)
			assert.NoError(t, err)

			cfg, err := parseConfig(data)
			assert.NoError(t, err)
			assert.Equal(t, test.want, cfg)
		}
	})
	t.Run("Should return an error if the value has no JSON form or is null", func(t *testing.T) {
		for _, value := range []any{nil, []string(nil), func() {}} {
			_, err := encodeConfig(value)
			assert.Error(t, err)
		}
	})
}
