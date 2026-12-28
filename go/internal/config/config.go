// Package config parses and validates remote configs.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

// Type is the declared type of a config.
type Type string

const (
	TypeBoolean Type = "boolean"
	TypeInteger Type = "integer"
	TypeFloat   Type = "float"
	TypeString  Type = "string"
	TypeObject  Type = "object"
	TypeArray   Type = "array"
)

// Config is a valid remote config.
type Config struct {
	Type Type

	// Value has a dynamic type that depends on Type:
	//
	//	TypeBoolean            bool
	//	TypeInteger            int64
	//	TypeFloat              float64
	//	TypeString             string
	//	TypeObject, TypeArray  json.RawMessage
	Value any
}

// Parse parses and validates a config written as JSON, such as
// {"type": "integer", "value": 3000}.
//
// Unknown fields are ignored, and so is last_modified_at, which is only
// informative. Error messages never include the config value.
func Parse(data []byte) (Config, error) {
	// A map, unlike a struct, matches field names case-sensitively, as
	// JavaScript does.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		if _, ok := errors.AsType[*json.SyntaxError](err); ok {
			return Config{}, errors.New("malformed JSON")
		}
		return Config{}, errors.New("config is not a JSON object")
	}
	if fields == nil { // data is null
		return Config{}, errors.New("config is not a JSON object")
	}

	rawType, ok := fields["type"]
	if !ok {
		return Config{}, errors.New(`missing field "type"`)
	}
	var typ Type
	if err := json.Unmarshal(rawType, &typ); err != nil {
		return Config{}, errors.New(`field "type" is not a string`)
	}

	rawValue, ok := fields["value"]
	if !ok {
		return Config{}, errors.New(`missing field "value"`)
	}
	value, err := parseValue(typ, bytes.TrimSpace(rawValue))
	if err != nil {
		return Config{}, err
	}
	return Config{Type: typ, Value: value}, nil
}

// parseValue converts raw according to typ. Parse has already checked that
// raw is valid JSON, so the first character is enough to tell an object or an
// array. Both are kept as JSON text and decoded only when read.
func parseValue(typ Type, raw json.RawMessage) (any, error) {
	mismatch := fmt.Errorf("value does not match type %q", typ)

	switch typ {
	case TypeBoolean:
		switch string(raw) {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
		return nil, mismatch

	case TypeInteger:
		n, err := strconv.ParseInt(string(raw), 10, 64)
		if err != nil {
			return nil, mismatch
		}
		return n, nil

	case TypeFloat:
		f, err := strconv.ParseFloat(string(raw), 64)
		if err != nil {
			return nil, mismatch
		}
		return f, nil

	case TypeString:
		if raw[0] != '"' {
			return nil, mismatch
		}
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, mismatch
		}
		return s, nil

	case TypeObject:
		if raw[0] != '{' {
			return nil, mismatch
		}
		return raw, nil

	case TypeArray:
		if raw[0] != '[' {
			return nil, mismatch
		}
		return raw, nil
	}
	return nil, fmt.Errorf("unknown type %q", typ)
}
