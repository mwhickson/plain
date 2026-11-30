package vm_test

import (
	"errors"
	"math"
	"plain/pkg/bytecode"
	"plain/pkg/compiler"
	"plain/pkg/diagnostics"
	"plain/pkg/modules"
	"plain/pkg/parser"
	"plain/pkg/value"
	"plain/pkg/vm"
	"strings"
	"testing"
)

const testGlobalSlot byte = 40

func addConst(t *testing.T, chunk *bytecode.Chunk, val value.Value) byte {
	t.Helper()
	idx, err := chunk.AddConstant(val)
	if err != nil {
		t.Fatal(err)
	}
	return idx
}

func pushIdx(chunk *bytecode.Chunk, idx byte) {
	chunk.WriteOpcode(bytecode.OpPushConst)
	chunk.WriteByte(idx)
}

func pushConst(t *testing.T, chunk *bytecode.Chunk, val value.Value) {
	t.Helper()
	pushIdx(chunk, addConst(t, chunk, val))
}

func pushNumber(t *testing.T, chunk *bytecode.Chunk, n float64) {
	t.Helper()
	pushConst(t, chunk, value.NewNumeric(n))
}

func pushString(t *testing.T, chunk *bytecode.Chunk, s string) {
	t.Helper()
	pushConst(t, chunk, value.NewString(s))
}

func writeJump(chunk *bytecode.Chunk, op bytecode.Opcode, target int) {
	chunk.WriteOpcode(op)
	chunk.WriteByte(byte(target))
	chunk.WriteByte(byte(target >> 8))
}

func addFunctionConst(t *testing.T, chunk *bytecode.Chunk, name string, start, params, locals int) byte {
	t.Helper()
	fn := &value.FunctionObject{
		Name:                  name,
		InstructionStartIndex: start,
		ParamCount:            params,
		LocalVarCount:         locals,
	}
	return addConst(t, chunk, value.Value{Type: value.ValFunction, Obj: fn})
}

func addBuiltinConst(t *testing.T, chunk *bytecode.Chunk, fn value.BuiltinFunction) byte {
	t.Helper()
	return addConst(t, chunk, value.Value{Type: value.ValBuiltin, Obj: fn})
}

func callOp(chunk *bytecode.Chunk, argCount int) {
	chunk.WriteOpcode(bytecode.OpCall)
	chunk.WriteByte(byte(argCount))
}

func runChunk(t *testing.T, chunk *bytecode.Chunk) (*vm.VM, error) {
	t.Helper()
	machine := vm.NewVM(chunk)
	return machine, machine.Run()
}

func topValue(t *testing.T, machine *vm.VM) value.Value {
	t.Helper()
	val, err := machine.Pop()
	if err != nil {
		t.Fatalf("stack is empty: %v", err)
	}
	return val
}

func moduleBuiltin(t *testing.T, module value.Value, name string) value.BuiltinFunction {
	t.Helper()
	exports, ok := module.Obj.(map[string]value.Value)
	if !ok {
		t.Fatal("module has no export map")
	}
	fn, ok := exports[name].Obj.(value.BuiltinFunction)
	if !ok {
		t.Fatalf("module export %s is not a builtin", name)
	}
	return fn
}

func setHandler(machine *vm.VM, handler value.Value) func() {
	previous := modules.GlobalErrorHandler
	modules.GlobalErrorHandler = handler
	return func() { modules.GlobalErrorHandler = previous }
}

func TestVMAddOpcode(t *testing.T) {
	chunk := bytecode.NewChunk()

	// 1. Load Constant 10
	idx1, err := chunk.AddConstant(value.NewNumeric(10))
	if err != nil {
		t.Fatal(err)
	}
	chunk.WriteOpcode(bytecode.OpPushConst)
	chunk.WriteByte(idx1)

	// 2. Load Constant 20
	idx2, err := chunk.AddConstant(value.NewNumeric(20))
	if err != nil {
		t.Fatal(err)
	}
	chunk.WriteOpcode(bytecode.OpPushConst)
	chunk.WriteByte(idx2)

	// 3. Add & Halt
	chunk.WriteOpcode(bytecode.OpAdd)
	chunk.WriteOpcode(bytecode.OpHalt)

	// Diagnostic Disassembly check (prints to stdout during go test -v)
	bytecode.Disassemble(chunk, "Test Addition")

	// Execute VM
	machine := vm.NewVM(chunk)
	if err := machine.Run(); err != nil {
		t.Fatalf("VM execution error: %v", err)
	}

	// Verify top of stack
	result, err := machine.Pop()
	if err != nil {
		t.Fatalf("Failed to pop result: %v", err)
	}

	if result.Type != value.ValNumeric || result.Num != 30 {
		t.Errorf("Expected 30, got %v", result)
	}
}

