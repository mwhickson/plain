package modules

import (
	"fmt"
	"math"
	"plain/pkg/value"
	"sort"
)

func GetListModule() value.Value {
	listModule := map[string]value.Value{
		"Empty":    value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listEmpty)},
		"Len":      value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listLen)},
		"Count":    value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listLen)},
		"Contains": value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listContains)},
		"Append":   value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listAppend)},
		"Delete":   value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listDelete)},
		"Reverse":  value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listReverse)},
		"Update":   value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listUpdate)},
		"Clone":    value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listClone)},
		"Take":     value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listTake)},
		"Skip":     value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listSkip)},
		"Slice":    value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listSlice)},
		"First":    value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listFirst)},
		"Last":     value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listLast)},
		"Sort":     value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listSort)},
		"SortAsc":  value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listSort)},
		"SortDesc": value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listSortDesc)},
		"SortBy":   value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listSortBy)},
		"Concat":   value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listConcat)},
		"Find":     value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(listFind)},
	}
	return value.Value{
		Type: value.ValStruct,
		Obj:  listModule,
	}
}

func listEmpty(args []value.Value) (value.Value, error) {
	if len(args) != 0 {
		return value.NewNone(), fmt.Errorf("List.Empty() takes 0 arguments")
	}
	return value.Value{Type: value.ValList, Obj: []value.Value{}}, nil
}

func listConcat(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValList || args[1].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("List.Concat() requires (List, List)")
	}
	a, b := args[0].Obj.([]value.Value), args[1].Obj.([]value.Value)
	out := make([]value.Value, 0, len(a)+len(b))
	out = append(out, cloneListValues(a)...)
	out = append(out, cloneListValues(b)...)
	return value.Value{Type: value.ValList, Obj: out}, nil
}

func listFind(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("List.Find() requires (List, Numeric or String value)")
	}
	if args[1].Type != value.ValNumeric && args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("List.Find() supports Numeric and String values")
	}
	for i, item := range args[0].Obj.([]value.Value) {
		if item.Type == args[1].Type && value.ScalarEqual(item, args[1]) {
			return value.NewNumeric(float64(i + 1)), nil
		}
	}
	return value.NewNumeric(0), nil
}

func listLen(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("List.Len() requires 1 List argument")
	}
	list := args[0].Obj.([]value.Value)
	return value.NewNumeric(float64(len(list))), nil
}

func listContains(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("List.Contains() requires (List, Value)")
	}
	list := args[0].Obj.([]value.Value)
	target := args[1]

	for _, item := range list {
		if value.ScalarEqual(item, target) {
			return value.NewBoolean(true), nil
		}
	}
	return value.NewBoolean(false), nil
}

func listAppend(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("List.Append() requires (List, Value)")
	}
	list := args[0].Obj.([]value.Value)
	updated := make([]value.Value, len(list)+1)
	copy(updated, list)
	updated[len(list)] = args[1]
	return value.Value{Type: value.ValList, Obj: updated}, nil
}

func listDelete(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("List.Delete() requires (List, Numeric index)")
	}
	list := args[0].Obj.([]value.Value)
	index, err := listIndex(list, args[1], "List.Delete()")
	if err != nil {
		return value.NewNone(), err
	}

	updated := make([]value.Value, len(list)-1)
	copy(updated, list[:index])
	copy(updated[index:], list[index+1:])
	return value.Value{Type: value.ValList, Obj: updated}, nil
}

func listReverse(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("List.Reverse() requires 1 List argument")
	}
	original := args[0].Obj.([]value.Value)
	reversed := make([]value.Value, len(original))
	for i, item := range original {
		reversed[len(original)-1-i] = item
	}
	return value.Value{Type: value.ValList, Obj: reversed}, nil
}

func listUpdate(args []value.Value) (value.Value, error) {
	if len(args) != 3 || args[0].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("List.Update() requires (List, Numeric index, Value)")
	}
	list := args[0].Obj.([]value.Value)
	index, err := listIndex(list, args[1], "List.Update()")
	if err != nil {
		return value.NewNone(), err
	}

	updated := make([]value.Value, len(list))
	copy(updated, list)
	updated[index] = args[2]
	return value.Value{Type: value.ValList, Obj: updated}, nil
}

