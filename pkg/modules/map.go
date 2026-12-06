package modules

import (
	"fmt"
	"plain/pkg/value"
	"sort"
)

func GetMapModule() value.Value {
	return value.Value{
		Type: value.ValStruct,
		Obj: map[string]value.Value{
			"Empty":       {Type: value.ValBuiltin, Obj: value.BuiltinFunction(mapEmpty)},
			"Len":         {Type: value.ValBuiltin, Obj: value.BuiltinFunction(mapLen)},
			"Count":       {Type: value.ValBuiltin, Obj: value.BuiltinFunction(mapLen)},
			"Has":         {Type: value.ValBuiltin, Obj: value.BuiltinFunction(mapHas)},
			"ContainsKey": {Type: value.ValBuiltin, Obj: value.BuiltinFunction(mapHas)},
			"Get":         {Type: value.ValBuiltin, Obj: value.BuiltinFunction(mapGet)},
			"GetOr":       {Type: value.ValBuiltin, Obj: value.BuiltinFunction(mapGetOr)},
			"Set":         {Type: value.ValBuiltin, Obj: value.BuiltinFunction(mapSet)},
			"Remove":      {Type: value.ValBuiltin, Obj: value.BuiltinFunction(mapRemove)},
			"Delete":      {Type: value.ValBuiltin, Obj: value.BuiltinFunction(mapRemove)},
			"Keys":        {Type: value.ValBuiltin, Obj: value.BuiltinFunction(mapKeys)},
			"Values":      {Type: value.ValBuiltin, Obj: value.BuiltinFunction(mapValues)},
			"Entries":     {Type: value.ValBuiltin, Obj: value.BuiltinFunction(mapEntries)},
		},
	}
}

func mapArg(args []value.Value, name string, min, max int) (*value.MapObject, error) {
	if len(args) < min || len(args) > max || args[0].Type != value.ValMap {
		return nil, fmt.Errorf("%s requires a Map argument", name)
	}
	m, ok := args[0].Obj.(*value.MapObject)
	if !ok || m == nil {
		return nil, fmt.Errorf("%s received a malformed Map", name)
	}
	return m, nil
}

func cloneMapObject(m *value.MapObject) *value.MapObject {
	cloned := &value.MapObject{Entries: make([]value.MapEntry, len(m.Entries)), Index: make(map[string]int, len(m.Index))}
	for i, e := range m.Entries {
		cloned.Entries[i] = value.MapEntry{Key: value.Clone(e.Key), Value: value.Clone(e.Value)}
	}
	for k, v := range m.Index {
		cloned.Index[k] = v
	}
	return cloned
}

func mapEmpty(args []value.Value) (value.Value, error) {
	if len(args) != 0 {
		return value.NewNone(), fmt.Errorf("Map.Empty() requires no arguments")
	}
	return value.NewMap(), nil
}

func mapLen(args []value.Value) (value.Value, error) {
	m, err := mapArg(args, "Map.Len()", 1, 1)
	if err != nil {
		return value.NewNone(), err
	}
	return value.NewNumeric(float64(len(m.Entries))), nil
}

func mapHas(args []value.Value) (value.Value, error) {
	m, err := mapArg(args, "Map.Has()", 2, 2)
	if err != nil {
		return value.NewNone(), err
	}
	key, keyErr := value.MapKey(args[1])
	if keyErr != nil {
		return value.NewNone(), keyErr
	}
	_, ok := m.Index[key]
	return value.NewBoolean(ok), nil
}

func mapGet(args []value.Value) (value.Value, error) {
	m, err := mapArg(args, "Map.Get()", 2, 2)
	if err != nil {
		return value.NewNone(), err
	}
	key, keyErr := value.MapKey(args[1])
	if keyErr != nil {
		return value.NewNone(), keyErr
	}
	idx, ok := m.Index[key]
	if !ok {
		return value.NewNone(), nil
	}
	return value.Clone(m.Entries[idx].Value), nil
}

func mapGetOr(args []value.Value) (value.Value, error) {
	m, err := mapArg(args, "Map.GetOr()", 3, 3)
	if err != nil {
		return value.NewNone(), err
	}
	key, keyErr := value.MapKey(args[1])
	if keyErr != nil {
		return value.NewNone(), keyErr
	}
	idx, ok := m.Index[key]
	if !ok {
		return value.Clone(args[2]), nil
	}
	return value.Clone(m.Entries[idx].Value), nil
}

func mapSet(args []value.Value) (value.Value, error) {
	m, err := mapArg(args, "Map.Set()", 3, 3)
	if err != nil {
		return value.NewNone(), err
	}
	key, keyErr := value.MapKey(args[1])
	if keyErr != nil {
		return value.NewNone(), keyErr
	}
	cloned := cloneMapObject(m)
	if idx, ok := cloned.Index[key]; ok {
		cloned.Entries[idx].Value = value.Clone(args[2])
	} else {
		cloned.Index[key] = len(cloned.Entries)
		cloned.Entries = append(cloned.Entries, value.MapEntry{Key: value.Clone(args[1]), Value: value.Clone(args[2])})
	}
	return value.Value{Type: value.ValMap, Obj: cloned}, nil
}

func mapRemove(args []value.Value) (value.Value, error) {
	m, err := mapArg(args, "Map.Remove()", 2, 2)
	if err != nil {
		return value.NewNone(), err
	}
	key, keyErr := value.MapKey(args[1])
	if keyErr != nil {
		return value.NewNone(), keyErr
	}
	idx, ok := m.Index[key]
	if !ok {
		return value.Value{Type: value.ValMap, Obj: cloneMapObject(m)}, nil
	}
	cloned := &value.MapObject{Entries: make([]value.MapEntry, 0, len(m.Entries)-1), Index: make(map[string]int, len(m.Entries)-1)}
	for i, e := range m.Entries {
		if i == idx {
			continue
		}
		k, _ := value.MapKey(e.Key)
		cloned.Index[k] = len(cloned.Entries)
		cloned.Entries = append(cloned.Entries, value.MapEntry{Key: value.Clone(e.Key), Value: value.Clone(e.Value)})
	}
	return value.Value{Type: value.ValMap, Obj: cloned}, nil
}

func mapKeys(args []value.Value) (value.Value, error) {
	m, err := mapArg(args, "Map.Keys()", 1, 1)
	if err != nil {
		return value.NewNone(), err
	}
	keys := make([]value.Value, len(m.Entries))
	for i, e := range m.Entries {
		keys[i] = value.Clone(e.Key)
	}
	return value.Value{Type: value.ValList, Obj: keys}, nil
}

func mapValues(args []value.Value) (value.Value, error) {
	m, err := mapArg(args, "Map.Values()", 1, 1)
	if err != nil {
		return value.NewNone(), err
	}
	vals := make([]value.Value, len(m.Entries))
	for i, e := range m.Entries {
		vals[i] = value.Clone(e.Value)
	}
	return value.Value{Type: value.ValList, Obj: vals}, nil
}

func mapEntries(args []value.Value) (value.Value, error) {
	m, err := mapArg(args, "Map.Entries()", 1, 1)
	if err != nil {
		return value.NewNone(), err
	}
	entries := make([]value.Value, len(m.Entries))
	for i, e := range m.Entries {
		entries[i] = value.Value{Type: value.ValStruct, Obj: map[string]value.Value{
			"Key":   value.Clone(e.Key),
			"Value": value.Clone(e.Value),
		}}
	}
	// keep insertion order; callers can sort
	_ = sort.Slice
	return value.Value{Type: value.ValList, Obj: entries}, nil
}
