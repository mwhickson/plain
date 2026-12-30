package vm

import (
	"errors"
	"fmt"
	"math"
	"plain/pkg/bytecode"
	"plain/pkg/diagnostics"
	"plain/pkg/modules"
	"plain/pkg/value"
)

type VM struct {
	chunk             *bytecode.Chunk
	ip                int
	line              int
	stack             []value.Value
	globals           map[byte]value.Value // Variable storage slot
	frames            []Frame
	frameIndex        int
	handlerFrameIndex int // 0-based frame slot of an active error handler, 0 if none
	stopRunLoop       bool
	stopFrameIndex    int
	exitCode          int
	exited            bool
}

func NewVM(chunk *bytecode.Chunk) *VM {
	vm := &VM{
		chunk:      chunk,
		ip:         0,
		stack:      make([]value.Value, 0, 256),
		globals:    make(map[byte]value.Value),
		frames:     make([]Frame, 1024),
		frameIndex: 1,
	}

	for slot, module := range modules.StandardModules() {
		vm.globals[byte(slot)] = module.Value
	}
	modules.GlobalErrorHandler = value.NewNone()
	modules.SetTestingActionExecutor(vm.executeTestingAction)
	modules.BeginFormsSession(vm.executeFormsCallback)

	// Setup root frame for main script
	vm.frames[0] = Frame{
		closure:     nil,
		ip:          0,
		basePointer: 0,
	}
	return vm
}

// executeTestingAction runs a zero-argument PLAIN function and reports its raw
// runtime error to Testing.Throws without invoking the global error handler.
func (vm *VM) executeTestingAction(action value.Value) (value.Value, error) {
	var closure *value.ClosureObject
	switch action.Type {
	case value.ValClosure:
		cl, ok := action.Obj.(*value.ClosureObject)
		if !ok || cl == nil {
			return value.NewNone(), fmt.Errorf("Testing.Throws() action is malformed")
		}
		closure = cl
	case value.ValFunction:
		fn, ok := action.Obj.(*value.FunctionObject)
		if !ok || fn == nil {
			return value.NewNone(), fmt.Errorf("Testing.Throws() action is malformed")
		}
		closure = &value.ClosureObject{Fn: fn, Free: nil}
	default:
		return value.NewNone(), fmt.Errorf("Testing.Throws() action must be a Function")
	}
	if closure.Fn == nil {
		return value.NewNone(), fmt.Errorf("Testing.Throws() action has no body")
	}
	if closure.Fn.ParamCount != 0 {
		return value.NewNone(), fmt.Errorf("Testing.Throws() action must accept no arguments")
	}
	if vm.frameIndex >= len(vm.frames) {
		return value.NewNone(), fmt.Errorf("Testing.Throws() call stack overflow")
	}

	savedIP := vm.ip
	savedFrameIndex := vm.frameIndex
	savedStopRunLoop := vm.stopRunLoop
	savedStopFrameIndex := vm.stopFrameIndex
	basePtr := len(vm.stack)
	for i := 0; i < closure.Fn.LocalVarCount; i++ {
		vm.Push(value.NewNone())
	}

	vm.stopRunLoop = false
	vm.stopFrameIndex = savedFrameIndex
	vm.frames[vm.frameIndex] = Frame{
		closure:     closure,
		ip:          closure.Fn.InstructionStartIndex,
		basePointer: basePtr,
	}
	vm.frameIndex++
	vm.ip = closure.Fn.InstructionStartIndex

	err := vm.runLoop()
	vm.stopRunLoop = savedStopRunLoop
	vm.stopFrameIndex = savedStopFrameIndex
	if err != nil {
		vm.frameIndex = savedFrameIndex
		vm.ip = savedIP
		if len(vm.stack) >= basePtr {
			vm.stack = vm.stack[:basePtr]
		}
		return value.NewNone(), err
	}

	if len(vm.stack) > basePtr {
		result := vm.stack[len(vm.stack)-1]
		vm.stack = vm.stack[:basePtr]
		vm.ip = savedIP
		vm.frameIndex = savedFrameIndex
		return cloneValue(result), nil
	}
	vm.ip = savedIP
	vm.frameIndex = savedFrameIndex
	return value.NewNone(), nil
}

