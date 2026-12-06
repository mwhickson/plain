package modules

import (
	"fmt"
	"math"
	"plain/pkg/value"
)

type ExitRequest struct {
	Code int
}

func (e *ExitRequest) Error() string {
	return fmt.Sprintf("EXIT_REQUESTED_%d", e.Code)
}

// Global reference for the registered runtime error handler function/closure
var GlobalErrorHandler value.Value

func GetSystemModule() value.Value {
	systemMap := map[string]value.Value{
		"SetErrorHandler": {
			Type: value.ValBuiltin,
			Obj: value.BuiltinFunction(func(args []value.Value) (value.Value, error) {
				if len(args) != 1 {
					return value.NewNone(), fmt.Errorf("System.SetErrorHandler expects exactly one function argument")
				}
				fnArg := args[0]
				if fnArg.Type != value.ValFunction && fnArg.Type != value.ValClosure && fnArg.Type != value.ValBuiltin {
					return value.NewNone(), fmt.Errorf("type error: error handler must be a function, got %s", fnArg.Type)
				}
				GlobalErrorHandler = fnArg
				return value.NewNone(), nil
			}),
		},
		"Exit": {
			Type: value.ValBuiltin,
			Obj: value.BuiltinFunction(func(args []value.Value) (value.Value, error) {
				if len(args) != 1 || args[0].Type != value.ValNumeric {
					return value.NewNone(), fmt.Errorf("System.Exit() requires 1 Numeric status code")
				}
				if math.IsNaN(args[0].Num) || math.IsInf(args[0].Num, 0) || math.Trunc(args[0].Num) != args[0].Num || args[0].Num < math.MinInt32 || args[0].Num > math.MaxInt32 {
					return value.NewNone(), fmt.Errorf("System.Exit() status code must be a whole number in the signed 32-bit range")
				}
				code := args[0].Num
				return value.NewNone(), &ExitRequest{Code: int(code)}
			}),
		},
	}

	return value.Value{
		Type: value.ValStruct,
		Obj:  systemMap,
	}
}