func listIndex(list []value.Value, indexValue value.Value, function string) (int, error) {
	if indexValue.Type != value.ValNumeric {
		return 0, fmt.Errorf("%s index must be Numeric, got %s", function, indexValue.Type)
	}
	if math.IsNaN(indexValue.Num) || math.IsInf(indexValue.Num, 0) || math.Trunc(indexValue.Num) != indexValue.Num {
		return 0, fmt.Errorf("%s index must be a finite whole number, got %v", function, indexValue.Num)
	}
	if indexValue.Num < 1 || indexValue.Num > float64(len(list)) {
		return 0, fmt.Errorf("%s index %v out of bounds (length %d)", function, indexValue.Num, len(list))
	}
	return int(indexValue.Num) - 1, nil
}

func cloneListValues(list []value.Value) []value.Value {
	out := make([]value.Value, len(list))
	for i, item := range list {
		out[i] = value.Clone(item)
	}
	return out
}

func listClone(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("List.Clone() requires 1 List argument")
	}
	return value.Value{Type: value.ValList, Obj: cloneListValues(args[0].Obj.([]value.Value))}, nil
}

func listTake(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValList || args[1].Type != value.ValNumeric {
		return value.NewNone(), fmt.Errorf("List.Take() requires (List, Numeric)")
	}
	n, err := listCount(args[1], "List.Take()")
	if err != nil {
		return value.NewNone(), err
	}
	list := args[0].Obj.([]value.Value)
	if n < 0 {
		n = 0
	}
	if n > len(list) {
		n = len(list)
	}
	return value.Value{Type: value.ValList, Obj: cloneListValues(list[:n])}, nil
}

func listSkip(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValList || args[1].Type != value.ValNumeric {
		return value.NewNone(), fmt.Errorf("List.Skip() requires (List, Numeric)")
	}
	n, err := listCount(args[1], "List.Skip()")
	if err != nil {
		return value.NewNone(), err
	}
	list := args[0].Obj.([]value.Value)
	if n < 0 {
		n = 0
	}
	if n > len(list) {
		n = len(list)
	}
	return value.Value{Type: value.ValList, Obj: cloneListValues(list[n:])}, nil
}

func listSlice(args []value.Value) (value.Value, error) {
	if (len(args) != 2 && len(args) != 3) || args[0].Type != value.ValList || args[1].Type != value.ValNumeric || (len(args) == 3 && args[2].Type != value.ValNumeric) {
		return value.NewNone(), fmt.Errorf("List.Slice() requires (List, Numeric start, optional Numeric length)")
	}
	list := args[0].Obj.([]value.Value)
	startIndex, err := listCount(args[1], "List.Slice() start")
	if err != nil || startIndex < 1 || startIndex > len(list)+1 {
		return value.NewNone(), fmt.Errorf("List.Slice() start must be a whole-number index from 1 through %d", len(list)+1)
	}
	start := startIndex - 1
	end := len(list)
	if len(args) == 3 {
		length, err := listCount(args[2], "List.Slice() length")
		if err != nil {
			return value.NewNone(), err
		}
		end = start + length
		if end > len(list) {
			end = len(list)
		}
	}
	return value.Value{Type: value.ValList, Obj: cloneListValues(list[start:end])}, nil
}

func listCount(v value.Value, name string) (int, error) {
	if v.Type != value.ValNumeric || math.IsNaN(v.Num) || math.IsInf(v.Num, 0) || math.Trunc(v.Num) != v.Num || v.Num < 0 || v.Num > float64(int(^uint(0)>>1)) {
		return 0, fmt.Errorf("%s count must be a non-negative whole-number Numeric", name)
	}
	return int(v.Num), nil
}

func listFirst(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 || args[0].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("List.First() requires (List, optional default)")
	}
	list := args[0].Obj.([]value.Value)
	if len(list) == 0 {
		if len(args) == 2 {
			return value.Clone(args[1]), nil
		}
		return value.NewNone(), nil
	}
	return value.Clone(list[0]), nil
}

