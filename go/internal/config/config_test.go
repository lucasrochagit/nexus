package config

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestParseSharedCases runs the validation cases shared with the other
// libraries.
func TestParseSharedCases(t *testing.T) {
	var file struct {
		Cases []struct {
			Name    string   `json:"name"`
			Config  string   `json:"config"`
			ValidIn []string `json:"valid_in"`
			Value   string   `json:"value"`
		} `json:"cases"`
	}
	data, err := os.ReadFile("../../../testdata/configs.json")
	assert.NoError(t, err)
	assert.NoError(t, json.Unmarshal(data, &file))
	assert.NotEmpty(t, file.Cases)

	for _, tt := range file.Cases {
		t.Run(tt.Name, func(t *testing.T) {
			cfg, err := Parse([]byte(tt.Config))
			if !slices.Contains(tt.ValidIn, "go") {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)

			value, err := json.Marshal(cfg.Value)
			assert.NoError(t, err)
			assert.Equal(t, tt.Value, string(value))
		})
	}
}

func TestParse(t *testing.T) {
	t.Run("Should return the Go type that matches the config type", func(t *testing.T) {
		tests := []struct {
			data string
			want Config
		}{
			{`{"type":"boolean","value":true}`, Config{TypeBoolean, true}},
			{`{"type":"integer","value":1}`, Config{TypeInteger, int64(1)}},
			{`{"type":"float","value":1}`, Config{TypeFloat, float64(1)}},
			{`{"type":"string","value":"a"}`, Config{TypeString, "a"}},
			{`{"type":"object","value":{}}`, Config{TypeObject, json.RawMessage(`{}`)}},
			{`{"type":"array","value":[]}`, Config{TypeArray, json.RawMessage(`[]`)}},
		}
		for _, test := range tests {
			cfg, err := Parse([]byte(test.data))
			assert.NoError(t, err)
			assert.Equal(t, test.want, cfg)
		}
	})
	t.Run("Should not change the value if the input changes", func(t *testing.T) {
		data := []byte(`{"type":"array","value":[1,2]}`)
		cfg, err := Parse(data)
		assert.NoError(t, err)

		for i := range data {
			data[i] = 'x'
		}
		assert.Equal(t, json.RawMessage(`[1,2]`), cfg.Value)
	})
	t.Run("Should not include the value in the error", func(t *testing.T) {
		configs := []string{
			`{"type":"integer","value":"hunter2"}`,
			`{"type":"boolean","value":"hunter2`,
			`{"type":"array","value":{"k":"hunter2"}}`,
		}
		for _, data := range configs {
			_, err := Parse([]byte(data))
			if assert.Error(t, err) {
				assert.NotContains(t, err.Error(), "hunter2")
			}
		}
	})
}