func TestArithmeticAndTypeErrors(t *testing.T) {
	tests := []struct {
		name    string
		a, b    value.Value
		op      bytecode.Opcode
		wantErr string
	}{
		{"division by zero", value.NewNumeric(1), value.NewNumeric(0), bytecode.OpDiv, "division by zero"},
		{"division type error", value.NewString("x"), value.NewNumeric(2), bytecode.OpDiv, "expects numeric operands"},
		{"multiplication type error", value.NewBoolean(true), value.NewNumeric(2), bytecode.OpMul, "'*' expects numeric operands"},
		{"subtraction type error", value.NewString("x"), value.NewNumeric(2), bytecode.OpSub, "'-' expects numeric operands"},
		{"addition type error", value.NewNone(), value.NewNone(), bytecode.OpAdd, "'+' expects numeric or string operands"},
		{"logical type error", value.NewNumeric(1), value.NewBoolean(true), bytecode.OpAnd, "logical operators expect Boolean operands"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			chunk := bytecode.NewChunk()
			pushConst(t, chunk, test.a)
			pushConst(t, chunk, test.b)
			chunk.WriteOpcode(test.op)
			chunk.WriteOpcode(bytecode.OpHalt)

			_, err := runChunk(t, chunk)
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("error = %v, want it to contain %q", err, test.wantErr)
			}
		})
	}
}

func TestJumpIfFalseTruthiness(t *testing.T) {
	tests := []struct {
		name      string
		condition value.Value
		want      string
	}{
		{"False is falsey", value.NewBoolean(false), "falsey"},
		{"numeric zero is falsey", value.NewNumeric(0), "falsey"},
		{"None is falsey", value.NewNone(), "falsey"},
		{"True is truthy", value.NewBoolean(true), "truthy"},
		{"numeric one is truthy", value.NewNumeric(1), "truthy"},
		{"negative numeric is truthy", value.NewNumeric(-2.5), "truthy"},
		{"string is truthy", value.NewString("false"), "truthy"},
		{"Boolean uses Bool not Num", value.Value{Type: value.ValBoolean, Bool: true, Num: 0}, "truthy"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			chunk := bytecode.NewChunk()
			pushConst(t, chunk, test.condition)
			writeJump(chunk, bytecode.OpJumpIfFalse, 10) // offset of the "falsey" constant
			pushString(t, chunk, "truthy")
			writeJump(chunk, bytecode.OpJump, 12) // offset of Halt
			pushString(t, chunk, "falsey")
			chunk.WriteOpcode(bytecode.OpHalt)

			machine, err := runChunk(t, chunk)
			if err != nil {
				t.Fatalf("VM execution error: %v", err)
			}
			if got := topValue(t, machine); got.Str != test.want {
				t.Fatalf("branch result = %q, want %q", got.Str, test.want)
			}
		})
	}
}

func listOf(vals ...value.Value) value.Value {
	return value.Value{Type: value.ValList, Obj: vals}
}

func TestOpIndexValidAndInvalidIndices(t *testing.T) {
	list := listOf(value.NewString("first"), value.NewString("second"))
	tests := []struct {
		name    string
		left    value.Value
		index   value.Value
		want    string
		wantErr string
	}{
		{"first element", list, value.NewNumeric(1), "first", ""},
		{"last element", list, value.NewNumeric(2), "second", ""},
		{"zero is out of bounds", list, value.NewNumeric(0), "", "index out of bounds: 0"},
		{"past end is out of bounds", list, value.NewNumeric(3), "", "index out of bounds: 3"},
		{"negative is out of bounds", list, value.NewNumeric(-1), "", "index out of bounds: -1"},
		{"fractional index", list, value.NewNumeric(1.5), "", "finite whole number"},
		{"NaN index", list, value.NewNumeric(math.NaN()), "", "finite whole number"},
		{"infinite index", list, value.NewNumeric(math.Inf(1)), "", "finite whole number"},
		{"non-numeric index", list, value.NewString("1"), "", "list index must be numeric"},
		{"non-list target", value.NewString("text"), value.NewNumeric(1), "", "indexing unsupported"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			chunk := bytecode.NewChunk()
			pushConst(t, chunk, test.left)
			pushConst(t, chunk, test.index)
			chunk.WriteOpcode(bytecode.OpIndex)
			chunk.WriteOpcode(bytecode.OpHalt)

			machine, err := runChunk(t, chunk)
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("error = %v, want it to contain %q", err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("VM execution error: %v", err)
			}
			if got := topValue(t, machine); got.Str != test.want {
				t.Fatalf("indexed value = %q, want %q", got.Str, test.want)
			}
		})
	}
}

