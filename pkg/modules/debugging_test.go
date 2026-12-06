package modules

import (
	"io"
	"os"
	"strings"
	"testing"

	"plain/pkg/value"
)

func TestDebuggingOutputAndAliases(t *testing.T) {
	module := GetDebuggingModule()
	if got := captureDebuggingStderr(t, func() {
		callModule(t, module, "Inspect", value.NewString("hidden"))
		callModule(t, module, "Trace", value.NewString("hidden"))
	}); got != "" {
		t.Fatalf("disabled diagnostics wrote %q to stderr", got)
	}

	list := value.Value{Type: value.ValList, Obj: []value.Value{
		value.NewNumeric(1), value.NewString("two"), value.NewBoolean(true),
	}}
	got := captureDebuggingStderr(t, func() {
		if result := callModule(t, module, "SetEnabled", value.NewBoolean(true)); result.Type != value.ValNone {
			t.Errorf("SetEnabled() returned %s, want None", result.Type)
		}
		if result := callModule(t, module, "Inspect", list, value.NewString("sample")); result.Type != value.ValNone {
			t.Errorf("Inspect() returned %s, want None", result.Type)
		}
		callModule(t, module, "Dump", list)
		callModule(t, module, "Trace", value.NewString("ready"))
		callModule(t, module, "SetEnabled", value.NewBoolean(false))
	})
	want := "sample: [1, \"two\", True]\n[1, \"two\", True]\nTRACE: ready\n"
	if got != want {
		t.Fatalf("diagnostic output = %q, want %q", got, want)
	}
	if got := captureDebuggingStderr(t, func() {
		callModule(t, module, "Trace", value.NewString("disabled again"))
	}); got != "" {
		t.Fatalf("disabled diagnostics wrote %q to stderr", got)
	}
}

func TestDebuggingFormatsCompositeValuesDeterministically(t *testing.T) {
	structValue := value.Value{Type: value.ValStruct, Obj: map[string]value.Value{
		"z": value.NewNumeric(2),
		"a": value.Value{Type: value.ValList, Obj: []value.Value{value.NewString("x")}},
	}}
	if got, err := formatDebugValue(structValue, 0); err != nil || got != `{"a": ["x"], "z": 2}` {
		t.Fatalf("formatted Struct = %q, %v; want sorted fields", got, err)
	}

	mapValue := value.Value{Type: value.ValMap, Obj: &value.MapObject{Entries: []value.MapEntry{
		{Key: value.NewString("second"), Value: value.NewNumeric(2)},
		{Key: value.NewString("first"), Value: value.NewNumeric(1)},
	}}}
	if got, err := formatDebugValue(mapValue, 0); err != nil || got != `Map{"second": 2, "first": 1}` {
		t.Fatalf("formatted Map = %q, %v; want insertion order", got, err)
	}

	nested := value.NewNumeric(1)
	for range debuggingMaxInspectDepth + 2 {
		nested = value.Value{Type: value.ValList, Obj: []value.Value{nested}}
	}
	if got, err := formatDebugValue(nested, 0); err != nil || !strings.Contains(got, "<depth-limit>") {
		t.Fatalf("deep value = %q, %v; want depth-limit marker", got, err)
	}
}

func TestDebuggingRejectsInvalidArgumentsAndMalformedValues(t *testing.T) {
	module := GetDebuggingModule()
	exports := module.Obj.(map[string]value.Value)
	tests := []struct {
		name   string
		method string
		args   []value.Value
	}{
		{"Inspect missing value", "Inspect", nil},
		{"Inspect invalid label", "Inspect", []value.Value{value.NewNumeric(1), value.NewNumeric(2)}},
		{"SetEnabled invalid type", "SetEnabled", []value.Value{value.NewString("true")}},
		{"Trace invalid type", "Trace", []value.Value{value.NewNumeric(1)}},
		{"Trace extra argument", "Trace", []value.Value{value.NewString("message"), value.NewString("extra")}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fn := exports[test.method].Obj.(value.BuiltinFunction)
			if _, err := fn(test.args); err == nil {
				t.Fatal("accepted invalid arguments")
			}
		})
	}

	if _, err := debuggingInspect([]value.Value{{Type: value.ValList, Obj: "invalid"}}); err == nil {
		t.Fatal("Inspect accepted a malformed List")
	}
}

func captureDebuggingStderr(t *testing.T, fn func()) string {
	t.Helper()
	oldStderr := os.Stderr
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = writer
	defer func() {
		os.Stderr = oldStderr
		reader.Close()
		writer.Close()
	}()

	fn()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stderr = oldStderr
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(output)
}
