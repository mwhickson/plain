package value_test

import (
	"plain/pkg/value"
	"testing"
)

func TestConstructors(t *testing.T) {
	if got := value.NewNone(); got.Type != value.ValNone {
		t.Fatalf("NewNone() type = %s, want None", got.Type)
	}

	trueVal := value.NewBoolean(true)
	if trueVal.Type != value.ValBoolean || !trueVal.Bool || trueVal.Num != 1 {
		t.Fatalf("NewBoolean(true) = %+v, want Boolean true with Num 1", trueVal)
	}
	falseVal := value.NewBoolean(false)
	if falseVal.Type != value.ValBoolean || falseVal.Bool || falseVal.Num != 0 {
		t.Fatalf("NewBoolean(false) = %+v, want Boolean false with Num 0", falseVal)
	}

	if got := value.NewNumeric(12.5); got.Type != value.ValNumeric || got.Num != 12.5 {
		t.Fatalf("NewNumeric(12.5) = %+v", got)
	}
	if got := value.NewString("hello"); got.Type != value.ValString || got.Str != "hello" {
		t.Fatalf("NewString(hello) = %+v", got)
	}

	fn := &value.FunctionObject{Name: "identity", ParamCount: 1, LocalVarCount: 1}
	free := []value.Value{value.NewNumeric(3)}
	closure := value.NewClosure(fn, free)
	if closure.Type != value.ValClosure {
		t.Fatalf("NewClosure() type = %s, want Closure", closure.Type)
	}
	obj, ok := closure.Obj.(*value.ClosureObject)
	if !ok || obj.Fn != fn || len(obj.Free) != 1 || obj.Free[0].Num != 3 {
		t.Fatalf("NewClosure() object = %+v, want fn and free values", closure.Obj)
	}
}

func TestValueString(t *testing.T) {
	fn := &value.FunctionObject{Name: "add"}
	tests := []struct {
		name  string
		value value.Value
		want  string
	}{
		{"None", value.NewNone(), "None"},
		{"true", value.NewBoolean(true), "True"},
		{"false", value.NewBoolean(false), "False"},
		{"builtin", value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(nil)}, "<builtin>"},
		{"numeric", value.NewNumeric(12.5), "12.5"},
		{"string", value.NewString("hello"), "hello"},
		{"list", value.Value{Type: value.ValList, Obj: []value.Value{value.NewNumeric(1), value.NewString("two")}}, "[1, two]"},
		{"struct", value.Value{Type: value.ValStruct, Obj: map[string]value.Value{"x": value.NewNumeric(1)}}, "{x: 1}"},
		{"closure", value.NewClosure(fn, nil), "<closure add>"},
		{"function", value.Value{Type: value.ValFunction, Obj: fn}, "<fn add>"},
		{"malformed closure", value.Value{Type: value.ValClosure, Obj: "oops"}, "<closure?>"},
		{"nil closure function", value.Value{Type: value.ValClosure, Obj: &value.ClosureObject{}}, "<closure?>"},
		{"malformed function", value.Value{Type: value.ValFunction, Obj: 42}, "<fn?>"},
		{"nil function object", value.Value{Type: value.ValFunction}, "<fn?>"},
		{"malformed list", value.Value{Type: value.ValList, Obj: 7}, "[]"},
		{"malformed struct", value.Value{Type: value.ValStruct, Obj: 7}, "{}"},
		{"unknown type", value.Value{Type: value.ValueType(99)}, "Unknown"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.value.String(); got != test.want {
				t.Fatalf("String() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestValueTypeString(t *testing.T) {
	tests := []struct {
		typeID value.ValueType
		want   string
	}{
		{value.ValNone, "None"},
		{value.ValBoolean, "Boolean"},
		{value.ValBuiltin, "Builtin"},
		{value.ValClosure, "Closure"},
		{value.ValFunction, "Function"},
		{value.ValList, "List"},
		{value.ValNumeric, "Numeric"},
		{value.ValString, "String"},
		{value.ValStruct, "Struct"},
		{value.ValueType(200), "Unknown"},
	}
	for _, test := range tests {
		if got := test.typeID.String(); got != test.want {
			t.Errorf("ValueType(%d).String() = %q, want %q", test.typeID, got, test.want)
		}
	}
}

func TestScalarEqual(t *testing.T) {
	malformedTrue := value.Value{Type: value.ValBoolean, Bool: true, Num: 0}
	malformedFalse := value.Value{Type: value.ValBoolean, Bool: false, Num: 0}
	tests := []struct {
		name string
		a, b value.Value
		want bool
	}{
		{"equal numerics", value.NewNumeric(2), value.NewNumeric(2), true},
		{"different numerics", value.NewNumeric(2), value.NewNumeric(3), false},
		{"equal strings", value.NewString("same"), value.NewString("same"), true},
		{"different strings", value.NewString("a"), value.NewString("b"), false},
		{"equal booleans", value.NewBoolean(true), value.Value{Type: value.ValBoolean, Bool: true, Num: 1}, true},
		{"Boolean field wins over matching Num", malformedTrue, malformedFalse, false},
		{"None equals None", value.NewNone(), value.NewNone(), true},
		{"cross-type inequality", value.NewNumeric(1), value.NewBoolean(true), false},
		{"string and numeric differ", value.NewString("1"), value.NewNumeric(1), false},
		{"composites are not scalar equal", value.Value{Type: value.ValList, Obj: []value.Value{value.NewNumeric(1)}}, value.Value{Type: value.ValList, Obj: []value.Value{value.NewNumeric(2)}}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := value.ScalarEqual(test.a, test.b); got != test.want {
				t.Fatalf("ScalarEqual(%+v, %+v) = %t, want %t", test.a, test.b, got, test.want)
			}
		})
	}
}
