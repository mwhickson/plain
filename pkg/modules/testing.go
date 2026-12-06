package modules

import (
	"fmt"

	"plain/pkg/value"
)

type TestingActionExecutor func(action value.Value) (value.Value, error)

var testingActionExecutor TestingActionExecutor

func SetTestingActionExecutor(executor TestingActionExecutor) {
	testingActionExecutor = executor
}

func GetTestingModule() value.Value {
	return value.Value{
		Type: value.ValStruct,
		Obj: map[string]value.Value{
			"Assert":   {Type: value.ValBuiltin, Obj: value.BuiltinFunction(testingAssert)},
			"Equal":    {Type: value.ValBuiltin, Obj: value.BuiltinFunction(testingEqual)},
			"NotEqual": {Type: value.ValBuiltin, Obj: value.BuiltinFunction(testingNotEqual)},
			"Throws":   {Type: value.ValBuiltin, Obj: value.BuiltinFunction(testingThrows)},
		},
	}
}

func testingAssert(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 || args[0].Type != value.ValBoolean {
		return value.NewNone(), fmt.Errorf("Testing.Assert() requires (Boolean condition [, String message])")
	}
	if len(args) == 2 && args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("Testing.Assert() optional message must be String")
	}
	if !args[0].Bool {
		return value.NewNone(), testingFailure("Testing.Assert()", args[1:])
	}
	return value.NewBoolean(true), nil
}

func testingEqual(args []value.Value) (value.Value, error) {
	if len(args) < 2 || len(args) > 3 {
		return value.NewNone(), fmt.Errorf("Testing.Equal() requires (expected, actual [, String message])")
	}
	if len(args) == 3 && args[2].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("Testing.Equal() optional message must be String")
	}
	if !value.EqualValues(args[0], args[1]) {
		message := testingOptionalMessage(args[2:])
		return value.NewNone(), fmt.Errorf("Testing.Equal() failed: expected %s, got %s%s", args[0].String(), args[1].String(), message)
	}
	return value.NewBoolean(true), nil
}

func testingNotEqual(args []value.Value) (value.Value, error) {
	if len(args) < 2 || len(args) > 3 {
		return value.NewNone(), fmt.Errorf("Testing.NotEqual() requires (expected, actual [, String message])")
	}
	if len(args) == 3 && args[2].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("Testing.NotEqual() optional message must be String")
	}
	if value.EqualValues(args[0], args[1]) {
		message := testingOptionalMessage(args[2:])
		return value.NewNone(), fmt.Errorf("Testing.NotEqual() failed: values are equal (%s)%s", args[0].String(), message)
	}
	return value.NewBoolean(true), nil
}

func testingThrows(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 {
		return value.NewNone(), fmt.Errorf("Testing.Throws() requires (Function action [, String message])")
	}
	if len(args) == 2 && args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("Testing.Throws() optional message must be String")
	}

	action := args[0]
	if action.Type != value.ValFunction && action.Type != value.ValClosure && action.Type != value.ValBuiltin {
		return value.NewNone(), fmt.Errorf("Testing.Throws() action must be a Function")
	}

	var err error
	switch action.Type {
	case value.ValBuiltin:
		if fn, ok := action.Obj.(value.BuiltinFunction); ok && fn != nil {
			_, err = fn(nil)
		}
	case value.ValFunction, value.ValClosure:
		if testingActionExecutor == nil {
			return value.NewNone(), fmt.Errorf("Testing.Throws() action execution is unavailable outside the PLAIN VM")
		}
		_, err = testingActionExecutor(action)
	default:
		return value.NewNone(), fmt.Errorf("Testing.Throws() action must be a well-formed Function")
	}

	if err == nil {
		message := testingOptionalMessage(args[1:])
		return value.NewNone(), fmt.Errorf("Testing.Throws() failed: action did not throw%s", message)
	}
	return value.NewBoolean(true), nil
}

func testingFailure(prefix string, messageArgs []value.Value) error {
	if len(messageArgs) == 1 {
		return fmt.Errorf("%s failed: %s", prefix, messageArgs[0].Str)
	}
	return fmt.Errorf("%s failed", prefix)
}

func testingOptionalMessage(args []value.Value) string {
	if len(args) == 1 && args[0].Type == value.ValString && args[0].Str != "" {
		return ": " + args[0].Str
	}
	return ""
}