// executeFormsCallback runs a PLAIN function/closure from a native GUI event on
// the UI thread. Like executeTestingAction, it temporarily pushes a VM frame and
// runs the nested loop, saving and restoring the interrupted VM state. Errors
// are returned to the caller (Forms.Show) so they surface through normal VM
// error handling rather than recursively invoking the global error handler.
func (vm *VM) executeFormsCallback(fn value.Value, args ...value.Value) (value.Value, error) {
	if fn.Type == value.ValBuiltin {
		builtin, ok := fn.Obj.(value.BuiltinFunction)
		if !ok || builtin == nil {
			return value.NewNone(), fmt.Errorf("Forms callback is malformed")
		}
		return builtin(args)
	}

	var closure *value.ClosureObject
	switch fn.Type {
	case value.ValClosure:
		cl, ok := fn.Obj.(*value.ClosureObject)
		if !ok || cl == nil {
			return value.NewNone(), fmt.Errorf("Forms callback is malformed")
		}
		closure = cl
	case value.ValFunction:
		fobj, ok := fn.Obj.(*value.FunctionObject)
		if !ok || fobj == nil {
			return value.NewNone(), fmt.Errorf("Forms callback is malformed")
		}
		closure = &value.ClosureObject{Fn: fobj, Free: nil}
	default:
		return value.NewNone(), fmt.Errorf("Forms callback must be a Function or Closure, got %s", fn.Type)
	}
	if closure.Fn == nil {
		return value.NewNone(), fmt.Errorf("Forms callback has no body")
	}
	// Allow both zero-argument handlers and handlers that accept the event arg.
	if len(args) > closure.Fn.ParamCount {
		args = args[:closure.Fn.ParamCount]
	}
	if vm.frameIndex >= len(vm.frames) {
		return value.NewNone(), fmt.Errorf("Forms callback call stack overflow")
	}

	savedIP := vm.ip
	savedLine := vm.line
	savedFrameIndex := vm.frameIndex
	savedStopRunLoop := vm.stopRunLoop
	savedStopFrameIndex := vm.stopFrameIndex
	vm.frames[savedFrameIndex-1].ip = savedIP

	basePtr := len(vm.stack)
	for _, arg := range args {
		vm.Push(cloneValue(arg))
	}
	for i := len(args); i < closure.Fn.LocalVarCount; i++ {
		vm.Push(value.NewNone())
	}

	vm.stopRunLoop = false
	vm.stopFrameIndex = savedFrameIndex
	vm.frames[vm.frameIndex] = Frame{
		closure:     closure,
		ip:          closure.Fn.InstructionStartIndex,
		basePointer: basePtr,
	}
	vm.frameIndex++
	vm.ip = closure.Fn.InstructionStartIndex

	err := vm.runLoop()

	vm.stopRunLoop = savedStopRunLoop
	vm.stopFrameIndex = savedStopFrameIndex
	vm.frameIndex = savedFrameIndex
	vm.ip = savedIP
	vm.line = savedLine
	var result value.Value = value.NewNone()
	if len(vm.stack) > basePtr {
		result = cloneValue(vm.stack[len(vm.stack)-1])
	}
	vm.stack = vm.stack[:basePtr]
	return result, err
}

// Helper to execute a user-defined function/closure error handler
func (vm *VM) executeHandlerClosure(closure *value.ClosureObject, arg value.Value, originalErr error) error {
	if closure == nil || closure.Fn == nil {
		return fmt.Errorf("type error: error handler has no function body")
	}
	if closure.Fn.ParamCount < 1 {
		return fmt.Errorf("error handler function must accept at least 1 parameter (error message)")
	}
	if vm.frameIndex >= len(vm.frames) {
		return fmt.Errorf("call stack overflow in error handler: maximum %d frames", len(vm.frames))
	}

	// Save current instruction pointer to the active frame before switching
	vm.frames[vm.frameIndex-1].ip = vm.ip

	// Set up call frame for the error handler
	basePtr := len(vm.stack)
	vm.Push(arg) // Push error message argument
	for i := 1; i < closure.Fn.LocalVarCount; i++ {
		vm.Push(value.NewNone())
	}

	handlerFrame := vm.frameIndex
	newFrame := Frame{
		closure:     closure,
		ip:          closure.Fn.InstructionStartIndex,
		basePointer: basePtr,
	}

	vm.frames[handlerFrame] = newFrame
	vm.frameIndex++
	vm.ip = closure.Fn.InstructionStartIndex
	vm.handlerFrameIndex = handlerFrame

	// Continue VM execution loop for the handler. Run() handles ExitRequest
	// specially, so an exit from inside the handler still bypasses handlers.
	if handlerErr := vm.Run(); handlerErr != nil {
		return fmt.Errorf("error in error handler: %w (original error: %v)", handlerErr, originalErr)
	}
	return nil
}