func listLast(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 || args[0].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("List.Last() requires (List, optional default)")
	}
	list := args[0].Obj.([]value.Value)
	if len(list) == 0 {
		if len(args) == 2 {
			return value.Clone(args[1]), nil
		}
		return value.NewNone(), nil
	}
	return value.Clone(list[len(list)-1]), nil
}

func compareValues(a, b value.Value) (int, error) {
	if a.Type != b.Type {
		return 0, fmt.Errorf("cannot compare %s and %s", a.Type, b.Type)
	}
	switch a.Type {
	case value.ValNumeric:
		if a.Num < b.Num {
			return -1, nil
		}
		if a.Num > b.Num {
			return 1, nil
		}
		return 0, nil
	case value.ValString:
		if a.Str < b.Str {
			return -1, nil
		}
		if a.Str > b.Str {
			return 1, nil
		}
		return 0, nil
	case value.ValBoolean:
		ai, bi := 0, 0
		if a.Bool {
			ai = 1
		}
		if b.Bool {
			bi = 1
		}
		if ai < bi {
			return -1, nil
		}
		if ai > bi {
			return 1, nil
		}
		return 0, nil
	default:
		return 0, fmt.Errorf("cannot sort values of type %s", a.Type)
	}
}

func listSort(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("List.Sort() requires 1 List argument")
	}
	list := cloneListValues(args[0].Obj.([]value.Value))
	var sortErr error
	sort.SliceStable(list, func(i, j int) bool {
		if sortErr != nil {
			return false
		}
		cmp, err := compareValues(list[i], list[j])
		if err != nil {
			sortErr = err
			return false
		}
		return cmp < 0
	})
	if sortErr != nil {
		return value.NewNone(), sortErr
	}
	return value.Value{Type: value.ValList, Obj: list}, nil
}

func listSortDesc(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("List.SortDesc() requires 1 List argument")
	}
	list := cloneListValues(args[0].Obj.([]value.Value))
	var sortErr error
	sort.SliceStable(list, func(i, j int) bool {
		if sortErr != nil {
			return false
		}
		cmp, err := compareValues(list[i], list[j])
		if err != nil {
			sortErr = err
			return false
		}
		return cmp > 0
	})
	if sortErr != nil {
		return value.NewNone(), sortErr
	}
	return value.Value{Type: value.ValList, Obj: list}, nil
}

func listSortBy(args []value.Value) (value.Value, error) {
	if len(args) < 2 || len(args) > 3 || args[0].Type != value.ValList || args[1].Type != value.ValString || (len(args) == 3 && args[2].Type != value.ValString) {
		return value.NewNone(), fmt.Errorf("List.SortBy() requires (List, String field, optional String direction)")
	}
	field := args[1].Str
	desc := false
	if len(args) == 3 {
		switch args[2].Str {
		case "Asc", "asc":
			desc = false
		case "Desc", "desc":
			desc = true
		default:
			return value.NewNone(), fmt.Errorf("List.SortBy() direction must be \"Asc\" or \"Desc\"")
		}
	}
	list := cloneListValues(args[0].Obj.([]value.Value))
	var sortErr error
	sort.SliceStable(list, func(i, j int) bool {
		if sortErr != nil {
			return false
		}
		ai, okA := list[i].Obj.(map[string]value.Value)
		bj, okB := list[j].Obj.(map[string]value.Value)
		if !okA || !okB || list[i].Type != value.ValStruct || list[j].Type != value.ValStruct {
			sortErr = fmt.Errorf("List.SortBy() requires a List of Struct values")
			return false
		}
		av, okA := ai[field]
		bv, okB := bj[field]
		if !okA || !okB {
			sortErr = fmt.Errorf("List.SortBy() field %q not found on Struct", field)
			return false
		}
		cmp, err := compareValues(av, bv)
		if err != nil {
			sortErr = err
			return false
		}
		if desc {
			return cmp > 0
		}
		return cmp < 0
	})
	if sortErr != nil {
		return value.NewNone(), sortErr
	}
	return value.Value{Type: value.ValList, Obj: list}, nil
}
