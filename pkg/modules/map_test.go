package modules

import (
	"plain/pkg/value"
	"testing"
)

func TestMapModuleBasicOperations(t *testing.T) {
	module := GetMapModule()
	m := callModule(t, module, "Empty")
	m = callModule(t, module, "Set", m, value.NewString("a"), value.NewNumeric(1))
	m = callModule(t, module, "Set", m, value.NewNumeric(2), value.NewString("two"))

	if got := callModule(t, module, "Len", m); got.Num != 2 {
		t.Fatalf("Map.Len() = %v, want 2", got.Num)
	}
	if got := callModule(t, module, "Has", m, value.NewString("a")); !got.Bool {
		t.Fatal("Map.Has() should find key a")
	}
	if got := callModule(t, module, "Get", m, value.NewNumeric(2)); got.Type != value.ValString || got.Str != "two" {
		t.Fatalf("Map.Get() = %v, want two", got)
	}
	if got := callModule(t, module, "GetOr", m, value.NewString("missing"), value.NewNumeric(9)); got.Num != 9 {
		t.Fatalf("Map.GetOr() = %v, want 9", got)
	}
	m2 := callModule(t, module, "Remove", m, value.NewString("a"))
	if got := callModule(t, module, "Len", m2); got.Num != 1 {
		t.Fatalf("Map.Remove() len = %v, want 1", got.Num)
	}
	if got := callModule(t, module, "Len", m); got.Num != 2 {
		t.Fatalf("Map.Remove() mutated original len = %v, want 2", got.Num)
	}
}

func TestMapModuleRejectsCompositeKeys(t *testing.T) {
	module := GetMapModule()
	m := callModule(t, module, "Empty")
	exports := module.Obj.(map[string]value.Value)
	setFn := exports["Set"].Obj.(value.BuiltinFunction)
	_, err := setFn([]value.Value{m, value.Value{Type: value.ValList, Obj: []value.Value{}}, value.NewNumeric(1)})
	if err == nil {
		t.Fatal("Map.Set() accepted a list key")
	}
}