func TestEqualityUsesScalarEqual(t *testing.T) {
	tests := []struct {
		name string
		a, b value.Value
		op   bytecode.Opcode
		want bool
	}{
		{"equal numerics", value.NewNumeric(2), value.NewNumeric(2), bytecode.OpEq, true},
		{"different numerics", value.NewNumeric(2), value.NewNumeric(3), bytecode.OpEq, false},
		{"equal strings", value.NewString("same"), value.NewString("same"), bytecode.OpEq, true},
		{"numeric versus string", value.NewNumeric(1), value.NewString("1"), bytecode.OpEq, false},
		{"boolean versus numeric", value.NewBoolean(true), value.NewNumeric(1), bytecode.OpEq, false},
		{"Boolean payload is compared", value.Value{Type: value.ValBoolean, Bool: true, Num: 0}, value.Value{Type: value.ValBoolean, Bool: false, Num: 0}, bytecode.OpEq, false},
		{"None equals None", value.NewNone(), value.NewNone(), bytecode.OpEq, true},
		{"different numerics not equal", value.NewNumeric(2), value.NewNumeric(3), bytecode.OpNeq, true},
		{"equal numerics not unequal", value.NewNumeric(2), value.NewNumeric(2), bytecode.OpNeq, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			chunk := bytecode.NewChunk()
			pushConst(t, chunk, test.a)
			pushConst(t, chunk, test.b)
			chunk.WriteOpcode(test.op)
			chunk.WriteOpcode(bytecode.OpHalt)

			machine, err := runChunk(t, chunk)
			if err != nil {
				t.Fatalf("VM execution error: %v", err)
			}
			if got := topValue(t, machine); got.Type != value.ValBoolean || got.Bool != test.want {
				t.Fatalf("comparison = %v, want Boolean %t", got, test.want)
			}
		})
	}
}

func structValue(fields map[string]value.Value) value.Value {
	return value.Value{Type: value.ValStruct, Obj: fields}
}

func TestStructBuildGetAndSet(t *testing.T) {
	t.Run("build clones and get reads field", func(t *testing.T) {
		chunk := bytecode.NewChunk()
		template := structValue(map[string]value.Value{"x": value.NewNumeric(1)})
		idx := addConst(t, chunk, template)
		pushIdx(chunk, idx)
		chunk.WriteOpcode(bytecode.OpBuildStruct)
		chunk.WriteByte(idx)
		propIdx := addConst(t, chunk, value.NewString("x"))
		chunk.WriteOpcode(bytecode.OpGetProperty)
		chunk.WriteByte(propIdx)
		chunk.WriteOpcode(bytecode.OpHalt)

		machine, err := runChunk(t, chunk)
		if err != nil {
			t.Fatalf("VM execution error: %v", err)
		}
		if got := topValue(t, machine); got.Num != 1 {
			t.Fatalf("built struct field = %v, want 1", got.Num)
		}
	})

	t.Run("set then get updates the instance", func(t *testing.T) {
		chunk := bytecode.NewChunk()
		template := structValue(map[string]value.Value{"x": value.NewNumeric(1)})
		idx := addConst(t, chunk, template)
		propIdx := addConst(t, chunk, value.NewString("x"))
		pushIdx(chunk, idx)
		pushNumber(t, chunk, 7)
		chunk.WriteOpcode(bytecode.OpSetProperty)
		chunk.WriteByte(propIdx)
		pushIdx(chunk, idx)
		chunk.WriteOpcode(bytecode.OpGetProperty)
		chunk.WriteByte(propIdx)
		chunk.WriteOpcode(bytecode.OpHalt)

		machine, err := runChunk(t, chunk)
		if err != nil {
			t.Fatalf("VM execution error: %v", err)
		}
		if got := topValue(t, machine); got.Num != 7 {
			t.Fatalf("updated struct field = %v, want 7", got.Num)
		}
	})

	t.Run("built struct does not alias its template", func(t *testing.T) {
		chunk := bytecode.NewChunk()
		template := structValue(map[string]value.Value{"x": value.NewNumeric(1)})
		idx := addConst(t, chunk, template)
		propIdx := addConst(t, chunk, value.NewString("x"))
		pushIdx(chunk, idx)
		chunk.WriteOpcode(bytecode.OpBuildStruct)
		chunk.WriteByte(idx)
		pushNumber(t, chunk, 9)
		chunk.WriteOpcode(bytecode.OpSetProperty)
		chunk.WriteByte(propIdx)
		chunk.WriteOpcode(bytecode.OpHalt)

		if _, err := runChunk(t, chunk); err != nil {
			t.Fatalf("VM execution error: %v", err)
		}
		if got := template.Obj.(map[string]value.Value)["x"]; got.Num != 1 {
			t.Fatalf("struct template was mutated: %v, want 1", got.Num)
		}
	})

	tests := []struct {
		name    string
		emit    func(t *testing.T, chunk *bytecode.Chunk)
		wantErr string
	}{
		{"missing property", func(t *testing.T, chunk *bytecode.Chunk) {
			idx := addConst(t, chunk, structValue(map[string]value.Value{"x": value.NewNumeric(1)}))
			propIdx := addConst(t, chunk, value.NewString("missing"))
			pushIdx(chunk, idx)
			chunk.WriteOpcode(bytecode.OpGetProperty)
			chunk.WriteByte(propIdx)
		}, "struct has no property 'missing'"},
		{"get property on non-struct", func(t *testing.T, chunk *bytecode.Chunk) {
			propIdx := addConst(t, chunk, value.NewString("x"))
			pushNumber(t, chunk, 1)
			chunk.WriteOpcode(bytecode.OpGetProperty)
			chunk.WriteByte(propIdx)
		}, "property access '.' unsupported"},
		{"set property on non-struct", func(t *testing.T, chunk *bytecode.Chunk) {
			propIdx := addConst(t, chunk, value.NewString("x"))
			pushNumber(t, chunk, 1)
			pushNumber(t, chunk, 2)
			chunk.WriteOpcode(bytecode.OpSetProperty)
			chunk.WriteByte(propIdx)
		}, "property assignment unsupported"},
		{"build non-struct constant", func(t *testing.T, chunk *bytecode.Chunk) {
			idx := addConst(t, chunk, value.NewNumeric(1))
			chunk.WriteOpcode(bytecode.OpBuildStruct)
			chunk.WriteByte(idx)
		}, "not a struct template"},
		{"build bad constant index", func(t *testing.T, chunk *bytecode.Chunk) {
			addConst(t, chunk, value.NewNumeric(1))
			chunk.WriteOpcode(bytecode.OpBuildStruct)
			chunk.WriteByte(5)
		}, "constant index 5 out of bounds"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			chunk := bytecode.NewChunk()
			test.emit(t, chunk)
			chunk.WriteOpcode(bytecode.OpHalt)
			_, err := runChunk(t, chunk)
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("error = %v, want it to contain %q", err, test.wantErr)
			}
		})
	}
}

