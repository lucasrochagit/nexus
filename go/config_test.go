package nexus

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestParseConfigSharedCases runs the validation cases shared with the other
// libraries.
func TestParseConfigSharedCases(t *testing.T) {
	var file struct {
		Cases []struct {
			Name    string   `json:"name"`
			Config  string   `json:"config"`
			ValidIn []string `json:"valid_in"`
			Value   string   `json:"value"`
		} `json:"cases"`
	}
	data, err := os.ReadFile("../testdata/configs.json")
	assert.NoError(t, err)
	assert.NoError(t, json.Unmarshal(data, &file))
	assert.NotEmpty(t, file.Cases)

	for _, tt := range file.Cases {
		t.Run(tt.Name, func(t *testing.T) {
			cfg, err := parseConfig([]byte(tt.Config))
			if !slices.Contains(tt.ValidIn, "go") {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)

			value, err := json.Marshal(cfg.value)
			assert.NoError(t, err)
			assert.Equal(t, tt.Value, string(value))
		})
	}
}

func TestParseConfig(t *testing.T) {
	t.Run("Should return the Go type that matches the config type", func(t *testing.T) {
		tests := []struct {
			data string
			want config
		}{
			{`{"type":"boolean","value":true}`, config{typeBoolean, true}},
			{`{"type":"integer","value":1}`, config{typeInteger, int64(1)}},
			{`{"type":"float","value":1}`, config{typeFloat, float64(1)}},
			{`{"type":"string","value":"a"}`, config{typeString, "a"}},
			{`{"type":"object","value":{}}`, config{typeObject, json.RawMessage(`{}`)}},
			{`{"type":"array","value":[]}`, config{typeArray, json.RawMessage(`[]`)}},
		}
		for _, test := range tests {
			cfg, err := parseConfig([]byte(test.data))
			assert.NoError(t, err)
			assert.Equal(t, test.want, cfg)
		}
	})
	t.Run("Should not change the value if the input changes", func(t *testing.T) {
		data := []byte(`{"type":"array","value":[1,2]}`)
		cfg, err := parseConfig(data)
		assert.NoError(t, err)

		for i := range data {
			data[i] = 'x'
		}
		assert.Equal(t, json.RawMessage(`[1,2]`), cfg.value)
	})
	t.Run("Should not include the value in the error", func(t *testing.T) {
		configs := []string{
			`{"type":"integer","value":"hunter2"}`,
			`{"type":"boolean","value":"hunter2`,
			`{"type":"array","value":{"k":"hunter2"}}`,
		}
		for _, data := range configs {
			_, err := parseConfig([]byte(data))
			if assert.Error(t, err) {
				assert.NotContains(t, err.Error(), "hunter2")
			}
		}
	})
}
