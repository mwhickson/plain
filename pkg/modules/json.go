package modules

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"plain/pkg/value"
)

func GetJSONModule() value.Value {
	return value.Value{
		Type: value.ValStruct,
		Obj: map[string]value.Value{
			"Decode":    {Type: value.ValBuiltin, Obj: value.BuiltinFunction(jsonParse)},
			"Encode":    {Type: value.ValBuiltin, Obj: value.BuiltinFunction(jsonStringify)},
			"GetPath":   {Type: value.ValBuiltin, Obj: value.BuiltinFunction(jsonGetPath)},
			"Parse":     {Type: value.ValBuiltin, Obj: value.BuiltinFunction(jsonParse)},
			"Stringify": {Type: value.ValBuiltin, Obj: value.BuiltinFunction(jsonStringify)},
		},
	}
}

func jsonParse(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("JSON.Parse() requires (String text)")
	}

	decoder := json.NewDecoder(strings.NewReader(args[0].Str))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return value.NewNone(), fmt.Errorf("JSON.Parse() failed: %w", err)
	}
	if err := ensureJSONEOF(decoder); err != nil {
		return value.NewNone(), fmt.Errorf("JSON.Parse() failed: %w", err)
	}
	return plainValueFromJSON(decoded)
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err == nil {
		return fmt.Errorf("unexpected data after JSON value")
	} else if err != io.EOF {
		return err
	}
	return nil
}

func plainValueFromJSON(v any) (value.Value, error) {
	switch v := v.(type) {
	case nil:
		return value.NewNone(), nil
	case bool:
		return value.NewBoolean(v), nil
	case string:
		return value.NewString(v), nil
	case json.Number:
		n, err := strconv.ParseFloat(v.String(), 64)
		if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
			return value.NewNone(), fmt.Errorf("JSON number %q is outside Numeric range", v)
		}
		return value.NewNumeric(n), nil
	case []any:
		items := make([]value.Value, len(v))
		for i, item := range v {
			converted, err := plainValueFromJSON(item)
			if err != nil {
				return value.NewNone(), err
			}
			items[i] = converted
		}
		return value.Value{Type: value.ValList, Obj: items}, nil
	case map[string]any:
		fields := make(map[string]value.Value, len(v))
		for name, item := range v {
			converted, err := plainValueFromJSON(item)
			if err != nil {
				return value.NewNone(), err
			}
			fields[name] = converted
		}
		return value.Value{Type: value.ValStruct, Obj: fields}, nil
	default:
		return value.NewNone(), fmt.Errorf("unsupported JSON value type %T", v)
	}
}

func jsonStringify(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 {
		return value.NewNone(), fmt.Errorf("JSON.Stringify() requires (value [, Map options])")
	}
	pretty, indent, err := parseJSONOptions(args[1:], "JSON.Stringify()")
	if err != nil {
		return value.NewNone(), err
	}
	jsonValue, err := plainValueToJSON(args[0])
	if err != nil {
		return value.NewNone(), fmt.Errorf("JSON.Stringify() failed: %w", err)
	}

	var output []byte
	if pretty {
		output, err = json.MarshalIndent(jsonValue, "", indent)
	} else {
		output, err = json.Marshal(jsonValue)
	}
	if err != nil {
		return value.NewNone(), fmt.Errorf("JSON.Stringify() failed: %w", err)
	}
	return value.NewString(string(output)), nil
}

func plainValueToJSON(v value.Value) (any, error) {
	switch v.Type {
	case value.ValNone:
		return nil, nil
	case value.ValBoolean:
		return v.Bool, nil
	case value.ValNumeric:
		if math.IsNaN(v.Num) || math.IsInf(v.Num, 0) {
			return nil, fmt.Errorf("cannot encode non-finite Numeric")
		}
		return v.Num, nil
	case value.ValString:
		return v.Str, nil
	case value.ValList:
		items, ok := v.Obj.([]value.Value)
		if !ok {
			return nil, fmt.Errorf("received a malformed List")
		}
		output := make([]any, len(items))
		for i, item := range items {
			converted, err := plainValueToJSON(item)
			if err != nil {
				return nil, fmt.Errorf("List item %d: %w", i+1, err)
			}
			output[i] = converted
		}
		return output, nil
	case value.ValStruct:
		fields, ok := v.Obj.(map[string]value.Value)
		if !ok {
			return nil, fmt.Errorf("received a malformed Struct")
		}
		output := make(map[string]any, len(fields))
		for name, item := range fields {
			converted, err := plainValueToJSON(item)
			if err != nil {
				return nil, fmt.Errorf("Struct field %q: %w", name, err)
			}
			output[name] = converted
		}
		return output, nil
	case value.ValMap:
		m, ok := v.Obj.(*value.MapObject)
		if !ok || m == nil {
			return nil, fmt.Errorf("received a malformed Map")
		}
		output := make(map[string]any, len(m.Entries))
		for _, entry := range m.Entries {
			if entry.Key.Type != value.ValString {
				return nil, fmt.Errorf("cannot encode Map with %s key as JSON object", entry.Key.Type)
			}
			converted, err := plainValueToJSON(entry.Value)
			if err != nil {
				return nil, fmt.Errorf("Map key %q: %w", entry.Key.Str, err)
			}
			output[entry.Key.Str] = converted
		}
		return output, nil
	default:
		return nil, fmt.Errorf("cannot encode %s value", v.Type)
	}
}

