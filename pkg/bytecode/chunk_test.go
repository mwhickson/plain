package bytecode_test

import (
	"plain/pkg/bytecode"
	"plain/pkg/value"
	"testing"
)

func TestChunkAddConstantDeduplicatesAndEnforcesByteIndexLimit(t *testing.T) {
	chunk := bytecode.NewChunk()
	first, err := chunk.AddConstant(value.NewString("shared"))
	if err != nil {
		t.Fatal(err)
	}
	again, err := chunk.AddConstant(value.NewString("shared"))
	if err != nil {
		t.Fatal(err)
	}
	if first != again || len(chunk.Constants) != 1 {
		t.Fatalf("duplicate string indices = (%d, %d), pool size = %d; want one shared entry", first, again, len(chunk.Constants))
	}

	for i := 1; i < 256; i++ {
		index, err := chunk.AddConstant(value.NewNumeric(float64(i)))
		if err != nil {
			t.Fatalf("adding constant %d failed: %v", i, err)
		}
		if int(index) != i {
			t.Fatalf("constant %d got index %d", i, index)
		}
	}
	if _, err := chunk.AddConstant(value.NewString("overflow")); err == nil {
		t.Fatal("constant pool accepted an index that cannot be represented in bytecode")
	}
}

func TestChunkRecordsSourceLinesPerByte(t *testing.T) {
	chunk := bytecode.NewChunk()
	chunk.SetLine(4)
	chunk.WriteOpcode(bytecode.OpPushConst)
	chunk.WriteByte(0)
	chunk.SetLine(5)
	chunk.WriteOpcode(bytecode.OpAdd)

	if len(chunk.Lines) != len(chunk.Code) {
		t.Fatalf("Lines length = %d, Code length = %d; want equal", len(chunk.Lines), len(chunk.Code))
	}
	if got := chunk.LineAt(0); got != 4 {
		t.Errorf("LineAt(0) = %d, want 4", got)
	}
	if got := chunk.LineAt(1); got != 4 {
		t.Errorf("LineAt(1) = %d, want 4 (operand shares opcode line)", got)
	}
	if got := chunk.LineAt(2); got != 5 {
		t.Errorf("LineAt(2) = %d, want 5", got)
	}
	if got := chunk.LineAt(-1); got != 0 {
		t.Errorf("LineAt(-1) = %d, want 0", got)
	}
	if got := chunk.LineAt(99); got != 0 {
		t.Errorf("LineAt(99) = %d, want 0", got)
	}
}
