package compiler

import (
	"fmt"
	"plain/pkg/ast"
	"plain/pkg/bytecode"
	"plain/pkg/diagnostics"
	"plain/pkg/modules"
	"plain/pkg/token"
	"plain/pkg/value"
)

type Compiler struct {
	chunk          *bytecode.Chunk
	symbolTable    *SymbolTable
	variableTypes  map[string]string // Tracks declared type per variable name
	structTypes    map[string][]*ast.StructMember
	globalVarCount byte
	localVarCount  byte
	inFunction     bool
	loopContexts   []loopContext
	returnTypes    []string
}

type loopContext struct {
	breakJumps    []int
	continueJumps []int
	iteratorPop   bool
}

func New() *Compiler {
	c := &Compiler{
		chunk:          bytecode.NewChunk(),
		symbolTable:    NewSymbolTable(),
		variableTypes:  make(map[string]string),
		structTypes:    make(map[string][]*ast.StructMember),
		globalVarCount: modules.UserGlobalStart,
		localVarCount:  0,
		inFunction:     false,
	}

	for slot, module := range modules.StandardModules() {
		c.registerGlobalModule(module.Name, byte(slot))
	}

	return c
}

func (c *Compiler) Bytecode() *bytecode.Chunk {
	// Append a clean Halt at the end of compilation
	c.chunk.WriteOpcode(bytecode.OpHalt)
	return c.chunk
}

// Compile compiles a node and attaches its source line to any error it raises.
func (c *Compiler) Compile(node ast.Node) error {
	previousLine := c.chunk.CurrentLine()
	if line := ast.NodeLine(node); line > 0 {
		c.chunk.SetLine(line)
	}
	err := c.compileNode(node)
	c.chunk.SetLine(previousLine)
	if err == nil {
		return nil
	}
	return diagnostics.New(ast.NodeLine(node), err)
}