func (vm *VM) handleError(err error) error {
	// A fault raised while an error handler frame is still running must be
	// reported instead of recursively invoking the handler again. OpReturn
	// clears this marker once the handler frame has finished.
	if vm.handlerFrameIndex != 0 {
		return err
	}

	if modules.GlobalErrorHandler.Type == value.ValNone || modules.GlobalErrorHandler.Obj == nil {
		return err // No handler registered, return original error
	}

	// Error handlers receive the same source-aware text the CLI would print.
	// The error itself keeps its original Error() string for callers that only
	// care about the message.
	errMsg := value.NewString(diagnostics.FormatForHandler(err, vm.chunk.Source))

	// Handle invoking the error handler based on its underlying value type
	switch handler := modules.GlobalErrorHandler.Obj.(type) {
	case value.BuiltinFunction:
		_, handlerErr := handler([]value.Value{errMsg})
		if handlerErr != nil {
			return fmt.Errorf("error in error handler: %v (original error: %v)", handlerErr, err)
		}
		return nil // Error successfully handled by native builtin hook

	case *value.FunctionObject:
		// Convert standard function object to a closure with no free vars and execute it
		closure := &value.ClosureObject{Fn: handler, Free: nil}
		return vm.executeHandlerClosure(closure, errMsg, err)

	case *value.ClosureObject:
		return vm.executeHandlerClosure(handler, errMsg, err)

	default:
		return err
	}
}

func (vm *VM) Globals() map[byte]value.Value {
	return vm.globals
}

func (vm *VM) ExitCode() (int, bool) {
	return vm.exitCode, vm.exited
}

func (vm *VM) Pop() (value.Value, error) {
	length := len(vm.stack)
	if length == 0 {
		return value.Value{}, fmt.Errorf("stack underflow")
	}
	val := vm.stack[length-1]
	vm.stack = vm.stack[:length-1]
	return val, nil
}

func (vm *VM) Push(val value.Value) {
	vm.stack = append(vm.stack, val)
}

// readOperand reads the byte after the current opcode, reporting truncated
// chunks instead of indexing past the end of the code slice.
func (vm *VM) readOperand(op bytecode.Opcode) (byte, error) {
	if vm.ip >= len(vm.chunk.Code) {
		return 0, fmt.Errorf("truncated %s operand at instruction pointer %d", op, vm.ip-1)
	}
	operand := vm.chunk.Code[vm.ip]
	vm.ip++
	return operand, nil
}

// readJumpTarget reads a little-endian 16-bit jump target and validates it.
func (vm *VM) readJumpTarget(op bytecode.Opcode) (int, error) {
	low, err := vm.readOperand(op)
	if err != nil {
		return 0, err
	}
	high, err := vm.readOperand(op)
	if err != nil {
		return 0, err
	}
	target := int(low) | int(high)<<8
	if target > len(vm.chunk.Code) {
		return 0, fmt.Errorf("%s target %d out of bounds (code size %d)", op, target, len(vm.chunk.Code))
	}
	return target, nil
}

func (vm *VM) Run() error {
	if vm.exited {
		return nil
	}

	err := vm.runLoop()
	if err != nil {
		var exitRequest *modules.ExitRequest
		if errors.As(err, &exitRequest) {
			vm.exitCode = exitRequest.Code
			vm.exited = true
			return nil
		}
		return vm.handleError(diagnostics.New(vm.line, err))
	}
	return nil
}

