package modules

import (
	"math"
	"strings"
	"testing"

	"plain/pkg/value"
)

func TestJSONParseAndAliases(t *testing.T) {
	input := `{"name":"Ada","active":true,"score":12.5,"tags":["go","plain"],"missing":null}`
	wantFields := map[string]value.Value{
		"name":    value.NewString("Ada"),
		"active":  value.NewBoolean(true),
		"score":   value.NewNumeric(12.5),
		"tags":    {Type: value.ValList, Obj: []value.Value{value.NewString("go"), value.NewString("plain")}},
		"missing": value.NewNone(),
	}

	for _, name := range []string{"Parse", "Decode"} {
		t.Run(name, func(t *testing.T) {
			got := callJSON(t, name, value.NewString(input))
			fields, ok := got.Obj.(map[string]value.Value)
			if !ok {
				t.Fatalf("%s result = %v, want Struct", name, got)
			}
			for fieldName, want := range wantFields {
				if !value.EqualValues(fields[fieldName], want) {
					t.Fatalf("%s field %q = %v, want %v", name, fieldName, fields[fieldName], want)
				}
			}
		})
	}
}

func TestJSONParseRejectsMalformedOrTrailingData(t *testing.T) {
	for _, input := range []string{`{"name":`, `[1,]`, `1 true`} {
		_, err := invokeJSON("Parse", value.NewString(input))
		if err == nil || !strings.Contains(err.Error(), "JSON.Parse() failed") {
			t.Fatalf("Parse(%q) error = %v, want JSON.Parse failure", input, err)
		}
	}
}

func TestJSONStringifyStructListAndAliases(t *testing.T) {
	input := value.Value{Type: value.ValStruct, Obj: map[string]value.Value{
		"name":   value.NewString("Ada"),
		"count":  value.NewNumeric(2),
		"active": value.NewBoolean(true),
		"tags":   value.Value{Type: value.ValList, Obj: []value.Value{value.NewString("go"), value.NewNone()}},
	}}
	for _, name := range []string{"Stringify", "Encode"} {
		t.Run(name, func(t *testing.T) {
			got := callJSON(t, name, input)
			parsed := callJSON(t, "Parse", got)
			fields := parsed.Obj.(map[string]value.Value)
			if !value.EqualValues(fields["name"], value.NewString("Ada")) ||
				!value.EqualValues(fields["count"], value.NewNumeric(2)) ||
				!value.EqualValues(fields["active"], value.NewBoolean(true)) ||
				fields["tags"].Type != value.ValList {
				t.Fatalf("%s round trip = %v", name, parsed)
			}
		})
	}
}

func TestJSONStringifyPrettyAndMap(t *testing.T) {
	options := jsonTestOptions(value.MapEntry{
		Key:   value.NewString("Pretty"),
		Value: value.NewBoolean(true),
	}, value.MapEntry{
		Key:   value.NewString("Indent"),
		Value: value.NewString("\t"),
	})
	m := value.NewMap()
	mMap := m.Obj.(*value.MapObject)
	mMap.Entries = []value.MapEntry{{Key: value.NewString("b"), Value: value.NewNumeric(2)}}
	mKey, _ := value.MapKey(value.NewString("b"))
	mMap.Index[mKey] = 0

	got := callJSON(t, "Stringify", m, options)
	if got.Str != "{\n\t\"b\": 2\n}" {
		t.Fatalf("pretty Map stringify = %q", got.Str)
	}
}

func TestJSONStringifyRejectsUnsupportedValues(t *testing.T) {
	tests := []struct {
		name  string
		value value.Value
		want  string
	}{
		{"non-finite", value.NewNumeric(math.Inf(1)), "non-finite Numeric"},
		{"builtin", value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(func([]value.Value) (value.Value, error) { return value.NewNone(), nil })}, "cannot encode Builtin"},
		{"numeric Map key", value.Value{Type: value.ValMap, Obj: &value.MapObject{
			Entries: []value.MapEntry{{Key: value.NewNumeric(1), Value: value.NewString("x")}},
			Index:   map[string]int{"n:1": 0},
		}}, "cannot encode Map with Numeric key"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := invokeJSON("Stringify", test.value)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want it to contain %q", err, test.want)
			}
		})
	}
}

func TestJSONGetPath(t *testing.T) {
	parsed := callJSON(t, "Parse", value.NewString(`{"users":[{"name":"Ada"},{"name":"Lin"}],"a":{"b":42}}`))
	tests := []struct {
		path string
		want value.Value
	}{
		{"$.users[0].name", value.NewString("Ada")},
		{`users[1]["name"]`, value.NewString("Lin")},
		{`a["b"]`, value.NewNumeric(42)},
		{"missing", value.NewNone()},
		{"users[9]", value.NewNone()},
	}
	for _, test := range tests {
		got := callJSON(t, "GetPath", parsed, value.NewString(test.path))
		if !value.EqualValues(got, test.want) {
			t.Fatalf("GetPath(%q) = %v, want %v", test.path, got, test.want)
		}
	}
}

func TestJSONNumericUsesNumericFloat64Range(t *testing.T) {
	got := callJSON(t, "Parse", value.NewString(`9007199254740992`))
	if got.Type != value.ValNumeric || got.Num != 9007199254740992 {
		t.Fatalf("large JSON Numeric = %v", got)
	}
	for _, input := range []string{`1e400`, `-1e400`} {
		_, err := invokeJSON("Parse", value.NewString(input))
		if err == nil {
			t.Fatalf("Parse(%q) accepted an out-of-range Numeric", input)
		}
	}
}

func callJSON(t *testing.T, name string, args ...value.Value) value.Value {
	t.Helper()
	got, err := invokeJSON(name, args...)
	if err != nil {
		t.Fatalf("JSON.%s() error: %v", name, err)
	}
	return got
}

func invokeJSON(name string, args ...value.Value) (value.Value, error) {
	exports := GetJSONModule().Obj.(map[string]value.Value)
	builtin := exports[name].Obj.(value.BuiltinFunction)
	return builtin(args)
}

func jsonTestOptions(entries ...value.MapEntry) value.Value {
	m := value.NewMap()
	object := m.Obj.(*value.MapObject)
	for _, entry := range entries {
		key, err := value.MapKey(entry.Key)
		if err != nil {
			panic(err)
		}
		object.Index[key] = len(object.Entries)
		object.Entries = append(object.Entries, entry)
	}
	return m
}
