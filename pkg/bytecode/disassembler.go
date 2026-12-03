package bytecode

import (
	"fmt"
)

// Disassemble prints a human-readable stream of instructions in a Chunk.
func Disassemble(c *Chunk, name string) {
	fmt.Printf("=== %s ===\n", name)
	offset := 0
	for offset < len(c.Code) {
		next := DisassembleInstruction(c, offset)
		if next <= offset {
			break
		}
		offset = next
	}
}

// disassemblerOperands returns count operand bytes starting immediately after
// the opcode at offset. It reports false when the chunk was truncated.
func disassemblerOperands(c *Chunk, offset, count int) ([]byte, bool) {
	if c == nil || offset < 0 || count < 0 || count > len(c.Code)-offset {
		return nil, false
	}
	return c.Code[offset : offset+count], true
}

// DisassembleInstruction prints a single instruction and returns the next instruction offset.
func DisassembleInstruction(c *Chunk, offset int) int {
	fmt.Printf("%04d  ", offset)
	if c == nil || offset < 0 || offset >= len(c.Code) {
		fmt.Printf("truncated\n")
		return offset + 1
	}
	op := Opcode(c.Code[offset])

	switch op {
	case OpPushConst, OpBuildStruct, OpGetProperty, OpSetProperty:
		operands, ok := disassemblerOperands(c, offset+1, 1)
		if !ok {
			fmt.Printf("%-16s truncated\n", op)
			return len(c.Code)
		}
		constIdx := operands[0]
		if int(constIdx) >= len(c.Constants) {
			fmt.Printf("%-16s %4d ('bad constant')\n", op, constIdx)
			return offset + 2
		}
		val := c.Constants[constIdx]
		fmt.Printf("%-16s %4d ('%s')\n", op, constIdx, val)
		return offset + 2

	case OpStoreVar, OpLoadVar, OpStoreLocal, OpLoadLocal, OpLoadFree, OpCall, OpBuildList:
		operands, ok := disassemblerOperands(c, offset+1, 1)
		if !ok {
			fmt.Printf("%-16s truncated\n", op)
			return len(c.Code)
		}
		idx := operands[0]
		fmt.Printf("%-16s %4d\n", op, idx)
		return offset + 2

	case OpJump, OpJumpIfFalse:
		operands, ok := disassemblerOperands(c, offset+1, 2)
		if !ok {
			fmt.Printf("%-16s truncated\n", op)
			return len(c.Code)
		}
		target := int(operands[0]) | int(operands[1])<<8
		fmt.Printf("%-16s %4d\n", op, target)
		return offset + 3

	case OpClosure:
		operands, ok := disassemblerOperands(c, offset+1, 2)
		if !ok {
			fmt.Printf("%-16s truncated\n", op)
			return len(c.Code)
		}
		constIdx := operands[0]
		numFree := operands[1]
		if int(constIdx) >= len(c.Constants) {
			fmt.Printf("%-16s const=%d frees=%d ('bad constant')\n", op, constIdx, numFree)
			return offset + 3
		}
		fmt.Printf("%-16s const=%d frees=%d\n", op, constIdx, numFree)
		return offset + 3

	case OpIterInit:
		fmt.Printf("%s\n", op)
		return offset + 1

	case OpIterNext:
		operands, ok := disassemblerOperands(c, offset+1, 2)
		if !ok {
			fmt.Printf("%-16s truncated\n", op)
			return len(c.Code)
		}
		target := int(operands[0]) | int(operands[1])<<8
		fmt.Printf("%-16s %4d\n", op, target)
		return offset + 3

	case OpNop, OpPushNone, OpPushTrue, OpPushFalse, OpPop,
		OpAdd, OpAnd, OpOr, OpSub, OpMul, OpDiv, OpMod, OpNegate,
		OpEq, OpNeq, OpLt, OpLte, OpGt, OpGte, OpIndex,
		OpReturn, OpHalt:
		fmt.Printf("%s\n", op)
		return offset + 1

	default:
		fmt.Printf("Unknown opcode %d\n", op)
		return offset + 1
	}
}
