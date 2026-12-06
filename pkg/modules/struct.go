package modules

import (
	"fmt"
	"plain/pkg/value"
	"sort"
)

func GetStructModule() value.Value {
	structModule := map[string]value.Value{
		"Keys":        value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(structKeys)},
		"HasKey":      value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(structHasKey)},
		"Clone":       value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(structClone)},
		"ToMap":       value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(structToMap)},
		"ContainsKey": value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(structHasKey)},
	}
	return value.Value{
		Type: value.ValStruct,
		Obj:  structModule,
	}
}

func structClone(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValStruct {
		return value.NewNone(), fmt.Errorf("Struct.Clone() requires 1 Struct argument")
	}
	return value.Clone(args[0]), nil
}

func structToMap(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValStruct {
		return value.NewNone(), fmt.Errorf("Struct.ToMap() requires 1 Struct argument")
	}
	fields := args[0].Obj.(map[string]value.Value)
	out := value.NewMap()
	m := out.Obj.(*value.MapObject)
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		item := fields[key]
		k := value.NewString(key)
		mk, _ := value.MapKey(k)
		m.Index[mk] = len(m.Entries)
		m.Entries = append(m.Entries, value.MapEntry{Key: k, Value: value.Clone(item)})
	}
	return out, nil
}

func structKeys(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValStruct {
		return value.NewNone(), fmt.Errorf("Struct.Keys() requires 1 Struct argument")
	}
	m := args[0].Obj.(map[string]value.Value)
	keys := make([]value.Value, 0, len(m))
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		keys = append(keys, value.NewString(k))
	}
	return value.Value{Type: value.ValList, Obj: keys}, nil
}

func structHasKey(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValStruct || args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("Struct.HasKey() requires (Struct, String keyName)")
	}
	m := args[0].Obj.(map[string]value.Value)
	keyName := args[1].Str
	_, exists := m[keyName]
	return value.NewBoolean(exists), nil
}
