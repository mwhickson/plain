package value

import (
	"fmt"
	"math"
	"strings"
)

const (
	ValNone ValueType = iota
	ValBoolean
	ValBuiltin
	ValClosure
	ValFunction
	ValIterator
	ValList
	ValMap
	ValNumeric
	ValString
	ValStruct
	ValDatabase
	ValTransaction
	ValXMLNode
	ValHandle
)

type BuiltinFunction func(args []Value) (Value, error)

type ClosureObject struct {
	Fn   *FunctionObject
	Free []Value
}

type FunctionObject struct {
	Name                  string
	InstructionStartIndex int
	ParamCount            int
	LocalVarCount         int
	ReturnType            string
}

type MapEntry struct {
	Key   Value
	Value Value
}

type MapObject struct {
	Entries []MapEntry
	Index   map[string]int
}

func NewMap() Value {
	return Value{Type: ValMap, Obj: &MapObject{Entries: []MapEntry{}, Index: map[string]int{}}}
}

type IteratorObject struct {
	List  []Value
	Map   *MapObject
	Index int
}

// Value represents a dynamic scalar or composite object in the PLAIN VM.
type Value struct {
	Type ValueType
	Num  float64
	Str  string
	Bool bool
	Obj  any // Holds List ([]Value) or Struct (map[string]Value)
}

// ValueType represents the internal type tag for PLAIN runtime values.
type ValueType byte

// Helper Constructors

func NewNone() Value {
	return Value{Type: ValNone}
}

func NewBoolean(b bool) Value {
	var numVal float64
	if b {
		numVal = 1
	} else {
		numVal = 0
	}
	return Value{Type: ValBoolean, Num: numVal, Bool: b}
}

func NewClosure(fn *FunctionObject, free []Value) Value {
	return Value{
		Type: ValClosure,
		Obj:  &ClosureObject{Fn: fn, Free: free},
	}
}

func NewNumeric(n float64) Value {
	return Value{Type: ValNumeric, Num: n}
}

func NewString(s string) Value {
	return Value{Type: ValString, Str: s} // assuming Str field exists
}

// ScalarEqual compares scalar values by type and scalar payload.
func ScalarEqual(a, b Value) bool {
	if a.Type != b.Type {
		return false
	}
	switch a.Type {
	case ValNone:
		return true
	case ValBoolean:
		return a.Bool == b.Bool
	case ValNumeric:
		return a.Num == b.Num
	case ValString:
		return a.Str == b.Str
	default:
		return false
	}
}

// Clone returns a deep copy of composite runtime values. Scalars, functions,
// closures, and builtins are returned as-is because they are immutable or
// identity-carrying runtime objects.
func Clone(v Value) Value {
	switch v.Type {
	case ValList:
		list, ok := v.Obj.([]Value)
		if !ok {
			v.Obj = []Value{}
			return v
		}
		cloned := make([]Value, len(list))
		for i, item := range list {
			cloned[i] = Clone(item)
		}
		v.Obj = cloned
		return v
	case ValMap:
		m, ok := v.Obj.(*MapObject)
		if !ok || m == nil {
			v.Obj = &MapObject{Entries: []MapEntry{}, Index: map[string]int{}}
			return v
		}
		cloned := &MapObject{Entries: make([]MapEntry, len(m.Entries)), Index: make(map[string]int, len(m.Entries))}
		for i, entry := range m.Entries {
			key := Clone(entry.Key)
			cloned.Entries[i] = MapEntry{Key: key, Value: Clone(entry.Value)}
			if mk, err := MapKey(key); err == nil {
				cloned.Index[mk] = i
			}
		}
		v.Obj = cloned
		return v
	case ValStruct:
		fields, ok := v.Obj.(map[string]Value)
		if !ok {
			v.Obj = map[string]Value{}
			return v
		}
		cloned := make(map[string]Value, len(fields))
		for name, field := range fields {
			cloned[name] = Clone(field)
		}
		v.Obj = cloned
		return v
	default:
		return v
	}
}