func (c *Compiler) compileNode(node ast.Node) error {
	switch n := node.(type) {
	case *ast.AssignmentStatement:
		switch left := n.Left.(type) {
		case *ast.Identifier:
			// 1. Resolve the target and reject reassignment to constants.
			symbol, exists := c.symbolTable.Resolve(left.Value)
			if !exists {
				return fmt.Errorf("undefined variable for assignment: %s", left.Value)
			}
			if symbol.Immutable {
				return fmt.Errorf("cannot assign to constant: %s", left.Value)
			}
			// 2. Compile RHS expression
			if err := c.Compile(n.Value); err != nil {
				return err
			}
			// 3. Emit store instruction and slot index based on scope
			if symbol.Scope == GlobalScope || !c.inFunction {
				c.chunk.WriteOpcode(bytecode.OpStoreVar)
				c.chunk.WriteByte(symbol.Index)
			} else {
				c.chunk.WriteOpcode(bytecode.OpStoreLocal)
				c.chunk.WriteByte(symbol.Index)
			}

		case *ast.PropertyAccessExpression:
			if name, ok := c.rootConstName(left.Left); ok {
				return fmt.Errorf("cannot assign to property through constant: %s", name)
			}
			// 1. Compile object expression (pushes struct value)
			if err := c.Compile(left.Left); err != nil {
				return err
			}
			// 2. Compile RHS expression (pushes new value)
			if err := c.Compile(n.Value); err != nil {
				return err
			}
			// 3. Add property name as constant
			propNameVal := value.NewString(left.Property.Value)
			constIdx, err := c.chunk.AddConstant(propNameVal)
			if err != nil {
				return err
			}
			c.chunk.WriteOpcode(bytecode.OpSetProperty)
			c.chunk.WriteByte(constIdx)

		default:
			return fmt.Errorf("invalid left-hand side for assignment: %T", n.Left)
		}

	case *ast.BooleanLiteral:
		val := value.NewBoolean(n.Value)
		constIdx, err := c.chunk.AddConstant(val)
		if err != nil {
			return err
		}
		c.chunk.WriteOpcode(bytecode.OpPushConst)
		c.chunk.WriteByte(constIdx)

	case *ast.CallExpression:
		// 1. Compile the function expression (evaluates to the FunctionObject)
		if err := c.Compile(n.Function); err != nil {
			return err
		}
		// 2. Compile arguments
		for _, arg := range n.Arguments {
			if err := c.Compile(arg); err != nil {
				return err
			}
		}
		// 3. Emit OpCall with argument count
		c.chunk.WriteOpcode(bytecode.OpCall)
		c.chunk.WriteByte(byte(len(n.Arguments)))

	case *ast.ExpressionStatement:
		if err := c.Compile(n.Expression); err != nil {
			return err
		}
		c.chunk.WriteOpcode(bytecode.OpPop)

	case *ast.ForEachStatement:
		oldSymbolTable := c.symbolTable
		c.symbolTable = NewEnclosedSymbolTable(oldSymbolTable)

		if err := c.Compile(n.Iterable); err != nil {
			c.symbolTable = oldSymbolTable
			return err
		}
		c.chunk.WriteOpcode(bytecode.OpIterInit)

		keyIndex := byte(255)
		if n.KeyName != nil {
			if !c.inFunction {
				ksym, exists := c.symbolTable.Resolve(n.KeyName.Value)
				if !exists {
					ksym = Symbol{Name: n.KeyName.Value, Scope: GlobalScope, Index: c.globalVarCount}
					c.symbolTable.Store[n.KeyName.Value] = ksym
					c.globalVarCount++
				}
				keyIndex = ksym.Index
				c.variableTypes[n.KeyName.Value] = ""
			} else {
				ksym := c.symbolTable.Define(n.KeyName.Value, c.localVarCount)
				c.localVarCount++
				keyIndex = ksym.Index
				c.variableTypes[n.KeyName.Value] = ""
			}
		}

		var valSymbol Symbol
		if !c.inFunction {
			sym, exists := c.symbolTable.Resolve(n.ValueName.Value)
			if !exists {
				sym = Symbol{Name: n.ValueName.Value, Scope: GlobalScope, Index: c.globalVarCount}
				c.symbolTable.Store[n.ValueName.Value] = sym
				c.globalVarCount++
			}
			valSymbol = sym
			c.variableTypes[n.ValueName.Value] = ""
		} else {
			valSymbol = c.symbolTable.Define(n.ValueName.Value, c.localVarCount)
			c.localVarCount++
			c.variableTypes[n.ValueName.Value] = ""
		}

		loopStart := len(c.chunk.Code)
		iterJumpPos := c.emit(bytecode.OpIterNext, 9999)

		// OpIterNext pushed key, val (val on top) when not done
		if !c.inFunction {
			c.chunk.WriteOpcode(bytecode.OpStoreVar)
		} else {
			c.chunk.WriteOpcode(bytecode.OpStoreLocal)
		}
		c.chunk.WriteByte(valSymbol.Index)
		if n.KeyName != nil {
			if !c.inFunction {
				c.chunk.WriteOpcode(bytecode.OpStoreVar)
			} else {
				c.chunk.WriteOpcode(bytecode.OpStoreLocal)
			}
			c.chunk.WriteByte(keyIndex)
		} else {
			c.chunk.WriteOpcode(bytecode.OpPop)
		}

		contextIndex := len(c.loopContexts)
		c.loopContexts = append(c.loopContexts, loopContext{iteratorPop: true})
		for _, stmt := range n.Body {
			if err := c.Compile(stmt); err != nil {
				c.loopContexts = c.loopContexts[:contextIndex]
				c.symbolTable = oldSymbolTable
				return err
			}
		}
		continueTarget := len(c.chunk.Code)
		for _, jumpPos := range c.loopContexts[contextIndex].continueJumps {
			c.changeOperand(jumpPos, continueTarget)
		}
		c.emit(bytecode.OpJump, loopStart)
		endLoop := len(c.chunk.Code)
		c.changeOperand(iterJumpPos, endLoop)
		for _, jumpPos := range c.loopContexts[contextIndex].breakJumps {
			c.changeOperand(jumpPos, endLoop)
		}
		c.loopContexts = c.loopContexts[:contextIndex]
		c.chunk.WriteOpcode(bytecode.OpPop) // pop iterator
		c.symbolTable = oldSymbolTable

	case *ast.ForStatement:
		// 1. Enter loop block scope (prevents loop iterator leakage)
		c.symbolTable = NewEnclosedSymbolTable(c.symbolTable)

		// 2. Evaluate Start expression
		if err := c.Compile(n.Start); err != nil {
			c.symbolTable = c.symbolTable.Parent // Ensure scope is restored on error
			return err
		}

		// Allocate or define loop variable in the current enclosed scope
		symbol, exists := c.symbolTable.Resolve(n.VarName.Value)
		if !exists {
			if !c.inFunction {
				symbol = Symbol{Name: n.VarName.Value, Scope: GlobalScope, Index: c.globalVarCount}
				c.symbolTable.Store[n.VarName.Value] = symbol
				c.globalVarCount++
			} else {
				symbol = c.symbolTable.Define(n.VarName.Value, c.localVarCount)
				c.localVarCount++
			}
		}

		// Store start value into loop variable
		if !c.inFunction {
			c.chunk.WriteOpcode(bytecode.OpStoreVar)
			c.chunk.WriteByte(symbol.Index)
		} else {
			c.chunk.WriteOpcode(bytecode.OpStoreLocal)
			c.chunk.WriteByte(symbol.Index)
		}

		// 3. Evaluate End expression and store in a temporary variable slot
		if err := c.Compile(n.End); err != nil {
			c.symbolTable = c.symbolTable.Parent
			return err
		}

		var endSymbol Symbol
		if !c.inFunction {
			endSymbol = Symbol{Name: "__end_temp", Scope: GlobalScope, Index: c.globalVarCount}
			c.symbolTable.Store["__end_temp"] = endSymbol
			c.globalVarCount++
			c.chunk.WriteOpcode(bytecode.OpStoreVar)
		} else {
			endSymbol = c.symbolTable.Define("__end_temp", c.localVarCount)
			c.localVarCount++
			c.chunk.WriteOpcode(bytecode.OpStoreLocal)
		}
		c.chunk.WriteByte(endSymbol.Index)

		// 4. Evaluate Step expression (or default to 1) and store in a temp slot
		if n.Step != nil {
			if err := c.Compile(n.Step); err != nil {
				c.symbolTable = c.symbolTable.Parent
				return err
			}
		} else {
			litVal := value.NewNumeric(1)
			constIdx, err := c.chunk.AddConstant(litVal)
			if err != nil {
				return err
			}
			c.chunk.WriteOpcode(bytecode.OpPushConst)
			c.chunk.WriteByte(constIdx)
		}

		var stepSymbol Symbol
		if !c.inFunction {
			stepSymbol = Symbol{Name: "__step_temp", Scope: GlobalScope, Index: c.globalVarCount}
			c.symbolTable.Store["__step_temp"] = stepSymbol
			c.globalVarCount++
			c.chunk.WriteOpcode(bytecode.OpStoreVar)
		} else {
			stepSymbol = c.symbolTable.Define("__step_temp", c.localVarCount)
			c.localVarCount++
			c.chunk.WriteOpcode(bytecode.OpStoreLocal)
		}
		c.chunk.WriteByte(stepSymbol.Index)

		// --- LOOP START POSITION ---
		loopStartIndex := len(c.chunk.Code)

		// Condition Check: load loop var, load end temp, compare <=
		if !c.inFunction {
			c.chunk.WriteOpcode(bytecode.OpLoadVar)
		} else {
			c.chunk.WriteOpcode(bytecode.OpLoadLocal)
		}
		c.chunk.WriteByte(symbol.Index)

		if !c.inFunction {
			c.chunk.WriteOpcode(bytecode.OpLoadVar)
		} else {
			c.chunk.WriteOpcode(bytecode.OpLoadLocal)
		}
		c.chunk.WriteByte(endSymbol.Index)

		c.chunk.WriteOpcode(bytecode.OpLte)

		// Emit JumpIfFalse to exit the loop
		exitJumpPos := c.emit(bytecode.OpJumpIfFalse, 9999)

		// 5. Compile the loop body and collect jumps emitted by Break/Continue statements.
		breakJumps, continueJumps, err := c.compileLoopBody(n.Body)
		if err != nil {
			c.symbolTable = c.symbolTable.Parent
			return err
		}

		// 6. Increment loop variable: i = i + step
		continueTarget := len(c.chunk.Code)
		for _, jumpPos := range continueJumps {
			c.changeOperand(jumpPos, continueTarget)
		}
		if !c.inFunction {
			c.chunk.WriteOpcode(bytecode.OpLoadVar)
		} else {
			c.chunk.WriteOpcode(bytecode.OpLoadLocal)
		}
		c.chunk.WriteByte(symbol.Index)

		if !c.inFunction {
			c.chunk.WriteOpcode(bytecode.OpLoadVar)
		} else {
			c.chunk.WriteOpcode(bytecode.OpLoadLocal)
		}
		c.chunk.WriteByte(stepSymbol.Index)

		c.chunk.WriteOpcode(bytecode.OpAdd)

		if !c.inFunction {
			c.chunk.WriteOpcode(bytecode.OpStoreVar)
		} else {
			c.chunk.WriteOpcode(bytecode.OpStoreLocal)
		}
		c.chunk.WriteByte(symbol.Index)

		// 7. Jump back to loop start
		c.emit(bytecode.OpJump, loopStartIndex)

		// Patch exit jump target
		endLoopIndex := len(c.chunk.Code)
		c.changeOperand(exitJumpPos, endLoopIndex)
		for _, jumpPos := range breakJumps {
			c.changeOperand(jumpPos, endLoopIndex)
		}

		// 8. Exit loop block scope
		c.symbolTable = c.symbolTable.Parent

	case *ast.WhileStatement:
		oldSymbolTable := c.symbolTable
		c.symbolTable = NewEnclosedSymbolTable(oldSymbolTable)

		loopStartIndex := len(c.chunk.Code)
		if err := c.Compile(n.Condition); err != nil {
			c.symbolTable = oldSymbolTable
			return err
		}
		exitJumpPos := c.emit(bytecode.OpJumpIfFalse, 9999)

		breakJumps, continueJumps, err := c.compileLoopBody(n.Body)
		if err != nil {
			c.symbolTable = oldSymbolTable
			return err
		}
		continueTarget := len(c.chunk.Code)
		for _, jumpPos := range continueJumps {
			c.changeOperand(jumpPos, continueTarget)
		}
		c.emit(bytecode.OpJump, loopStartIndex)

		endLoopIndex := len(c.chunk.Code)
		c.changeOperand(exitJumpPos, endLoopIndex)
		for _, jumpPos := range breakJumps {
			c.changeOperand(jumpPos, endLoopIndex)
		}
		c.symbolTable = oldSymbolTable

	case *ast.BreakStatement:
		if len(c.loopContexts) == 0 {
			return fmt.Errorf("Break used outside a loop")
		}
		lastContext := len(c.loopContexts) - 1
		if c.loopContexts[lastContext].iteratorPop {
			c.chunk.WriteOpcode(bytecode.OpPop)
		}
		jumpPos := c.emit(bytecode.OpJump, 9999)
		c.loopContexts[lastContext].breakJumps = append(c.loopContexts[lastContext].breakJumps, jumpPos)

	case *ast.ContinueStatement:
		if len(c.loopContexts) == 0 {
			return fmt.Errorf("Continue used outside a loop")
		}
		jumpPos := c.emit(bytecode.OpJump, 9999)
		lastContext := len(c.loopContexts) - 1
		c.loopContexts[lastContext].continueJumps = append(c.loopContexts[lastContext].continueJumps, jumpPos)

	case *ast.FunctionStatement:
		// 1. Pre-register function name in the current symbol table so it can reference itself recursively
		funcSymbol, exists := c.symbolTable.Resolve(n.Name.Value)
		if !exists {
			// Define function slot in the outer scope
			if !c.inFunction {
				funcSymbol = Symbol{Name: n.Name.Value, Scope: GlobalScope, Index: c.globalVarCount}
				c.symbolTable.Store[n.Name.Value] = funcSymbol
				c.globalVarCount++
			} else {
				funcSymbol = c.symbolTable.Define(n.Name.Value, c.localVarCount)
				c.localVarCount++ // <--- Ensure local variable slot count increments here!
			}
		}

		// 2. Emit a jump around the function body
		skipJumpPos := c.emit(bytecode.OpJump, 9999)

		// 3. Record function start address
		funcStartIndex := len(c.chunk.Code)

		// 4. Enter enclosed symbol table for the function scope
		oldSymbolTable := c.symbolTable
		c.symbolTable = NewFunctionSymbolTable(oldSymbolTable)

		oldInFunction := c.inFunction
		c.inFunction = true

		oldLocalVarCount := c.localVarCount
		c.localVarCount = 0 // Function frames start local indices at 0
		oldLoopContexts := c.loopContexts
		c.loopContexts = nil
		c.returnTypes = append(c.returnTypes, n.ReturnType)

		// Define receiver in the function's symbol table if present
		if n.Receiver != nil {
			c.symbolTable.Define(n.Receiver.Name.Value, c.localVarCount)
			c.localVarCount++
		}

		// Define parameters in the function's symbol table with explicit indices
		for _, param := range n.Parameters {
			c.symbolTable.Define(param.Name.Value, c.localVarCount)
			c.localVarCount++
		}

		// 5. Compile function body statements
		for _, stmt := range n.Body {
			if err := c.Compile(stmt); err != nil {
				c.symbolTable = oldSymbolTable
				c.inFunction = oldInFunction
				c.localVarCount = oldLocalVarCount
				c.loopContexts = oldLoopContexts
				return err
			}
		}

		// Ensure every function ends with a return (defaulting to None)
		noneConstIdx, err := c.chunk.AddConstant(value.NewNone())
		if err != nil {
			return err
		}
		c.chunk.WriteOpcode(bytecode.OpPushConst)
		c.chunk.WriteByte(noneConstIdx)
		c.chunk.WriteOpcode(bytecode.OpReturn)

		// Capture the inner symbol table and local var count before restoring the outer context!
		funcSymbolTable := c.symbolTable
		functionLocalVarCount := c.localVarCount

		// Restore outer context
		c.symbolTable = oldSymbolTable
		c.inFunction = oldInFunction
		c.localVarCount = oldLocalVarCount
		c.loopContexts = oldLoopContexts
		c.returnTypes = c.returnTypes[:len(c.returnTypes)-1]

		// Patch skip jump & store function object...
		endFuncIndex := len(c.chunk.Code)
		c.changeOperand(skipJumpPos, endFuncIndex)

		// 6. Check if the function captured any free variables using the inner symbol table
		freeSymbols := funcSymbolTable.FreeSymbols
		numFree := len(freeSymbols)

		// Create function object
		fnObj := &value.FunctionObject{
			Name:                  n.Name.Value,
			InstructionStartIndex: funcStartIndex,
			ParamCount:            len(n.Parameters),
			LocalVarCount:         int(functionLocalVarCount),
			ReturnType:            n.ReturnType,
		}
		constIdx, err := c.chunk.AddConstant(value.Value{Type: value.ValFunction, Obj: fnObj})
		if err != nil {
			return err
		}

		if numFree > 0 {
			// For each free symbol, emit instructions to load it from the enclosing scope
			for _, s := range freeSymbols {
				if s.Scope == LocalScope {
					c.chunk.WriteOpcode(bytecode.OpLoadLocal)
					c.chunk.WriteByte(s.Index)
				} else if s.Scope == FreeScope {
					c.chunk.WriteOpcode(bytecode.OpLoadFree)
					c.chunk.WriteByte(s.Index)
				}
			}

			// Emit OpClosure taking the function constant index and free count
			c.chunk.WriteOpcode(bytecode.OpClosure)
			c.chunk.WriteByte(constIdx)
			c.chunk.WriteByte(byte(numFree))
		} else {
			// Standard function (no free variables)
			c.chunk.WriteOpcode(bytecode.OpPushConst)
			c.chunk.WriteByte(constIdx)
		}

		// Store the resulting function/closure into its variable slot
		if funcSymbol.Scope == GlobalScope {
			c.chunk.WriteOpcode(bytecode.OpStoreVar)
			c.chunk.WriteByte(funcSymbol.Index)
		} else {
			c.chunk.WriteOpcode(bytecode.OpStoreLocal)
			c.chunk.WriteByte(funcSymbol.Index)
		}

	case *ast.Identifier:
		symbol, exists := c.symbolTable.Resolve(n.Value)
		if !exists {
			return fmt.Errorf("undefined variable: %s", n.Value)
		}

		if symbol.Scope == GlobalScope || !c.inFunction {
			c.chunk.WriteOpcode(bytecode.OpLoadVar)
			c.chunk.WriteByte(symbol.Index)
		} else if symbol.Scope == LocalScope {
			c.chunk.WriteOpcode(bytecode.OpLoadLocal)
			c.chunk.WriteByte(symbol.Index)
		} else if symbol.Scope == FreeScope {
			c.chunk.WriteOpcode(bytecode.OpLoadFree)
			c.chunk.WriteByte(symbol.Index)
		}
		return nil

	case *ast.IfStatement:
		branches := append([]ast.ElseIfBranch{{
			Condition:   n.Condition,
			Consequence: n.Consequence,
		}}, n.ElseIfs...)
		var falseJumps []int
		var endJumps []int

		for i, branch := range branches {
			if i > 0 {
				c.changeOperand(falseJumps[len(falseJumps)-1], len(c.chunk.Code))
			}
			if err := c.Compile(branch.Condition); err != nil {
				return err
			}
			falseJumps = append(falseJumps, c.emit(bytecode.OpJumpIfFalse, 9999))

			for _, stmt := range branch.Consequence {
				if err := c.Compile(stmt); err != nil {
					return err
				}
			}
			if len(branches) > 1 || len(n.Alternative) > 0 {
				endJumps = append(endJumps, c.emit(bytecode.OpJump, 9999))
			}
		}

		if len(falseJumps) > 0 {
			c.changeOperand(falseJumps[len(falseJumps)-1], len(c.chunk.Code))
		}
		for _, stmt := range n.Alternative {
			if err := c.Compile(stmt); err != nil {
				return err
			}
		}
		endPos := len(c.chunk.Code)
		for _, jump := range endJumps {
			c.changeOperand(jump, endPos)
		}

	case *ast.SelectStatement:
		if err := c.Compile(n.Value); err != nil {
			return err
		}
		var selector Symbol
		if c.inFunction {
			selector = Symbol{Scope: LocalScope, Index: c.localVarCount}
			c.localVarCount++
			c.chunk.WriteOpcode(bytecode.OpStoreLocal)
		} else {
			selector = Symbol{Scope: GlobalScope, Index: c.globalVarCount}
			c.globalVarCount++
			c.chunk.WriteOpcode(bytecode.OpStoreVar)
		}
		c.chunk.WriteByte(selector.Index)

		var failedCaseJumps []int
		var endJumps []int
		for _, clause := range n.Cases {
			if len(failedCaseJumps) > 0 {
				c.changeOperand(failedCaseJumps[len(failedCaseJumps)-1], len(c.chunk.Code))
			}
			for i, caseValue := range clause.Values {
				if selector.Scope == GlobalScope {
					c.chunk.WriteOpcode(bytecode.OpLoadVar)
				} else {
					c.chunk.WriteOpcode(bytecode.OpLoadLocal)
				}
				c.chunk.WriteByte(selector.Index)
				if err := c.Compile(caseValue); err != nil {
					return err
				}
				c.chunk.WriteOpcode(bytecode.OpEq)
				if i > 0 {
					c.chunk.WriteOpcode(bytecode.OpOr)
				}
			}
			failedCaseJumps = append(failedCaseJumps, c.emit(bytecode.OpJumpIfFalse, 9999))
			for _, stmt := range clause.Body {
				if err := c.Compile(stmt); err != nil {
					return err
				}
			}
			endJumps = append(endJumps, c.emit(bytecode.OpJump, 9999))
		}

		if len(failedCaseJumps) > 0 {
			c.changeOperand(failedCaseJumps[len(failedCaseJumps)-1], len(c.chunk.Code))
		}
		for _, stmt := range n.Alternative {
			if err := c.Compile(stmt); err != nil {
				return err
			}
		}
		endPos := len(c.chunk.Code)
		for _, jump := range endJumps {
			c.changeOperand(jump, endPos)
		}

	case *ast.IndexExpression:
		if err := c.Compile(n.Left); err != nil {
			return err
		}
		if err := c.Compile(n.Index); err != nil {
			return err
		}
		c.chunk.WriteOpcode(bytecode.OpIndex)

	case *ast.InfixExpression:
		// Compile left-hand side
		if err := c.Compile(n.Left); err != nil {
			return err
		}
		// Compile right-hand side
		if err := c.Compile(n.Right); err != nil {
			return err
		}

		// Emit operator instruction
		switch n.Operator {
		case "And":
			c.chunk.WriteOpcode(bytecode.OpAnd)
		case "Or":
			c.chunk.WriteOpcode(bytecode.OpOr)
		case "+":
			c.chunk.WriteOpcode(bytecode.OpAdd)
		case "/":
			c.chunk.WriteOpcode(bytecode.OpDiv)
		case "==", "=":
			c.chunk.WriteOpcode(bytecode.OpEq)
		case ">":
			c.chunk.WriteOpcode(bytecode.OpGt)
		case ">=":
			c.chunk.WriteOpcode(bytecode.OpGte)
		case "<":
			c.chunk.WriteOpcode(bytecode.OpLt)
		case "<=":
			c.chunk.WriteOpcode(bytecode.OpLte)
		case "*":
			c.chunk.WriteOpcode(bytecode.OpMul)
		case "!=":
			c.chunk.WriteOpcode(bytecode.OpNeq)
		case "-":
			c.chunk.WriteOpcode(bytecode.OpSub)
		default:
			return fmt.Errorf("unsupported infix operator %s", n.Operator)
		}

	case *ast.IntegerLiteral:
		literalVal := value.NewNumeric(n.Value)
		constIdx, err := c.chunk.AddConstant(literalVal)
		if err != nil {
			return err
		}
		c.chunk.WriteOpcode(bytecode.OpPushConst)
		c.chunk.WriteByte(constIdx)

	case *ast.ListLiteral:
		for _, el := range n.Elements {
			if err := c.Compile(el); err != nil {
				return err
			}
		}
		c.chunk.WriteOpcode(bytecode.OpBuildList)
		c.chunk.WriteByte(byte(len(n.Elements)))

	case *ast.NoneLiteral:
		val := value.NewNone()
		constIdx, err := c.chunk.AddConstant(val)
		if err != nil {
			return err
		}
		c.chunk.WriteOpcode(bytecode.OpPushConst)
		c.chunk.WriteByte(constIdx)

	case *ast.Program:
		for _, s := range n.Statements {
			if structStmt, ok := s.(*ast.StructStatement); ok {
				c.structTypes[structStmt.Name.Value] = structStmt.Members
			}
		}

		// 1. Pre-scan pass: register top-level declarations for forward references.
		for _, s := range n.Statements {
			if fnStmt, ok := s.(*ast.FunctionStatement); ok {
				_, exists := c.symbolTable.Resolve(fnStmt.Name.Value)
				if !exists {
					if !c.inFunction {
						symbol := Symbol{
							Name:  fnStmt.Name.Value,
							Scope: GlobalScope,
							Index: c.globalVarCount,
						}
						c.symbolTable.Store[fnStmt.Name.Value] = symbol
						c.globalVarCount++
					}
				}
			}
		}

		for _, s := range n.Statements {
			varStmt, ok := s.(*ast.VarStatement)
			if !ok {
				continue
			}
			if _, exists := c.symbolTable.Resolve(varStmt.Name.Value); exists {
				continue
			}
			symbol := Symbol{
				Name:      varStmt.Name.Value,
				Scope:     GlobalScope,
				Index:     c.globalVarCount,
				Immutable: varStmt.Token.Type == token.CONST,
			}
			c.symbolTable.Store[varStmt.Name.Value] = symbol
			c.globalVarCount++
		}

		// 2. Compile function declarations first so they are initialized before use.
		for _, s := range n.Statements {
			if _, ok := s.(*ast.FunctionStatement); !ok {
				continue
			}
			if err := c.Compile(s); err != nil {
				return err
			}
		}

		// 3. Compile the remaining statements in source order.
		for _, s := range n.Statements {
			if _, ok := s.(*ast.FunctionStatement); ok {
				continue
			}
			if err := c.Compile(s); err != nil {
				return err
			}
		}

	case *ast.PropertyAccessExpression:
		if err := c.Compile(n.Left); err != nil {
			return err
		}
		// Add property name as a constant in the constant pool
		propNameVal := value.NewString(n.Property.Value)
		constIdx, err := c.chunk.AddConstant(propNameVal)
		if err != nil {
			return err
		}
		c.chunk.WriteOpcode(bytecode.OpGetProperty)
		c.chunk.WriteByte(constIdx)

	case *ast.ReturnStatement:
		if !c.inFunction {
			return fmt.Errorf("Return statement outside of a function")
		}
		expectedReturnType := c.returnTypes[len(c.returnTypes)-1]
		if n.ReturnValue != nil {
			if exprType, err := c.inferExpressionType(n.ReturnValue); err == nil && exprType != "" && expectedReturnType != "" && exprType != expectedReturnType {
				return fmt.Errorf("type mismatch for return: declared %s, got %s", expectedReturnType, exprType)
			}
			if err := c.Compile(n.ReturnValue); err != nil {
				return err
			}
		} else {
			if expectedReturnType != "" && expectedReturnType != "None" {
				return fmt.Errorf("type mismatch for return: declared %s, got None", expectedReturnType)
			}
			// Return None by default
			noneConstIdx, err := c.chunk.AddConstant(value.NewNone())
			if err != nil {
				return err
			}
			c.chunk.WriteOpcode(bytecode.OpPushConst)
			c.chunk.WriteByte(noneConstIdx)
		}
		c.chunk.WriteOpcode(bytecode.OpReturn)

	case *ast.StringLiteral:
		val := value.NewString(n.Value)
		constIdx, err := c.chunk.AddConstant(val)
		if err != nil {
			return err
		}
		c.chunk.WriteOpcode(bytecode.OpPushConst)
		c.chunk.WriteByte(constIdx)

	case *ast.StructStatement:
		c.structTypes[n.Name.Value] = n.Members
		return nil

	case *ast.VarStatement:
		if n.TypeName == "" {
			return fmt.Errorf("type required for variable '%s' (Option Explicit)", n.Name.Value)
		}

		if n.Value == nil {
			if n.Token.Type == token.CONST {
				return fmt.Errorf("constant '%s' requires an initializer", n.Name.Value)
			}
			initial, err := c.defaultValue(n.TypeName, make(map[string]bool))
			if err != nil {
				return err
			}
			if initial.Type == value.ValStruct {
				constIdx, err := c.chunk.AddConstant(initial)
				if err != nil {
					return err
				}
				c.chunk.WriteOpcode(bytecode.OpBuildStruct)
				c.chunk.WriteByte(constIdx)
			} else {
				constIdx, err := c.chunk.AddConstant(initial)
				if err != nil {
					return err
				}
				c.chunk.WriteOpcode(bytecode.OpPushConst)
				c.chunk.WriteByte(constIdx)
			}
		} else {
			// Infer type of RHS expression
			exprType, err := c.inferExpressionType(n.Value)
			if err != nil {
				return err
			}

			// If we can statically determine the RHS type, enforce a match
			if exprType != "" && exprType != n.TypeName {
				return fmt.Errorf("type mismatch for '%s': declared %s, got %s", n.Name.Value, n.TypeName, exprType)
			}

			// Compile the RHS expression
			if err := c.Compile(n.Value); err != nil {
				return err
			}
		}

		// Define the variable in the current symbol table scope.
		var symbol Symbol
		if !c.inFunction {
			symbol, exists := c.symbolTable.Resolve(n.Name.Value)
			if !exists {
				symbol = Symbol{
					Name:      n.Name.Value,
					Scope:     GlobalScope,
					Index:     c.globalVarCount,
					Immutable: n.Token.Type == token.CONST,
				}
				c.symbolTable.Store[n.Name.Value] = symbol
				c.globalVarCount++
			} else if n.Token.Type == token.CONST {
				symbol.Immutable = true
				c.symbolTable.Store[n.Name.Value] = symbol
			}
			c.chunk.WriteOpcode(bytecode.OpStoreVar)
			c.chunk.WriteByte(symbol.Index)
		} else {
			symbol = c.symbolTable.Define(n.Name.Value, c.localVarCount)
			symbol.Immutable = n.Token.Type == token.CONST
			c.symbolTable.Store[n.Name.Value] = symbol
			c.localVarCount++
			c.chunk.WriteOpcode(bytecode.OpStoreLocal)
			c.chunk.WriteByte(symbol.Index)
		}

	default:
		return fmt.Errorf("unsupported AST node type: %T", n)
	}

	return nil
}