func (vm *VM) runLoop() error {
	for vm.ip < len(vm.chunk.Code) {
		if vm.stopRunLoop {
			vm.stopRunLoop = false
			return nil
		}
		vm.line = vm.chunk.LineAt(vm.ip)
		op := bytecode.Opcode(vm.chunk.Code[vm.ip])
		vm.ip++

		// fmt.Printf("IP: %d | Opcode: %d (%s)\n", vm.ip-1, vm.chunk.Code[vm.ip-1], op) // DEBUG:

		switch op {
		case bytecode.OpAdd:
			b, err := vm.Pop()
			if err != nil {
				return err
			}
			a, err := vm.Pop()
			if err != nil {
				return err
			}

			if a.Type == value.ValNumeric && b.Type == value.ValNumeric {
				vm.Push(value.NewNumeric(a.Num + b.Num))
			} else if a.Type == value.ValString && b.Type == value.ValString {
				vm.Push(value.NewString(a.Str + b.Str))
			} else if a.Type == value.ValString || b.Type == value.ValString {
				// Coerce mixed string/numeric/other operands into string concatenation
				vm.Push(value.NewString(a.String() + b.String()))
			} else {
				return fmt.Errorf("type error: '+' expects numeric or string operands, got %s and %s", a.Type, b.Type)
			}

		case bytecode.OpAnd, bytecode.OpOr:
			b, err := vm.Pop()
			if err != nil {
				return err
			}
			a, err := vm.Pop()
			if err != nil {
				return err
			}
			if a.Type != value.ValBoolean || b.Type != value.ValBoolean {
				return fmt.Errorf("type error: logical operators expect Boolean operands, got %s and %s", a.Type, b.Type)
			}
			if op == bytecode.OpAnd {
				vm.Push(value.NewBoolean(a.Bool && b.Bool))
			} else {
				vm.Push(value.NewBoolean(a.Bool || b.Bool))
			}

		case bytecode.OpBuildList:
			count, err := vm.readOperand(bytecode.OpBuildList)
			if err != nil {
				return err
			}
			numElements := int(count)

			elements := make([]value.Value, numElements)
			// Pop elements in reverse order since they were pushed sequentially
			for i := numElements - 1; i >= 0; i-- {
				val, err := vm.Pop()
				if err != nil {
					return err
				}
				elements[i] = val
			}

			listVal := value.Value{
				Type: value.ValList,
				Obj:  elements,
			}
			vm.Push(listVal)

		case bytecode.OpBuildStruct:
			constIdx, err := vm.readOperand(bytecode.OpBuildStruct)
			if err != nil {
				return err
			}
			if int(constIdx) >= len(vm.chunk.Constants) {
				return fmt.Errorf("constant index %d out of bounds", constIdx)
			}
			template := vm.chunk.Constants[constIdx]
			if template.Type != value.ValStruct {
				return fmt.Errorf("constant %d is not a struct template", constIdx)
			}
			if _, ok := template.Obj.(map[string]value.Value); !ok {
				return fmt.Errorf("constant %d is not a well-formed struct template", constIdx)
			}
			vm.Push(cloneValue(template))

		case bytecode.OpCall:
			argCountByte, err := vm.readOperand(bytecode.OpCall)
			if err != nil {
				return err
			}
			argCount := int(argCountByte)

			// The function object is located on the stack just below the arguments
			calleeIdx := len(vm.stack) - argCount - 1
			if calleeIdx < 0 {
				return fmt.Errorf("call stack underflow: call needs a callee and %d arguments, stack size %d", argCount, len(vm.stack))
			}
			callee := vm.stack[calleeIdx]

			if callee.Type == value.ValBuiltin {
				fn, ok := callee.Obj.(value.BuiltinFunction)
				if !ok || fn == nil {
					return fmt.Errorf("type error: malformed builtin function")
				}
				args := make([]value.Value, argCount)
				copy(args, vm.stack[calleeIdx+1:])

				// Pop callee and arguments off the stack
				vm.stack = vm.stack[:calleeIdx]

				result, err := fn(args)
				if err != nil {
					return err
				}
				// Push result onto the stack
				vm.stack = append(vm.stack, cloneValue(result))
			} else {
				numArgs := argCount

				// Pop arguments in reverse order
				args := make([]value.Value, numArgs)
				for i := numArgs - 1; i >= 0; i-- {
					arg, err := vm.Pop()
					if err != nil {
						return err
					}
					args[i] = cloneValue(arg)
				}

				// Now pop the callee itself
				callee, err := vm.Pop()
				if err != nil {
					return err
				}

				var closure *value.ClosureObject
				switch callee.Type {
				case value.ValClosure:
					cl, ok := callee.Obj.(*value.ClosureObject)
					if !ok || cl == nil {
						return fmt.Errorf("type error: malformed closure")
					}
					closure = cl
				case value.ValFunction:
					fnObj, ok := callee.Obj.(*value.FunctionObject)
					if !ok || fnObj == nil {
						return fmt.Errorf("type error: malformed function")
					}
					closure = &value.ClosureObject{Fn: fnObj, Free: nil}
				default:
					return fmt.Errorf("type error: can only call functions or closures, got %s", callee.Type)
				}
				if closure.Fn == nil {
					return fmt.Errorf("type error: function has no body")
				}

				if numArgs != closure.Fn.ParamCount {
					return fmt.Errorf("wrong number of arguments: want %d, got %d", closure.Fn.ParamCount, numArgs)
				}

				// Check capacity before mutating the caller frame or the stack.
				if vm.frameIndex >= len(vm.frames) {
					return fmt.Errorf("call stack overflow: maximum %d frames", len(vm.frames))
				}

				// Save current frame's IP before switching
				vm.frames[vm.frameIndex-1].ip = vm.ip

				// Set base pointer for the new frame where arguments will reside on the stack
				basePtr := len(vm.stack)
				for _, arg := range args {
					vm.Push(arg)
				}
				// Ensure stack has space allocated for all local variables (temps / local functions)
				for i := len(args); i < closure.Fn.LocalVarCount; i++ {
					vm.Push(value.NewNone())
				}

				// Push new call frame
				newFrame := Frame{
					closure:     closure,
					ip:          closure.Fn.InstructionStartIndex,
					basePointer: basePtr,
				}
				vm.frames[vm.frameIndex] = newFrame
				vm.frameIndex++

				// Jump VM instruction pointer to function start
				vm.ip = closure.Fn.InstructionStartIndex
			}

		case bytecode.OpClosure:
			constIdx, err := vm.readOperand(bytecode.OpClosure)
			if err != nil {
				return err
			}
			numFree, err := vm.readOperand(bytecode.OpClosure)
			if err != nil {
				return err
			}

			if int(constIdx) >= len(vm.chunk.Constants) {
				return fmt.Errorf("constant index %d out of bounds", constIdx)
			}

			fnVal := vm.chunk.Constants[constIdx]
			if fnVal.Type != value.ValFunction {
				return fmt.Errorf("constant %d is not a function object", constIdx)
			}
			fnObj, ok := fnVal.Obj.(*value.FunctionObject)
			if !ok || fnObj == nil {
				return fmt.Errorf("constant %d is not a well-formed function object", constIdx)
			}

			freeValues := make([]value.Value, numFree)
			for i := int(numFree) - 1; i >= 0; i-- {
				val, err := vm.Pop()
				if err != nil {
					return err
				}
				freeValues[i] = val
			}

			closure := value.NewClosure(fnObj, freeValues)
			vm.Push(closure)

		case bytecode.OpDiv:
			b, err := vm.Pop()
			if err != nil {
				return err
			}
			a, err := vm.Pop()
			if err != nil {
				return err
			}
			if a.Type == value.ValNumeric && b.Type == value.ValNumeric {
				if b.Num == 0 {
					return fmt.Errorf("division by zero")
				}
				vm.Push(value.NewNumeric(a.Num / b.Num))
			} else {
				return fmt.Errorf("type error: '/' expects numeric operands")
			}

		case bytecode.OpEq:
			b, err := vm.Pop()
			if err != nil {
				return err
			}
			a, err := vm.Pop()
			if err != nil {
				return err
			}
			vm.Push(value.NewBoolean(value.EqualValues(a, b)))

		case bytecode.OpGetProperty:
			constIdx, err := vm.readOperand(bytecode.OpGetProperty)
			if err != nil {
				return err
			}
			if int(constIdx) >= len(vm.chunk.Constants) {
				return fmt.Errorf("constant index %d out of bounds", constIdx)
			}

			propNameVal := vm.chunk.Constants[constIdx]
			if propNameVal.Type != value.ValString {
				return fmt.Errorf("constant %d is not a property name", constIdx)
			}
			propName := propNameVal.Str

			targetVal, err := vm.Pop()
			if err != nil {
				return err
			}

			if targetVal.Type == value.ValStruct {
				m, ok := targetVal.Obj.(map[string]value.Value)
				if !ok {
					return fmt.Errorf("type error: malformed struct value")
				}
				val, exists := m[propName]
				if !exists {
					return fmt.Errorf("struct has no property '%s'", propName)
				}
				vm.Push(val)
			} else {
				return fmt.Errorf("type error: property access '.' unsupported for type %s", targetVal.Type)
			}

		case bytecode.OpGt:
			b, err := vm.Pop()
			if err != nil {
				return err
			}
			a, err := vm.Pop()
			if err != nil {
				return err
			}
			gt := (a.Type == value.ValNumeric && b.Type == value.ValNumeric && a.Num > b.Num)
			vm.Push(value.NewBoolean(gt))

		case bytecode.OpGte:
			b, err := vm.Pop()
			if err != nil {
				return err
			}
			a, err := vm.Pop()
			if err != nil {
				return err
			}
			gte := (a.Type == value.ValNumeric && b.Type == value.ValNumeric && a.Num >= b.Num)
			vm.Push(value.NewBoolean(gte))

		case bytecode.OpHalt:
			return nil

		case bytecode.OpIndex:
			indexVal, err := vm.Pop()
			if err != nil {
				return err
			}
			leftVal, err := vm.Pop()
			if err != nil {
				return err
			}

			if leftVal.Type == value.ValList {
				if indexVal.Type != value.ValNumeric {
					return fmt.Errorf("type error: list index must be numeric, got %s", indexVal.Type)
				}
				if math.IsNaN(indexVal.Num) || math.IsInf(indexVal.Num, 0) || math.Trunc(indexVal.Num) != indexVal.Num {
					return fmt.Errorf("type error: list index must be a finite whole number, got %v", indexVal.Num)
				}
				list, ok := leftVal.Obj.([]value.Value)
				if !ok {
					return fmt.Errorf("type error: malformed list value")
				}

				// 1-based indexing adjustment: convert user index to 0-based slice index
				idx := int(indexVal.Num) - 1

				if idx < 0 || idx >= len(list) {
					return fmt.Errorf("index out of bounds: %d (length %d)", int(indexVal.Num), len(list))
				}
				vm.Push(list[idx])
				break
			}
			if leftVal.Type == value.ValMap {
				m, ok := leftVal.Obj.(*value.MapObject)
				if !ok || m == nil {
					return fmt.Errorf("type error: malformed map value")
				}
				key, keyErr := value.MapKey(indexVal)
				if keyErr != nil {
					return keyErr
				}
				if idx, ok := m.Index[key]; ok {
					vm.Push(m.Entries[idx].Value)
				} else {
					vm.Push(value.NewNone())
				}
				break
			}
			return fmt.Errorf("type error: indexing unsupported for type %s", leftVal.Type)

		case bytecode.OpIterInit:
			iterable, err := vm.Pop()
			if err != nil {
				return err
			}
			it := &value.IteratorObject{}
			switch iterable.Type {
			case value.ValList:
				list, ok := iterable.Obj.([]value.Value)
				if !ok {
					return fmt.Errorf("type error: malformed list value")
				}
				it.List = list
			case value.ValMap:
				m, ok := iterable.Obj.(*value.MapObject)
				if !ok || m == nil {
					return fmt.Errorf("type error: malformed map value")
				}
				it.Map = m
			default:
				return fmt.Errorf("type error: cannot iterate over %s", iterable.Type)
			}
			vm.Push(value.Value{Type: value.ValIterator, Obj: it})

		case bytecode.OpIterNext:
			target, err := vm.readJumpTarget(bytecode.OpIterNext)
			if err != nil {
				return err
			}
			itVal, err := vm.Pop()
			if err != nil {
				return err
			}
			it, ok := itVal.Obj.(*value.IteratorObject)
			if !ok || it == nil || itVal.Type != value.ValIterator {
				return fmt.Errorf("type error: expected iterator")
			}
			var key value.Value
			var val value.Value
			done := false
			if it.Map != nil {
				if it.Index >= len(it.Map.Entries) {
					done = true
				} else {
					entry := it.Map.Entries[it.Index]
					key = entry.Key
					val = entry.Value
					it.Index++
				}
			} else {
				if it.Index >= len(it.List) {
					done = true
				} else {
					key = value.NewNumeric(float64(it.Index + 1))
					val = it.List[it.Index]
					it.Index++
				}
			}
			if done {
				vm.Push(itVal)
				vm.ip = target
				break
			}
			vm.Push(itVal)
			vm.Push(cloneValue(key))
			vm.Push(cloneValue(val))

		case bytecode.OpJump:
			target, err := vm.readJumpTarget(bytecode.OpJump)
			if err != nil {
				return err
			}
			vm.ip = target

		case bytecode.OpJumpIfFalse:
			target, err := vm.readJumpTarget(bytecode.OpJumpIfFalse)
			if err != nil {
				return err
			}

			condition, err := vm.Pop()
			if err != nil {
				return err
			}

			isFalse := false
			if condition.Type == value.ValBoolean {
				isFalse = !condition.Bool
			} else if condition.Type == value.ValNumeric {
				isFalse = (condition.Num == 0)
			} else if condition.Type == value.ValNone {
				isFalse = true
			}

			if isFalse {
				vm.ip = target
			}

		case bytecode.OpLoadFree:
			freeIndex, err := vm.readOperand(bytecode.OpLoadFree)
			if err != nil {
				return err
			}
			currentFrame := vm.frames[vm.frameIndex-1]
			if currentFrame.closure == nil {
				return fmt.Errorf("no active closure in root frame")
			}
			if int(freeIndex) >= len(currentFrame.closure.Free) {
				return fmt.Errorf("free variable index %d out of bounds (count %d)", freeIndex, len(currentFrame.closure.Free))
			}
			val := currentFrame.closure.Free[int(freeIndex)]
			vm.Push(val)

		case bytecode.OpLoadLocal:
			slotIndex, err := vm.readOperand(bytecode.OpLoadLocal)
			if err != nil {
				return err
			}
			currentFrame := vm.frames[vm.frameIndex-1]
			stackIndex := currentFrame.basePointer + int(slotIndex)
			if stackIndex >= len(vm.stack) {
				return fmt.Errorf("local variable slot %d out of bounds (stack size %d)", slotIndex, len(vm.stack)-currentFrame.basePointer)
			}
			val := vm.stack[stackIndex]
			vm.Push(val)

		case bytecode.OpLoadVar:
			dataIndex, err := vm.readOperand(bytecode.OpLoadVar)
			if err != nil {
				return err
			}
			val, exists := vm.globals[dataIndex]
			if !exists {
				return fmt.Errorf("undefined variable index %d", dataIndex)
			}
			vm.Push(val)

		case bytecode.OpLt:
			b, err := vm.Pop()
			if err != nil {
				return err
			}
			a, err := vm.Pop()
			if err != nil {
				return err
			}
			lt := (a.Type == value.ValNumeric && b.Type == value.ValNumeric && a.Num < b.Num)
			vm.Push(value.NewBoolean(lt))

		case bytecode.OpLte:
			b, err := vm.Pop()
			if err != nil {
				return err
			}
			a, err := vm.Pop()
			if err != nil {
				return err
			}
			lte := (a.Type == value.ValNumeric && b.Type == value.ValNumeric && a.Num <= b.Num)
			vm.Push(value.NewBoolean(lte))

		case bytecode.OpMul:
			b, err := vm.Pop()
			if err != nil {
				return err
			}
			a, err := vm.Pop()
			if err != nil {
				return err
			}
			if a.Type == value.ValNumeric && b.Type == value.ValNumeric {
				vm.Push(value.NewNumeric(a.Num * b.Num))
			} else {
				return fmt.Errorf("type error: '*' expects numeric operands")
			}

		case bytecode.OpNeq:
			b, err := vm.Pop()
			if err != nil {
				return err
			}
			a, err := vm.Pop()
			if err != nil {
				return err
			}
			vm.Push(value.NewBoolean(!value.ScalarEqual(a, b)))

		case bytecode.OpPop:
			_, err := vm.Pop()
			if err != nil {
				return err
			}

		case bytecode.OpPushConst:
			constIdx, err := vm.readOperand(bytecode.OpPushConst)
			if err != nil {
				return err
			}
			if int(constIdx) >= len(vm.chunk.Constants) {
				return fmt.Errorf("constant index %d out of bounds", constIdx)
			}
			vm.Push(vm.chunk.Constants[constIdx])

		case bytecode.OpReturn:
			if vm.frameIndex <= 1 {
				return fmt.Errorf("Return statement outside of a function")
			}

			// Pop return value
			retVal, err := vm.Pop()
			if err != nil {
				return err
			}
			retVal = cloneValue(retVal)

			// Pop current frame
			vm.frameIndex--
			currentFrame := vm.frames[vm.frameIndex]

			// A handler frame has finished; later faults may be handled again.
			if vm.handlerFrameIndex > 0 && vm.frameIndex == vm.handlerFrameIndex {
				vm.handlerFrameIndex = 0
			}

			// Reset stack pointer back to frame base pointer
			vm.stack = vm.stack[:currentFrame.basePointer]

			// Restore previous frame IP
			previousFrame := vm.frames[vm.frameIndex-1]
			vm.ip = previousFrame.ip

			// Push return value onto the stack
			vm.Push(retVal)
			if vm.stopFrameIndex != 0 && vm.frameIndex == vm.stopFrameIndex {
				vm.stopRunLoop = true
			}

		case bytecode.OpSetProperty:
			constIdx, err := vm.readOperand(bytecode.OpSetProperty)
			if err != nil {
				return err
			}
			if int(constIdx) >= len(vm.chunk.Constants) {
				return fmt.Errorf("constant index %d out of bounds", constIdx)
			}

			propNameVal := vm.chunk.Constants[constIdx]
			if propNameVal.Type != value.ValString {
				return fmt.Errorf("constant %d is not a property name", constIdx)
			}
			propName := propNameVal.Str

			val, err := vm.Pop()
			if err != nil {
				return err
			}

			targetVal, err := vm.Pop()
			if err != nil {
				return err
			}

			if targetVal.Type == value.ValStruct {
				m, ok := targetVal.Obj.(map[string]value.Value)
				if !ok {
					return fmt.Errorf("type error: malformed struct value")
				}
				m[propName] = val
			} else {
				return fmt.Errorf("type error: property assignment unsupported for type %s", targetVal.Type)
			}

		case bytecode.OpStoreLocal:
			slotIndex, err := vm.readOperand(bytecode.OpStoreLocal)
			if err != nil {
				return err
			}
			currentFrame := vm.frames[vm.frameIndex-1]
			stackIndex := currentFrame.basePointer + int(slotIndex)
			if stackIndex >= len(vm.stack) {
				return fmt.Errorf("local variable slot %d out of bounds (stack size %d)", slotIndex, len(vm.stack)-currentFrame.basePointer)
			}
			val, err := vm.Pop()
			if err != nil {
				return err
			}
			vm.stack[stackIndex] = cloneValue(val)

		case bytecode.OpStoreVar:
			dataIndex, err := vm.readOperand(bytecode.OpStoreVar)
			if err != nil {
				return err
			}
			if dataIndex < modules.UserGlobalStart {
				return fmt.Errorf("cannot assign to reserved global slot %d", dataIndex)
			}
			val, err := vm.Pop()
			if err != nil {
				return err
			}
			vm.globals[dataIndex] = cloneValue(val)

		case bytecode.OpSub:
			b, err := vm.Pop()
			if err != nil {
				return err
			}
			a, err := vm.Pop()
			if err != nil {
				return err
			}
			if a.Type == value.ValNumeric && b.Type == value.ValNumeric {
				vm.Push(value.NewNumeric(a.Num - b.Num))
			} else {
				return fmt.Errorf("type error: '-' expects numeric operands")
			}

		default:
			return fmt.Errorf("unknown opcode %d at instruction pointer %d", op, vm.ip-1)
		}
	}
	return nil
}

func cloneValue(val value.Value) value.Value {
	return value.Clone(val)
}
