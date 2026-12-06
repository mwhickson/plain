package value_test

import (
	"plain/pkg/value"
	"testing"
)

func TestEqualValuesForComposites(t *testing.T) {
	tests := []struct {
		name  string
		left  value.Value
		right value.Value
		want  bool
	}{
		{
			name:  "equal lists",
			left:  value.Value{Type: value.ValList, Obj: []value.Value{value.NewNumeric(1), value.NewString("x")}},
			right: value.Value{Type: value.ValList, Obj: []value.Value{value.NewNumeric(1), value.NewString("x")}},
			want:  true,
		},
		{
			name:  "different lists",
			left:  value.Value{Type: value.ValList, Obj: []value.Value{value.NewNumeric(1)}},
			right: value.Value{Type: value.ValList, Obj: []value.Value{value.NewNumeric(2)}},
			want:  false,
		},
		{
			name:  "equal structs ignore field order",
			left:  value.Value{Type: value.ValStruct, Obj: map[string]value.Value{"x": value.NewNumeric(1), "y": value.NewString("v")}},
			right: value.Value{Type: value.ValStruct, Obj: map[string]value.Value{"y": value.NewString("v"), "x": value.NewNumeric(1)}},
			want:  true,
		},
		{
			name:  "different structs",
			left:  value.Value{Type: value.ValStruct, Obj: map[string]value.Value{"x": value.NewNumeric(1)}},
			right: value.Value{Type: value.ValStruct, Obj: map[string]value.Value{"x": value.NewNumeric(2)}},
			want:  false,
		},
		{
			name:  "equal maps ignore entry order",
			left:  testMap(value.MapEntry{Key: value.NewString("x"), Value: value.NewNumeric(1)}, value.MapEntry{Key: value.NewString("y"), Value: value.NewNumeric(2)}),
			right: testMap(value.MapEntry{Key: value.NewString("y"), Value: value.NewNumeric(2)}, value.MapEntry{Key: value.NewString("x"), Value: value.NewNumeric(1)}),
			want:  true,
		},
		{
			name:  "different maps",
			left:  testMap(value.MapEntry{Key: value.NewString("x"), Value: value.NewNumeric(1)}),
			right: testMap(value.MapEntry{Key: value.NewString("x"), Value: value.NewNumeric(2)}),
			want:  false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := value.EqualValues(test.left, test.right); got != test.want {
				t.Fatalf("EqualValues(%v, %v) = %t, want %t", test.left, test.right, got, test.want)
			}
		})
	}
}

func TestEqualValuesUsesIdentityForCallableValues(t *testing.T) {
	function := &value.FunctionObject{Name: "first"}
	otherFunction := &value.FunctionObject{Name: "second"}
	closure := value.NewClosure(function, nil)
	otherClosure := value.NewClosure(function, nil)

	tests := []struct {
		name  string
		left  value.Value
		right value.Value
		want  bool
	}{
		{"same function", value.Value{Type: value.ValFunction, Obj: function}, value.Value{Type: value.ValFunction, Obj: function}, true},
		{"different functions", value.Value{Type: value.ValFunction, Obj: function}, value.Value{Type: value.ValFunction, Obj: otherFunction}, false},
		{"same closure", closure, closure, true},
		{"different closures", closure, otherClosure, false},
		{"same builtin", value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(testBuiltinOne)}, value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(testBuiltinOne)}, true},
		{"different builtins", value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(testBuiltinOne)}, value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(testBuiltinTwo)}, false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := value.EqualValues(test.left, test.right); got != test.want {
				t.Fatalf("EqualValues(%v, %v) = %t, want %t", test.left, test.right, got, test.want)
			}
		})
	}
}

func TestEqualValuesHandlesCyclicComposites(t *testing.T) {
	leftFields := map[string]value.Value{}
	rightFields := map[string]value.Value{}
	leftFields["self"] = value.Value{Type: value.ValStruct, Obj: leftFields}
	rightFields["self"] = value.Value{Type: value.ValStruct, Obj: rightFields}

	left := value.Value{Type: value.ValStruct, Obj: leftFields}
	right := value.Value{Type: value.ValStruct, Obj: rightFields}
	if !value.EqualValues(left, right) {
		t.Fatal("structs with matching self-references should compare equal")
	}

	leftItems := make([]value.Value, 1)
	rightItems := make([]value.Value, 1)
	leftList := value.Value{Type: value.ValList, Obj: leftItems}
	rightList := value.Value{Type: value.ValList, Obj: rightItems}
	leftItems[0] = leftList
	rightItems[0] = rightList
	if !value.EqualValues(leftList, rightList) {
		t.Fatal("lists with matching self-references should compare equal")
	}

	leftMap := value.NewMap()
	rightMap := value.NewMap()
	leftObject := leftMap.Obj.(*value.MapObject)
	rightObject := rightMap.Obj.(*value.MapObject)
	key := value.NewString("self")
	mapKey, err := value.MapKey(key)
	if err != nil {
		t.Fatal(err)
	}
	leftObject.Index[mapKey] = 0
	leftObject.Entries = append(leftObject.Entries, value.MapEntry{Key: key, Value: leftMap})
	rightObject.Index[mapKey] = 0
	rightObject.Entries = append(rightObject.Entries, value.MapEntry{Key: key, Value: rightMap})
	if !value.EqualValues(leftMap, rightMap) {
		t.Fatal("maps with matching self-references should compare equal")
	}
}

func testBuiltinOne([]value.Value) (value.Value, error) {
	return value.NewNone(), nil
}

func testBuiltinTwo([]value.Value) (value.Value, error) {
	return value.NewNone(), nil
}

func testMap(entries ...value.MapEntry) value.Value {
	m := value.NewMap()
	obj := m.Obj.(*value.MapObject)
	for _, entry := range entries {
		key, err := value.MapKey(entry.Key)
		if err != nil {
			panic(err)
		}
		obj.Index[key] = len(obj.Entries)
		obj.Entries = append(obj.Entries, entry)
	}
	return m
}