func TestCallReturnAndClosureFrames(t *testing.T) {
	tests := []struct {
		name    string
		build   func(t *testing.T) *bytecode.Chunk
		want    float64
		wantErr string
	}{
		{
			name: "call function with arguments and return",
			build: func(t *testing.T) *bytecode.Chunk {
				chunk := bytecode.NewChunk()
				fnIdx := addFunctionConst(t, chunk, "add", 9, 2, 2)
				pushIdx(chunk, fnIdx)
				pushNumber(t, chunk, 3)
				pushNumber(t, chunk, 4)
				callOp(chunk, 2)
				chunk.WriteOpcode(bytecode.OpHalt)

				chunk.WriteOpcode(bytecode.OpLoadLocal)
				chunk.WriteByte(0)
				chunk.WriteOpcode(bytecode.OpLoadLocal)
				chunk.WriteByte(1)
				chunk.WriteOpcode(bytecode.OpAdd)
				chunk.WriteOpcode(bytecode.OpReturn)
				return chunk
			},
			want: 7,
		},
		{
			name: "closure captures a free variable",
			build: func(t *testing.T) *bytecode.Chunk {
				chunk := bytecode.NewChunk()
				fnIdx := addFunctionConst(t, chunk, "captured", 8, 0, 0)
				pushNumber(t, chunk, 10)
				chunk.WriteOpcode(bytecode.OpClosure)
				chunk.WriteByte(fnIdx)
				chunk.WriteByte(1)
				callOp(chunk, 0)
				chunk.WriteOpcode(bytecode.OpHalt)

				chunk.WriteOpcode(bytecode.OpLoadFree)
				chunk.WriteByte(0)
				chunk.WriteOpcode(bytecode.OpReturn)
				return chunk
			},
			want: 10,
		},
		{
			name: "wrong arity",
			build: func(t *testing.T) *bytecode.Chunk {
				chunk := bytecode.NewChunk()
				fnIdx := addFunctionConst(t, chunk, "twoArgs", 6, 2, 2)
				pushIdx(chunk, fnIdx)
				pushNumber(t, chunk, 1)
				callOp(chunk, 1)
				chunk.WriteOpcode(bytecode.OpHalt)
				return chunk
			},
			wantErr: "wrong number of arguments: want 2, got 1",
		},
		{
			name: "calling a non-function",
			build: func(t *testing.T) *bytecode.Chunk {
				chunk := bytecode.NewChunk()
				pushNumber(t, chunk, 1)
				callOp(chunk, 0)
				chunk.WriteOpcode(bytecode.OpHalt)
				return chunk
			},
			wantErr: "can only call functions or closures",
		},
		{
			name: "return outside a function",
			build: func(t *testing.T) *bytecode.Chunk {
				chunk := bytecode.NewChunk()
				pushNumber(t, chunk, 42)
				chunk.WriteOpcode(bytecode.OpReturn)
				chunk.WriteOpcode(bytecode.OpHalt)
				return chunk
			},
			wantErr: "Return statement outside of a function",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			machine, err := runChunk(t, test.build(t))
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("error = %v, want it to contain %q", err, test.wantErr)
				}
				if test.name == "return outside a function" {
					// The guard must run before popping or mutating state.
					if got := topValue(t, machine); got.Num != 42 {
						t.Fatalf("stack value after rejected Return = %v, want 42", got.Num)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("VM execution error: %v", err)
			}
			if got := topValue(t, machine); got.Num != test.want {
				t.Fatalf("call result = %v, want %v", got.Num, test.want)
			}
		})
	}
}