func (c *Compiler) changeOperand(opPos int, operand int) {
	// The operand starts immediately after the opcode
	c.chunk.Code[opPos+1] = byte(operand & 0xff)
	c.chunk.Code[opPos+2] = byte((operand >> 8) & 0xff)
}

func (c *Compiler) compileLoopBody(body []ast.Statement) ([]int, []int, error) {
	contextIndex := len(c.loopContexts)
	c.loopContexts = append(c.loopContexts, loopContext{})
	for _, stmt := range body {
		if err := c.Compile(stmt); err != nil {
			c.loopContexts = c.loopContexts[:contextIndex]
			return nil, nil, err
		}
	}
	breakJumps := append([]int(nil), c.loopContexts[contextIndex].breakJumps...)
	continueJumps := append([]int(nil), c.loopContexts[contextIndex].continueJumps...)
	c.loopContexts = c.loopContexts[:contextIndex]
	return breakJumps, continueJumps, nil
}

func (c *Compiler) emit(op bytecode.Opcode, operands ...int) int {
	pos := len(c.chunk.Code)
	c.chunk.WriteOpcode(op)
	if len(operands) == 1 {
		// Most ops use 16-bit operand (low, high)
		operand := operands[0]
		c.chunk.WriteByte(byte(operand & 0xff))
		c.chunk.WriteByte(byte((operand >> 8) & 0xff))
		return pos
	}
	for _, operand := range operands {
		c.chunk.WriteByte(byte(operand & 0xff))
	}
	return pos
}