func parseJSONOptions(args []value.Value, functionName string) (bool, string, error) {
	if len(args) == 0 {
		return false, "", nil
	}
	if len(args) != 1 || args[0].Type != value.ValMap {
		return false, "", fmt.Errorf("%s options must be a Map", functionName)
	}
	m, ok := args[0].Obj.(*value.MapObject)
	if !ok || m == nil {
		return false, "", fmt.Errorf("%s options must be a well-formed Map", functionName)
	}

	pretty := false
	indent := "  "
	seen := make(map[string]bool, len(m.Entries))
	for _, entry := range m.Entries {
		if entry.Key.Type != value.ValString {
			return false, "", fmt.Errorf("%s option keys must be Strings", functionName)
		}
		name := entry.Key.Str
		if seen[name] {
			return false, "", fmt.Errorf("%s option %q is duplicated", functionName, name)
		}
		seen[name] = true
		switch name {
		case "Pretty":
			if entry.Value.Type != value.ValBoolean {
				return false, "", fmt.Errorf("%s option %q must be Boolean", functionName, name)
			}
			pretty = entry.Value.Bool
		case "Indent":
			if entry.Value.Type != value.ValString {
				return false, "", fmt.Errorf("%s option %q must be String", functionName, name)
			}
			if strings.ContainsAny(entry.Value.Str, "\r\n") {
				return false, "", fmt.Errorf("%s option %q must not contain line breaks", functionName, name)
			}
			indent = entry.Value.Str
		default:
			return false, "", fmt.Errorf("%s does not support option %q", functionName, name)
		}
	}
	return pretty, indent, nil
}

func jsonGetPath(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("JSON.GetPath() requires (value, String path)")
	}
	parts, err := parseJSONPath(args[1].Str)
	if err != nil {
		return value.NewNone(), fmt.Errorf("JSON.GetPath() invalid path: %w", err)
	}
	current := args[0]
	for _, part := range parts {
		switch part.kind {
		case "key":
			next, ok := jsonObjectKey(current, part.key)
			if !ok {
				return value.NewNone(), nil
			}
			current = next
		case "index":
			if current.Type != value.ValList {
				return value.NewNone(), nil
			}
			items, ok := current.Obj.([]value.Value)
			if !ok || part.index < 0 || part.index >= len(items) {
				return value.NewNone(), nil
			}
			current = items[part.index]
		}
	}
	return current, nil
}

type jsonPathPart struct {
	kind  string
	key   string
	index int
}

func jsonObjectKey(v value.Value, key string) (value.Value, bool) {
	switch v.Type {
	case value.ValStruct:
		fields, ok := v.Obj.(map[string]value.Value)
		if !ok {
			return value.NewNone(), false
		}
		field, ok := fields[key]
		return field, ok
	case value.ValMap:
		m, ok := v.Obj.(*value.MapObject)
		if !ok {
			return value.NewNone(), false
		}
		keyValue := value.NewString(key)
		mapKey, err := value.MapKey(keyValue)
		if err != nil {
			return value.NewNone(), false
		}
		index, ok := m.Index[mapKey]
		if !ok {
			return value.NewNone(), false
		}
		return m.Entries[index].Value, true
	default:
		return value.NewNone(), false
	}
}

func parseJSONPath(expression string) ([]jsonPathPart, error) {
	expression = strings.TrimSpace(expression)
	if expression == "" {
		return nil, nil
	}
	if expression[0] == '$' {
		expression = expression[1:]
	}

	var parts []jsonPathPart
	for i := 0; i < len(expression); {
		switch expression[i] {
		case '.':
			i++
			start := i
			for i < len(expression) && expression[i] != '.' && expression[i] != '[' {
				i++
			}
			if start == i {
				return nil, fmt.Errorf("empty key")
			}
			parts = append(parts, jsonPathPart{kind: "key", key: expression[start:i]})
		case '[':
			end := strings.IndexByte(expression[i:], ']')
			if end < 0 {
				return nil, fmt.Errorf("unclosed bracket")
			}
			end += i
			content := strings.TrimSpace(expression[i+1 : end])
			if content == "" {
				return nil, fmt.Errorf("empty bracket")
			}
			if content[0] == '"' || content[0] == '\'' {
				quote := content[0]
				if len(content) < 2 || content[len(content)-1] != quote {
					return nil, fmt.Errorf("unterminated bracket key")
				}
				key := content[1 : len(content)-1]
				parts = append(parts, jsonPathPart{kind: "key", key: key})
			} else {
				index, err := strconv.Atoi(content)
				if err != nil || index < 0 {
					return nil, fmt.Errorf("array index must be a non-negative integer")
				}
				parts = append(parts, jsonPathPart{kind: "index", index: index})
			}
			i = end + 1
		default:
			start := i
			for i < len(expression) && expression[i] != '.' && expression[i] != '[' {
				i++
			}
			if start == i {
				return nil, fmt.Errorf("invalid path")
			}
			parts = append(parts, jsonPathPart{kind: "key", key: expression[start:i]})
		}
	}
	return parts, nil
}