// buildRecursiveChunk emits a self-recursive function that stops after limit
// invocations. The function body starts at byte 5.
func buildRecursiveChunk(t *testing.T, limit float64) *bytecode.Chunk {
	t.Helper()
	chunk := bytecode.NewChunk()
	fnIdx := addFunctionConst(t, chunk, "recurse", 5, 0, 0)
	oneIdx := addConst(t, chunk, value.NewNumeric(1))
	limitIdx := addConst(t, chunk, value.NewNumeric(limit))
	zeroIdx := addConst(t, chunk, value.NewNumeric(0))

	pushIdx(chunk, fnIdx)
	callOp(chunk, 0)
	chunk.WriteOpcode(bytecode.OpHalt)
	if len(chunk.Code) != 5 {
		t.Fatalf("main code path is %d bytes, want 5", len(chunk.Code))
	}

	chunk.WriteOpcode(bytecode.OpLoadVar)
	chunk.WriteByte(testGlobalSlot)
	pushIdx(chunk, oneIdx)
	chunk.WriteOpcode(bytecode.OpAdd)
	chunk.WriteOpcode(bytecode.OpStoreVar)
	chunk.WriteByte(testGlobalSlot)

	chunk.WriteOpcode(bytecode.OpLoadVar)
	chunk.WriteByte(testGlobalSlot)
	pushIdx(chunk, limitIdx)
	chunk.WriteOpcode(bytecode.OpLt)
	writeJump(chunk, bytecode.OpJumpIfFalse, 25) // base case
	pushIdx(chunk, fnIdx)
	callOp(chunk, 0)
	chunk.WriteOpcode(bytecode.OpReturn)

	pushIdx(chunk, zeroIdx)
	chunk.WriteOpcode(bytecode.OpReturn)
	return chunk
}

func TestCallStackCapacityAndOverflow(t *testing.T) {
	tests := []struct {
		name    string
		limit   float64
		wantErr string
	}{
		{"1024 frames total is allowed", 1023, ""},
		{"one frame beyond capacity overflows", 1024, "call stack overflow"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			chunk := buildRecursiveChunk(t, test.limit)
			machine := vm.NewVM(chunk)
			machine.Globals()[testGlobalSlot] = value.NewNumeric(0)
			err := machine.Run()
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("error = %v, want it to contain %q", err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("VM execution error: %v", err)
			}
			if got := topValue(t, machine); got.Num != 0 {
				t.Fatalf("recursion result = %v, want 0", got.Num)
			}
		})
	}
}

func TestBuiltinCallArityAndErrors(t *testing.T) {
	countArgs := value.BuiltinFunction(func(args []value.Value) (value.Value, error) {
		if len(args) != 1 {
			return value.NewNone(), errors.New("builtin wants exactly 1 argument")
		}
		return value.NewNumeric(args[0].Num), nil
	})

	tests := []struct {
		name    string
		builtin value.Value
		args    []value.Value
		want    float64
		wantErr string
	}{
		{"correct arity", value.Value{Type: value.ValBuiltin, Obj: countArgs}, []value.Value{value.NewNumeric(5)}, 5, ""},
		{"too few arguments", value.Value{Type: value.ValBuiltin, Obj: countArgs}, nil, 0, "builtin wants exactly 1 argument"},
		{"too many arguments", value.Value{Type: value.ValBuiltin, Obj: countArgs}, []value.Value{value.NewNumeric(1), value.NewNumeric(2)}, 0, "builtin wants exactly 1 argument"},
		{"malformed builtin", value.Value{Type: value.ValBuiltin, Obj: "not a function"}, nil, 0, "malformed builtin function"},
		{
			name:    "module builtin enforces its own arity",
			builtin: modules.GetListModule().Obj.(map[string]value.Value)["Len"],
			args:    nil,
			wantErr: "List.Len() requires 1 List argument",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			chunk := bytecode.NewChunk()
			idx := addConst(t, chunk, test.builtin)
			pushIdx(chunk, idx)
			for _, arg := range test.args {
				pushConst(t, chunk, arg)
			}
			callOp(chunk, len(test.args))
			chunk.WriteOpcode(bytecode.OpHalt)

			machine, err := runChunk(t, chunk)
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("error = %v, want it to contain %q", err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("VM execution error: %v", err)
			}
			if got := topValue(t, machine); got.Num != test.want {
				t.Fatalf("builtin result = %v, want %v", got.Num, test.want)
			}
		})
	}
}

