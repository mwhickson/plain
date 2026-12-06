package modules

import (
	"strings"
	"testing"

	"plain/pkg/value"
)

func TestTestingAssertions(t *testing.T) {
	module := GetTestingModule()

	if got := callModule(t, module, "Assert", value.NewBoolean(true)); got.Type != value.ValBoolean || !got.Bool {
		t.Fatalf("Testing.Assert(true) = %v", got)
	}
	if _, err := callModuleError(module, "Assert", value.NewBoolean(false), value.NewString("boom")); err == nil ||
		!strings.Contains(err.Error(), "Testing.Assert() failed: boom") {
		t.Fatalf("Testing.Assert(false) error = %v", err)
	}

	left := value.Value{Type: value.ValList, Obj: []value.Value{value.NewNumeric(1), value.NewString("two")}}
	right := value.Value{Type: value.ValList, Obj: []value.Value{value.NewNumeric(1), value.NewString("two")}}
	if got := callModule(t, module, "Equal", left, right); !got.Bool {
		t.Fatalf("Testing.Equal(composite) = %v", got)
	}
	if got := callModule(t, module, "NotEqual", left, value.NewString("two")); !got.Bool {
		t.Fatalf("Testing.NotEqual(composite/string) = %v", got)
	}
	if _, err := callModuleError(module, "Equal", left, value.NewString("two")); err == nil {
		t.Fatal("Testing.Equal() accepted unequal values")
	}
	if _, err := callModuleError(module, "NotEqual", left, value.Clone(left)); err == nil {
		t.Fatal("Testing.NotEqual() accepted equal values")
	}
}

func TestTestingThrowsBuiltinAndValidation(t *testing.T) {
	module := GetTestingModule()
	boom := value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(func([]value.Value) (value.Value, error) {
		return value.NewNone(), &testingSentinel{}
	})}
	if got := callModule(t, module, "Throws", boom); !got.Bool {
		t.Fatalf("Testing.Throws(builtin throwing) = %v", got)
	}

	quiet := value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(func([]value.Value) (value.Value, error) {
		return value.NewNone(), nil
	})}
	if _, err := callModuleError(module, "Throws", quiet, value.NewString("quiet action")); err == nil ||
		!strings.Contains(err.Error(), "quiet action") {
		t.Fatalf("Testing.Throws(quiet) error = %v", err)
	}

	if _, err := callModuleError(module, "Throws", value.NewNumeric(1)); err == nil {
		t.Fatal("Testing.Throws() accepted a non-function action")
	}
}

type testingSentinel struct{}

func (*testingSentinel) Error() string {
	return "boom"
}

func callModuleError(module value.Value, name string, args ...value.Value) (value.Value, error) {
	exports, ok := module.Obj.(map[string]value.Value)
	if !ok {
		return value.NewNone(), &testingModuleTestError{"module does not contain an export map"}
	}
	export, ok := exports[name]
	if !ok {
		return value.NewNone(), &testingModuleTestError{"module does not export " + name}
	}
	fn, ok := export.Obj.(value.BuiltinFunction)
	if !ok {
		return value.NewNone(), &testingModuleTestError{"module export is not builtin"}
	}
	return fn(args)
}

type testingModuleTestError struct {
	message string
}

func (e *testingModuleTestError) Error() string {
	return e.message
}
