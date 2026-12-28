package nexus

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

type limits struct {
	MaxItems int `json:"max_items"`
}

// groupProvider has the configs of each group, as JSON.
type groupProvider map[Group]map[string]string

func (p groupProvider) Get(_ context.Context, group Group, key string) ([]byte, bool, error) {
	data, found := p[group][key]
	return []byte(data), found, nil
}

func (p groupProvider) GetAll(_ context.Context, group Group) (map[string][]byte, error) {
	configs := make(map[string][]byte)
	for key, data := range p[group] {
		configs[key] = []byte(data)
	}
	return configs, nil
}

// forEachMode runs a test in both modes, since they must behave alike.
func forEachMode(t *testing.T, provider Provider, test func(t *testing.T, client *Client)) {
	for name, mode := range map[string]Mode{"memory": ModeMemory, "direct": ModeDirect} {
		t.Run(name, func(t *testing.T) {
			client, _ := newTestClient(t, provider, mode)
			if mode == ModeMemory {
				loadAll(t, client)
			}
			test(t, client)
		})
	}
}

func TestReader(t *testing.T) {
	ctx := context.Background()
	provider := groupProvider{
		testNamespace: {
			"bool":   `{"type":"boolean","value":true}`,
			"int":    `{"type":"integer","value":10}`,
			"float":  `{"type":"float","value":0.5}`,
			"string": `{"type":"string","value":"info"}`,
			"object": `{"type":"object","value":{"max_items":10}}`,
			"array":  `{"type":"array","value":["pix","card"]}`,
			"name":   `{"type":"string","value":"from namespace"}`,
		},
		testGlobal:   {"name": `{"type":"string","value":"from global"}`},
		testPayments: {"name": `{"type":"string","value":"from payments"}`},
		testOrders:   {"name": `{"type":"string","value":"from orders"}`},
	}

	t.Run("Should return the value of the config", func(t *testing.T) {
		forEachMode(t, provider, func(t *testing.T, client *Client) {
			assert.Equal(t, true, client.GetBool(ctx, "bool", false))
			assert.Equal(t, 10, client.GetInt(ctx, "int", 0))
			assert.Equal(t, 0.5, client.GetFloat(ctx, "float", 0))
			assert.Equal(t, 10.0, client.GetFloat(ctx, "int", 0))
			assert.Equal(t, "info", client.GetString(ctx, "string", ""))
			assert.Equal(t, limits{MaxItems: 10}, client.GetObject(ctx, "object", limits{}))
			assert.Equal(t, []string{"pix", "card"}, client.GetObject(ctx, "array", []string{}))
		})
	})
	t.Run("Should return the fallback if the config does not exist", func(t *testing.T) {
		forEachMode(t, provider, func(t *testing.T, client *Client) {
			assert.Equal(t, true, client.GetBool(ctx, "other", true))
			assert.Equal(t, 3, client.GetInt(ctx, "other", 3))
			assert.Equal(t, 0.1, client.GetFloat(ctx, "other", 0.1))
			assert.Equal(t, "warn", client.GetString(ctx, "other", "warn"))
			assert.Equal(t, limits{MaxItems: 5}, client.GetObject(ctx, "other", limits{MaxItems: 5}))
		})
	})
	t.Run("Should return the fallback if the config has another type", func(t *testing.T) {
		forEachMode(t, provider, func(t *testing.T, client *Client) {
			assert.Equal(t, true, client.GetBool(ctx, "string", true))
			assert.Equal(t, 3, client.GetInt(ctx, "float", 3))
			assert.Equal(t, 0.1, client.GetFloat(ctx, "string", 0.1))
			assert.Equal(t, "warn", client.GetString(ctx, "int", "warn"))
			assert.Equal(t, limits{MaxItems: 5}, client.GetObject(ctx, "array", limits{MaxItems: 5}))
			assert.Equal(t, limits{MaxItems: 5}, client.GetObject(ctx, "string", limits{MaxItems: 5}))
		})
	})
	t.Run("Should read each group separately", func(t *testing.T) {
		forEachMode(t, provider, func(t *testing.T, client *Client) {
			assert.Equal(t, "from namespace", client.GetString(ctx, "name", ""))
			assert.Equal(t, "from global", client.Global().GetString(ctx, "name", ""))
			assert.Equal(t, "from payments", client.Scope("payments").GetString(ctx, "name", ""))
			assert.Equal(t, 5, client.Global().GetObject(ctx, "other", 5))
		})
	})
	t.Run("Should return the fallback if the scope was not declared", func(t *testing.T) {
		forEachMode(t, provider, func(t *testing.T, client *Client) {
			assert.Equal(t, "fallback", client.Scope("orders").GetString(ctx, "name", "fallback"))
		})
	})
	t.Run("Should not share a decoded object between reads", func(t *testing.T) {
		forEachMode(t, provider, func(t *testing.T, client *Client) {
			client.GetObject(ctx, "array", []string{})[0] = "changed"
			assert.Equal(t, []string{"pix", "card"}, client.GetObject(ctx, "array", []string{}))
		})
	})
}