func TestErrorHandlerResumesAtSavedIP(t *testing.T) {
	t.Run("builtin handler handles error without resuming", func(t *testing.T) {
		calls := 0
		boom := value.BuiltinFunction(func([]value.Value) (value.Value, error) {
			return value.NewNone(), errors.New("original fault")
		})
		handler := value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(func([]value.Value) (value.Value, error) {
			calls++
			return value.NewNone(), nil
		})}

		chunk := bytecode.NewChunk()
		boomIdx := addBuiltinConst(t, chunk, boom)
		pushIdx(chunk, boomIdx)
		callOp(chunk, 0)
		pushNumber(t, chunk, 1)
		chunk.WriteOpcode(bytecode.OpHalt)

		machine := vm.NewVM(chunk)
		defer setHandler(machine, handler)()
		if err := machine.Run(); err != nil {
			t.Fatalf("VM execution error: %v", err)
		}
		if calls != 1 {
			t.Fatalf("handler called %d times, want 1", calls)
		}
		// Builtin handlers keep their existing behavior: the fault is
		// swallowed and execution ends rather than resuming at the fault IP.
		if _, err := machine.Pop(); err == nil {
			t.Fatal("builtin handler unexpectedly resumed the faulting program")
		}
	})

	t.Run("closure handler", func(t *testing.T) {
		boom := value.BuiltinFunction(func([]value.Value) (value.Value, error) {
			return value.NewNone(), errors.New("original fault")
		})

		chunk := bytecode.NewChunk()
		boomIdx := addBuiltinConst(t, chunk, boom)
		pushIdx(chunk, boomIdx)
		callOp(chunk, 0)
		pushNumber(t, chunk, 1)
		pushNumber(t, chunk, 2)
		chunk.WriteOpcode(bytecode.OpAdd)
		chunk.WriteOpcode(bytecode.OpHalt)

		handlerStart := len(chunk.Code)
		pushNumber(t, chunk, 99)
		chunk.WriteOpcode(bytecode.OpReturn)
		fn := &value.FunctionObject{Name: "handler", InstructionStartIndex: handlerStart, ParamCount: 1, LocalVarCount: 1}

		machine := vm.NewVM(chunk)
		defer setHandler(machine, value.NewClosure(fn, nil))()
		if err := machine.Run(); err != nil {
			t.Fatalf("VM execution error: %v", err)
		}
		if got := topValue(t, machine); got.Num != 3 {
			t.Fatalf("resumed program result = %v, want 3", got.Num)
		}
	})
}

func TestFaultInsideHandlerDoesNotRecurse(t *testing.T) {
	handlerFaults := 0
	boom := value.BuiltinFunction(func([]value.Value) (value.Value, error) {
		return value.NewNone(), errors.New("original fault")
	})
	boomAgain := value.BuiltinFunction(func([]value.Value) (value.Value, error) {
		handlerFaults++
		return value.NewNone(), errors.New("handler fault")
	})

	chunk := bytecode.NewChunk()
	boomIdx := addBuiltinConst(t, chunk, boom)
	pushIdx(chunk, boomIdx)
	callOp(chunk, 0)
	chunk.WriteOpcode(bytecode.OpHalt)

	handlerStart := len(chunk.Code)
	boomAgainIdx := addBuiltinConst(t, chunk, boomAgain)
	pushIdx(chunk, boomAgainIdx)
	callOp(chunk, 0)
	chunk.WriteOpcode(bytecode.OpReturn)
	fn := &value.FunctionObject{Name: "faultingHandler", InstructionStartIndex: handlerStart, ParamCount: 1, LocalVarCount: 1}

	machine := vm.NewVM(chunk)
	defer setHandler(machine, value.NewClosure(fn, nil))()
	err := machine.Run()
	if err == nil {
		t.Fatal("expected the handler fault to be reported")
	}
	for _, want := range []string{"error in error handler", "handler fault", "original error: original fault"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not contain %q", err, want)
		}
	}
	if handlerFaults != 1 {
		t.Fatalf("handler re-entered %d times, want 1", handlerFaults)
	}
}

