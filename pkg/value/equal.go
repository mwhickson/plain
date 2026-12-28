package value

import "reflect"

type compositePair struct {
	typeID      ValueType
	left, right uintptr
}

func EqualValues(a, b Value) bool {
	return equalValues(a, b, make(map[compositePair]struct{}))
}

func equalValues(a, b Value, seen map[compositePair]struct{}) bool {
	if a.Type != b.Type {
		return false
	}

	switch a.Type {
	case ValNone:
		return true
	case ValBoolean, ValNumeric, ValString:
		return ScalarEqual(a, b)
	case ValList:
		left, leftOK := a.Obj.([]Value)
		right, rightOK := b.Obj.([]Value)
		if !leftOK || !rightOK || len(left) != len(right) {
			return false
		}
		if previouslyCompared(a, b, seen) {
			return true
		}
		for i := range left {
			if !equalValues(left[i], right[i], seen) {
				return false
			}
		}
		return true
	case ValMap:
		left, leftOK := a.Obj.(*MapObject)
		right, rightOK := b.Obj.(*MapObject)
		if !leftOK || !rightOK || left == nil || right == nil || len(left.Entries) != len(right.Entries) {
			return false
		}
		if previouslyCompared(a, b, seen) {
			return true
		}
		for _, leftEntry := range left.Entries {
			key, err := MapKey(leftEntry.Key)
			if err != nil {
				return false
			}
			rightIndex, exists := right.Index[key]
			if !exists || rightIndex < 0 || rightIndex >= len(right.Entries) {
				return false
			}
			rightEntry := right.Entries[rightIndex]
			rightKey, err := MapKey(rightEntry.Key)
			if err != nil || key != rightKey || !equalValues(leftEntry.Value, rightEntry.Value, seen) {
				return false
			}
		}
		return true
	case ValStruct:
		left, leftOK := a.Obj.(map[string]Value)
		right, rightOK := b.Obj.(map[string]Value)
		if !leftOK || !rightOK || len(left) != len(right) {
			return false
		}
		if previouslyCompared(a, b, seen) {
			return true
		}
		for name, leftValue := range left {
			rightValue, exists := right[name]
			if !exists || !equalValues(leftValue, rightValue, seen) {
				return false
			}
		}
		return true
	case ValFunction:
		left, leftOK := a.Obj.(*FunctionObject)
		right, rightOK := b.Obj.(*FunctionObject)
		return leftOK && rightOK && left != nil && left == right
	case ValClosure:
		left, leftOK := a.Obj.(*ClosureObject)
		right, rightOK := b.Obj.(*ClosureObject)
		return leftOK && rightOK && left != nil && left == right
	case ValIterator:
		left, leftOK := a.Obj.(*IteratorObject)
		right, rightOK := b.Obj.(*IteratorObject)
		return leftOK && rightOK && left != nil && left == right
	case ValDatabase, ValTransaction, ValXMLNode, ValHandle:
		left, right := reflect.ValueOf(a.Obj), reflect.ValueOf(b.Obj)
		return left.IsValid() && right.IsValid() &&
			left.Kind() == reflect.Ptr && right.Kind() == reflect.Ptr &&
			!left.IsNil() && !right.IsNil() && left.Pointer() == right.Pointer()
	case ValBuiltin:
		left, leftOK := a.Obj.(BuiltinFunction)
		right, rightOK := b.Obj.(BuiltinFunction)
		return leftOK && rightOK && left != nil && right != nil &&
			reflect.ValueOf(left).Pointer() == reflect.ValueOf(right).Pointer()
	default:
		return false
	}
}

func previouslyCompared(a, b Value, seen map[compositePair]struct{}) bool {
	pair := compositePair{
		typeID: a.Type,
		left:   reflect.ValueOf(a.Obj).Pointer(),
		right:  reflect.ValueOf(b.Obj).Pointer(),
	}
	if _, exists := seen[pair]; exists {
		return true
	}
	seen[pair] = struct{}{}
	return false
}