func TestReaderGet(t *testing.T) {
	ctx := context.Background()
	provider := groupProvider{testNamespace: {
		"bool":   `{"type":"boolean","value":true}`,
		"int":    `{"type":"integer","value":10}`,
		"big":    `{"type":"integer","value":1099511627776}`,
		"rate":   `{"type":"float","value":0.5}`,
		"whole":  `{"type":"float","value":3.0}`,
		"string": `{"type":"string","value":"a<b"}`,
		"object": `{"type":"object","value":{"max_items":10}}`,
		"array":  `{"type":"array","value":["pix","card"]}`,
	}}

	t.Run("Should return the value with the type of the fallback", func(t *testing.T) {
		forEachMode(t, provider, func(t *testing.T, client *Client) {
			assert.Equal(t, true, client.Get(ctx, "bool", false))
			assert.Equal(t, 10, client.Get(ctx, "int", 0))
			assert.Equal(t, int32(10), client.Get(ctx, "int", int32(0)))
			assert.Equal(t, 10.0, client.Get(ctx, "int", 0.0))
			assert.Equal(t, 0.5, client.Get(ctx, "rate", 1.0))
			assert.Equal(t, 3, client.Get(ctx, "whole", 0))
			assert.Equal(t, "a<b", client.Get(ctx, "string", ""))
			assert.Equal(t, limits{MaxItems: 10}, client.Get(ctx, "object", limits{}))
			assert.Equal(t, []string{"pix", "card"}, client.Get(ctx, "array", []string{}))
			assert.Equal(t, &limits{MaxItems: 10}, client.Get[*limits](ctx, "object", nil))
		})
	})
	t.Run("Should return the fallback if the value does not fit its type", func(t *testing.T) {
		forEachMode(t, provider, func(t *testing.T, client *Client) {
			assert.Equal(t, 1, client.Get(ctx, "rate", 1))
			assert.Equal(t, int32(1), client.Get(ctx, "big", int32(1)))
			assert.Equal(t, "1", client.Get(ctx, "int", "1"))
			assert.Equal(t, 5, client.Get(ctx, "other", 5))
		})
	})
	t.Run("Should log why the value could not be read", func(t *testing.T) {
		client, logs := newTestClient(t, provider, ModeDirect)
		client.Get(ctx, "rate", 1)
		assert.Contains(t, logs.String(), "float does not fit int")
	})
}

func TestReaderLogs(t *testing.T) {
	ctx := context.Background()
	configs := map[string][]byte{
		"string":  []byte(`{"type":"string","value":"hunter2"}`),
		"invalid": []byte(`{"type":"integer","value":"hunter2"}`),
	}

	t.Run("Should log why the fallback was used, without the value", func(t *testing.T) {
		client, logs := newTestClient(t, &stubProvider{configs: configs}, ModeDirect)
		tests := []struct {
			reader Reader
			key    string
			want   string
		}{
			{client.Reader, "other", "config not found"},
			{client.Reader, "string", "string config read as integer"},
			{client.Reader, "invalid", "config is invalid"},
			{client.Scope("orders"), "string", "scope not declared"},
		}
		for _, test := range tests {
			logs.Reset()
			assert.Equal(t, 3, test.reader.GetInt(ctx, test.key, 3))
			assert.Contains(t, logs.String(), test.want)
			assert.Contains(t, logs.String(), fmt.Sprintf("key=%s", test.key))
			assert.NotContains(t, logs.String(), "hunter2")
		}
	})
	t.Run("Should log why an object could not be read", func(t *testing.T) {
		client, logs := newTestClient(t, groupProvider{testNamespace: {
			"bool":  `{"type":"boolean","value":true}`,
			"array": `{"type":"array","value":["hunter2"]}`,
		}}, ModeDirect)

		assert.Equal(t, false, client.GetObject(ctx, "bool", false))
		assert.Contains(t, logs.String(), "boolean config read as object")

		assert.Equal(t, limits{}, client.GetObject(ctx, "array", limits{}))
		assert.Contains(t, logs.String(), "array does not fit nexus.limits")
		assert.NotContains(t, logs.String(), "hunter2")
	})
	t.Run("Should log if the configs were not loaded yet", func(t *testing.T) {
		client, logs := newTestClient(t, &stubProvider{configs: configs}, ModeMemory)
		assert.Equal(t, "warn", client.GetString(ctx, "string", "warn"))
		assert.Contains(t, logs.String(), "configs not loaded yet")
	})
	t.Run("Should log if the provider fails", func(t *testing.T) {
		client, logs := newTestClient(t, &stubProvider{err: errors.New("connection refused")}, ModeDirect)
		assert.Equal(t, "warn", client.GetString(ctx, "string", "warn"))
		assert.Contains(t, logs.String(), "provider failed: connection refused")
	})
	t.Run("Should stop waiting for the provider after the read timeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client, logs := newTestClient(t, &blockedProvider{}, ModeDirect)
			start := time.Now()
			assert.Equal(t, "warn", client.GetString(ctx, "string", "warn"))
			assert.Equal(t, defaultReadTimeout, time.Since(start))
			assert.Contains(t, logs.String(), "deadline exceeded")
		})
	})
}