func TestLaterErrorsCanUseHandlerAgain(t *testing.T) {
	calls := 0
	counter := value.BuiltinFunction(func([]value.Value) (value.Value, error) {
		calls++
		return value.NewNone(), nil
	})
	boom := func(msg string) value.BuiltinFunction {
		return func([]value.Value) (value.Value, error) {
			return value.NewNone(), errors.New(msg)
		}
	}

	chunk := bytecode.NewChunk()
	firstIdx := addBuiltinConst(t, chunk, boom("first fault"))
	secondIdx := addBuiltinConst(t, chunk, boom("second fault"))
	counterIdx := addBuiltinConst(t, chunk, counter)
	pushIdx(chunk, firstIdx)
	callOp(chunk, 0)
	pushIdx(chunk, secondIdx)
	callOp(chunk, 0)
	chunk.WriteOpcode(bytecode.OpHalt)

	handlerStart := len(chunk.Code)
	pushIdx(chunk, counterIdx)
	callOp(chunk, 0)
	chunk.WriteOpcode(bytecode.OpReturn)
	fn := &value.FunctionObject{Name: "handler", InstructionStartIndex: handlerStart, ParamCount: 1, LocalVarCount: 1}

	machine := vm.NewVM(chunk)
	defer setHandler(machine, value.NewClosure(fn, nil))()
	if err := machine.Run(); err != nil {
		t.Fatalf("VM execution error: %v", err)
	}
	if calls != 2 {
		t.Fatalf("handler called %d times, want 2 (one per fault)", calls)
	}
}

func TestHandlerReceivesSourceAwareErrorMessage(t *testing.T) {
	var got string
	handler := value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(func(args []value.Value) (value.Value, error) {
		if len(args) == 1 && args[0].Type == value.ValString {
			got = args[0].Str
		}
		return value.NewNone(), nil
	})}
	boom := value.BuiltinFunction(func([]value.Value) (value.Value, error) {
		return value.NewNone(), errors.New("boom")
	})

	chunk := bytecode.NewChunk()
	chunk.Source = "first line\nsecond line\n"
	chunk.SetLine(2)
	pushIdx(chunk, addBuiltinConst(t, chunk, boom))
	callOp(chunk, 0)
	chunk.WriteOpcode(bytecode.OpHalt)

	machine := vm.NewVM(chunk)
	defer setHandler(machine, handler)()
	if err := machine.Run(); err != nil {
		t.Fatalf("VM execution error: %v", err)
	}

	want := "line 2: boom\n    second line\n"
	if got != want {
		t.Fatalf("handler message = %q, want %q", got, want)
	}
}

func TestExitBypassesErrorHandlers(t *testing.T) {
	t.Run("exit in main script", func(t *testing.T) {
		calls := 0
		handler := value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(func([]value.Value) (value.Value, error) {
			calls++
			return value.NewNone(), nil
		})}
		exit := moduleBuiltin(t, modules.GetSystemModule(), "Exit")

		chunk := bytecode.NewChunk()
		exitIdx := addBuiltinConst(t, chunk, exit)
		pushIdx(chunk, exitIdx)
		pushNumber(t, chunk, 7)
		callOp(chunk, 1)
		chunk.WriteOpcode(bytecode.OpHalt)

		machine := vm.NewVM(chunk)
		defer setHandler(machine, handler)()
		if err := machine.Run(); err != nil {
			t.Fatalf("VM execution error: %v", err)
		}
		if calls != 0 {
			t.Fatalf("handler called %d times for Exit, want 0", calls)
		}
		if code, exited := machine.ExitCode(); !exited || code != 7 {
			t.Fatalf("ExitCode() = (%d, %t), want (7, true)", code, exited)
		}
	})

	t.Run("exit inside handler", func(t *testing.T) {
		boom := value.BuiltinFunction(func([]value.Value) (value.Value, error) {
			return value.NewNone(), errors.New("original fault")
		})
		exit := moduleBuiltin(t, modules.GetSystemModule(), "Exit")

		chunk := bytecode.NewChunk()
		boomIdx := addBuiltinConst(t, chunk, boom)
		pushIdx(chunk, boomIdx)
		callOp(chunk, 0)
		chunk.WriteOpcode(bytecode.OpHalt)

		handlerStart := len(chunk.Code)
		exitIdx := addBuiltinConst(t, chunk, exit)
		pushIdx(chunk, exitIdx)
		pushNumber(t, chunk, 9)
		callOp(chunk, 1)
		chunk.WriteOpcode(bytecode.OpReturn)
		fn := &value.FunctionObject{Name: "exitingHandler", InstructionStartIndex: handlerStart, ParamCount: 1, LocalVarCount: 1}

		machine := vm.NewVM(chunk)
		defer setHandler(machine, value.NewClosure(fn, nil))()
		if err := machine.Run(); err != nil {
			t.Fatalf("VM execution error: %v", err)
		}
		if code, exited := machine.ExitCode(); !exited || code != 9 {
			t.Fatalf("ExitCode() = (%d, %t), want (9, true)", code, exited)
		}
	})
}