// MapKey returns a stable string representation for supported map key types.
func MapKey(v Value) (string, error) {
	switch v.Type {
	case ValBoolean:
		if v.Bool {
			return "b:true", nil
		}
		return "b:false", nil
	case ValNumeric:
		if v.Num == 0 {
			return "n:0", nil
		}
		return fmt.Sprintf("n:%x", mathFloat64bits(v.Num)), nil
	case ValString:
		return "s:" + v.Str, nil
	default:
		return "", fmt.Errorf("Map keys must be String, Numeric, or Boolean, got %s", v.Type)
	}
}

func mathFloat64bits(f float64) uint64 {
	return math.Float64bits(f)
}

func (v Value) MatchesTypeName(typeName string) bool {
	switch typeName {
	case "Boolean":
		return v.Type == ValBoolean
	case "Database":
		return v.Type == ValDatabase
	case "Handle":
		return v.Type == ValHandle
	case "List":
		return v.Type == ValList
	case "Map":
		return v.Type == ValMap
	case "None":
		return v.Type == ValNone
	case "Numeric":
		return v.Type == ValNumeric
	case "String":
		return v.Type == ValString
	case "Transaction":
		return v.Type == ValTransaction
	case "XMLNode":
		return v.Type == ValXMLNode
	default:
		return true // Custom structs or untyped can pass for now
	}
}

// String returns a human-readable representation of the Value.
func (v Value) String() string {
	switch v.Type {
	case ValNone:
		return "None"
	case ValBoolean:
		if v.Bool {
			return "True"
		}
		return "False"
	case ValBuiltin:
		return "<builtin>"
	case ValClosure:
		cl, ok := v.Obj.(*ClosureObject)
		if !ok || cl == nil || cl.Fn == nil {
			return "<closure?>"
		}
		return fmt.Sprintf("<closure %s>", cl.Fn.Name)
	case ValFunction:
		fn, ok := v.Obj.(*FunctionObject)
		if !ok || fn == nil {
			return "<fn?>"
		}
		return fmt.Sprintf("<fn %s>", fn.Name)
	case ValIterator:
		return "<iterator>"
	case ValList:
		list, ok := v.Obj.([]Value)
		if !ok {
			return "[]"
		}
		elements := []string{}
		for _, el := range list {
			elements = append(elements, el.String())
		}
		return "[" + strings.Join(elements, ", ") + "]"
	case ValMap:
		m, ok := v.Obj.(*MapObject)
		if !ok || m == nil {
			return "Map{}"
		}
		pairs := make([]string, 0, len(m.Entries))
		for _, entry := range m.Entries {
			pairs = append(pairs, entry.Key.String()+": "+entry.Value.String())
		}
		return "Map{" + strings.Join(pairs, ", ") + "}"
	case ValNumeric:
		return fmt.Sprintf("%g", v.Num)
	case ValString:
		return v.Str
	case ValStruct:
		m, ok := v.Obj.(map[string]Value)
		if !ok {
			return "{}"
		}
		pairs := []string{}
		for k, val := range m {
			pairs = append(pairs, k+": "+val.String())
		}
		return "{" + strings.Join(pairs, ", ") + "}"
	case ValDatabase:
		return "<database>"
	case ValTransaction:
		return "<transaction>"
	case ValXMLNode:
		return "<xml node>"
	case ValHandle:
		return "<handle>"
	default:
		return "Unknown"
	}
}

func (vt ValueType) String() string {
	switch vt {
	case ValNone:
		return "None"
	case ValBoolean:
		return "Boolean"
	case ValBuiltin:
		return "Builtin"
	case ValClosure:
		return "Closure"
	case ValFunction:
		return "Function"
	case ValIterator:
		return "Iterator"
	case ValList:
		return "List"
	case ValMap:
		return "Map"
	case ValNumeric:
		return "Numeric"
	case ValString:
		return "String"
	case ValStruct:
		return "Struct"
	case ValDatabase:
		return "Database"
	case ValTransaction:
		return "Transaction"
	case ValXMLNode:
		return "XMLNode"
	case ValHandle:
		return "Handle"
	default:
		return "Unknown"
	}
}
