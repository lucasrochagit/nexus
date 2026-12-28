package nexus

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

// configType is the declared type of a config.
type configType string

const (
	typeBoolean configType = "boolean"
	typeInteger configType = "integer"
	typeFloat   configType = "float"
	typeString  configType = "string"
	typeObject  configType = "object"
	typeArray   configType = "array"
)

// config is a valid remote config.
type config struct {
	typ configType

	// value has a dynamic type that depends on typ:
	//
	//	typeBoolean            bool
	//	typeInteger            int64
	//	typeFloat              float64
	//	typeString             string
	//	typeObject, typeArray  json.RawMessage
	value any
}

// parseConfig parses and validates a config written as JSON, such as
// {"type": "integer", "value": 3000}.
//
// Unknown fields are ignored, and so is last_modified_at, which is only
// informative. Error messages never include the config value.
func parseConfig(data []byte) (config, error) {
	// A map, unlike a struct, matches field names case-sensitively, as
	// JavaScript does.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		if _, ok := errors.AsType[*json.SyntaxError](err); ok {
			return config{}, errors.New("malformed JSON")
		}
		return config{}, errors.New("config is not a JSON object")
	}
	if fields == nil { // data is null
		return config{}, errors.New("config is not a JSON object")
	}

	rawType, ok := fields["type"]
	if !ok {
		return config{}, errors.New(`missing field "type"`)
	}
	var typ configType
	if err := json.Unmarshal(rawType, &typ); err != nil {
		return config{}, errors.New(`field "type" is not a string`)
	}

	rawValue, ok := fields["value"]
	if !ok {
		return config{}, errors.New(`missing field "value"`)
	}
	value, err := parseValue(typ, bytes.TrimSpace(rawValue))
	if err != nil {
		return config{}, err
	}
	return config{typ: typ, value: value}, nil
}

// parseValue converts raw according to typ. parseConfig has already checked that
// raw is valid JSON, so the first character is enough to tell an object or an
// array. Both are kept as JSON text and decoded only when read.
func parseValue(typ configType, raw json.RawMessage) (any, error) {
	mismatch := fmt.Errorf("value does not match type %q", typ)

	switch typ {
	case typeBoolean:
		switch string(raw) {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
		return nil, mismatch

	case typeInteger:
		n, err := strconv.ParseInt(string(raw), 10, 64)
		if err != nil {
			return nil, mismatch
		}
		return n, nil

	case typeFloat:
		f, err := strconv.ParseFloat(string(raw), 64)
		if err != nil {
			return nil, mismatch
		}
		return f, nil

	case typeString:
		if raw[0] != '"' {
			return nil, mismatch
		}
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, mismatch
		}
		return s, nil

	case typeObject:
		if raw[0] != '{' {
			return nil, mismatch
		}
		return raw, nil

	case typeArray:
		if raw[0] != '[' {
			return nil, mismatch
		}
		return raw, nil
	}
	return nil, fmt.Errorf("unknown type %q", typ)
}
