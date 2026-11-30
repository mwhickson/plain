package bytecode

import (
	"fmt"
	"plain/pkg/value"
)

// Chunk represents a contiguous block of compiled bytecode instructions and constants.
type Chunk struct {
	Code      []byte
	Constants []value.Value

	// Source is the original source text, when available. It lets the VM
	// include the failing source line in messages passed to error handlers.
	Source string

	// Lines records the source line for each byte of Code. Operands share the
	// line of the opcode they belong to, so a VM fault can report the exact
	// source statement that produced the instruction.
	Lines       []int
	currentLine int
}

func NewChunk() *Chunk {
	return &Chunk{
		Code:      make([]byte, 0),
		Constants: make([]value.Value, 0),
		Lines:     make([]int, 0),
	}
}

// SetLine sets the source line used by subsequent writes.
func (c *Chunk) SetLine(line int) {
	c.currentLine = line
}

// CurrentLine reports the source line currently used by writes.
func (c *Chunk) CurrentLine() int {
	return c.currentLine
}

// LineAt reports the source line recorded for a code offset, or 0 if unknown.
func (c *Chunk) LineAt(offset int) int {
	if c == nil || offset < 0 || offset >= len(c.Lines) {
		return 0
	}
	return c.Lines[offset]
}

// AddConstant adds a value to the constants pool and returns its 1-byte index.
func (c *Chunk) AddConstant(val value.Value) (byte, error) {
	for i, existing := range c.Constants {
		if sameConstant(existing, val) {
			return byte(i), nil
		}
	}
	if len(c.Constants) > 255 {
		return 0, fmt.Errorf("constant pool exceeds 256 entries")
	}
	c.Constants = append(c.Constants, val)
	return byte(len(c.Constants) - 1), nil
}

func sameConstant(a, b value.Value) bool {
	if a.Type != b.Type {
		return false
	}
	switch a.Type {
	case value.ValNone:
		return true
	case value.ValBoolean:
		return a.Bool == b.Bool
	case value.ValNumeric:
		return a.Num == b.Num
	case value.ValString:
		return a.Str == b.Str
	default:
		return false
	}
}

// WriteByte appends an instruction byte to the chunk.
func (c *Chunk) WriteByte(b byte) error {
	c.Code = append(c.Code, b)
	c.Lines = append(c.Lines, c.currentLine)
	return nil
}

// WriteOpcode appends an opcode byte to the chunk.
func (c *Chunk) WriteOpcode(op Opcode) {
	c.Code = append(c.Code, byte(op))
	c.Lines = append(c.Lines, c.currentLine)
}