func (c *Compiler) inferExpressionType(expr ast.Expression) (string, error) {
	switch expr.(type) {
	case *ast.BooleanLiteral:
		return "Boolean", nil
	case *ast.IntegerLiteral:
		return "Numeric", nil
	case *ast.NoneLiteral:
		return "None", nil
	case *ast.StringLiteral:
		return "String", nil
	default:
		// For binary expressions, calls, or identifiers, we can expand or default to untyped for now
		return "", nil
	}
}

func (c *Compiler) defaultValue(typeName string, constructing map[string]bool) (value.Value, error) {
	switch typeName {
	case "Boolean":
		return value.NewBoolean(false), nil
	case "Function", "None":
		return value.NewNone(), nil
	case "Handle":
		return value.Value{Type: value.ValHandle}, nil
	case "List":
		return value.Value{Type: value.ValList, Obj: []value.Value{}}, nil
	case "Map":
		return value.NewMap(), nil
	case "Numeric":
		return value.NewNumeric(0), nil
	case "String":
		return value.NewString(""), nil
	}

	members, exists := c.structTypes[typeName]
	if !exists {
		return value.Value{}, fmt.Errorf("unknown type %q for variable", typeName)
	}
	if constructing[typeName] {
		return value.NewNone(), nil
	}

	constructing[typeName] = true
	defer delete(constructing, typeName)

	fields := make(map[string]value.Value, len(members))
	for _, member := range members {
		initial, err := c.defaultValue(member.TypeName, constructing)
		if err != nil {
			return value.Value{}, fmt.Errorf("default value for %s.%s: %w", typeName, member.Name.Value, err)
		}
		fields[member.Name.Value] = initial
	}
	return value.Value{Type: value.ValStruct, Obj: fields}, nil
}

func (c *Compiler) registerGlobalModule(name string, slot byte) {
	symbol := Symbol{
		Name:      name,
		Scope:     GlobalScope,
		Index:     slot,
		Immutable: true,
	}
	c.symbolTable.Store[name] = symbol
	c.variableTypes[name] = "Struct" // Modules are struct namespaces
}

func (c *Compiler) rootConstName(expr ast.Expression) (string, bool) {
	switch e := expr.(type) {
	case *ast.Identifier:
		sym, exists := c.symbolTable.Resolve(e.Value)
		if exists && sym.Immutable {
			return e.Value, true
		}
	case *ast.PropertyAccessExpression:
		return c.rootConstName(e.Left)
	case *ast.IndexExpression:
		return c.rootConstName(e.Left)
	}
	return "", false
}