func TestMalformedAndTruncatedChunks(t *testing.T) {
	tests := []struct {
		name      string
		code      []byte
		constants []value.Value
		wantErr   string
	}{
		{"truncated push const", []byte{byte(bytecode.OpPushConst)}, nil, "truncated OP_PUSH_CONST operand"},
		{"push const bad index", []byte{byte(bytecode.OpPushConst), 5}, []value.Value{value.NewNumeric(1)}, "constant index 5 out of bounds"},
		{"truncated build list", []byte{byte(bytecode.OpBuildList)}, nil, "truncated OP_BUILD_LIST operand"},
		{"build list underflow", []byte{byte(bytecode.OpBuildList), 2}, nil, "stack underflow"},
		{"truncated build struct", []byte{byte(bytecode.OpBuildStruct)}, nil, "truncated OP_BUILD_STRUCT operand"},
		{"build struct bad index", []byte{byte(bytecode.OpBuildStruct), 3}, []value.Value{value.NewNumeric(1)}, "constant index 3 out of bounds"},
		{"truncated call", []byte{byte(bytecode.OpCall)}, nil, "truncated OP_CALL operand"},
		{"call underflow", []byte{byte(bytecode.OpCall), 3}, nil, "call stack underflow"},
		{"truncated closure", []byte{byte(bytecode.OpClosure), 0}, nil, "truncated OP_CLOSURE operand"},
		{"closure bad function constant", []byte{byte(bytecode.OpClosure), 0, 0}, []value.Value{value.NewNumeric(1)}, "not a function object"},
		{"truncated jump", []byte{byte(bytecode.OpJump), 0}, nil, "truncated OP_JUMP operand"},
		{"jump target out of bounds", []byte{byte(bytecode.OpJump), 0xFF, 0xFF}, nil, "OP_JUMP target 65535 out of bounds"},
		{"truncated jump if false", []byte{byte(bytecode.OpJumpIfFalse), 0}, nil, "truncated OP_JUMP_IF_FALSE operand"},
		{"truncated get property", []byte{byte(bytecode.OpGetProperty)}, nil, "truncated OP_GET_PROPERTY operand"},
		{"get property bad constant type", []byte{byte(bytecode.OpGetProperty), 0}, []value.Value{value.NewNumeric(1)}, "constant 0 is not a property name"},
		{"truncated set property", []byte{byte(bytecode.OpSetProperty)}, nil, "truncated OP_SET_PROPERTY operand"},
		{"truncated load local", []byte{byte(bytecode.OpLoadLocal)}, nil, "truncated OP_LOAD_LOCAL operand"},
		{"truncated store var", []byte{byte(bytecode.OpStoreVar)}, nil, "truncated OP_STORE_VAR operand"},
		{"return outside function", []byte{byte(bytecode.OpReturn)}, nil, "Return statement outside of a function"},
		{"unknown opcode", []byte{200}, nil, "unknown opcode 200"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			chunk := &bytecode.Chunk{
				Code:      append([]byte(nil), test.code...),
				Constants: test.constants,
			}
			_, err := runChunk(t, chunk)
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("error = %v, want it to contain %q", err, test.wantErr)
			}
		})
	}
}

func TestStoreVarRejectsReservedGlobalSlots(t *testing.T) {
	chunk := bytecode.NewChunk()
	pushNumber(t, chunk, 7)
	chunk.WriteOpcode(bytecode.OpStoreVar)
	chunk.WriteByte(1) // Console module slot
	chunk.WriteOpcode(bytecode.OpHalt)

	machine, err := runChunk(t, chunk)
	if err == nil || !strings.Contains(err.Error(), "reserved global slot 1") {
		t.Fatalf("error = %v, want it to mention reserved global slot 1", err)
	}

	console, exists := machine.Globals()[1]
	if !exists || console.Type != value.ValStruct {
		t.Fatalf("Console module slot = %v, want the original module struct", console)
	}
}

func TestRuntimeErrorCarriesSourceLine(t *testing.T) {
	source := "Var x As Numeric = 10\nVar y As Numeric = 0\nVar z As Numeric = x / y\n"
	p := parser.NewParser(parser.NewLexer(source))
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}

	comp := compiler.New()
	if err := comp.Compile(program); err != nil {
		t.Fatalf("compiler error: %v", err)
	}

	err := vm.NewVM(comp.Bytecode()).Run()
	if err == nil {
		t.Fatal("expected a division-by-zero error")
	}
	if got := diagnostics.Line(err); got != 3 {
		t.Fatalf("diagnostics.Line(err) = %d, want 3", got)
	}
	if got := err.Error(); got != "division by zero" {
		t.Fatalf("err.Error() = %q, want the original message", got)
	}
	formatted := diagnostics.Format(err, source)
	if !strings.Contains(formatted, "line 3: division by zero") ||
		!strings.Contains(formatted, "Var z As Numeric = x / y") {
		t.Fatalf("formatted error = %q, want line 3 and the failing source", formatted)
	}
}
