package bytecode_test

import (
	"io"
	"os"
	"plain/pkg/bytecode"
	"plain/pkg/value"
	"strings"
	"testing"
)

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	oldStdout := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	defer func() {
		os.Stdout = oldStdout
		reader.Close()
	}()

	fn()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdout = oldStdout
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(output)
}

func TestOpcodeString(t *testing.T) {
	tests := []struct {
		op   bytecode.Opcode
		want string
	}{
		{bytecode.OpNop, "OP_NOP"},
		{bytecode.OpAdd, "OP_ADD"},
		{bytecode.OpBuildList, "OP_BUILD_LIST"},
		{bytecode.OpBuildStruct, "OP_BUILD_STRUCT"},
		{bytecode.OpCall, "OP_CALL"},
		{bytecode.OpClosure, "OP_CLOSURE"},
		{bytecode.OpDiv, "OP_DIV"},
		{bytecode.OpEq, "OP_EQ"},
		{bytecode.OpGetProperty, "OP_GET_PROPERTY"},
		{bytecode.OpGt, "OP_GT"},
		{bytecode.OpGte, "OP_GTE"},
		{bytecode.OpIndex, "OP_INDEX"},
		{bytecode.OpJump, "OP_JUMP"},
		{bytecode.OpJumpIfFalse, "OP_JUMP_IF_FALSE"},
		{bytecode.OpLoadFree, "OP_LOAD_FREE"},
		{bytecode.OpLoadLocal, "OP_LOAD_LOCAL"},
		{bytecode.OpLoadVar, "OP_LOAD_VAR"},
		{bytecode.OpLt, "OP_LT"},
		{bytecode.OpLte, "OP_LTE"},
		{bytecode.OpMod, "OP_MOD"},
		{bytecode.OpMul, "OP_MUL"},
		{bytecode.OpNegate, "OP_NEGATE"},
		{bytecode.OpNeq, "OP_NEQ"},
		{bytecode.OpPop, "OP_POP"},
		{bytecode.OpPushConst, "OP_PUSH_CONST"},
		{bytecode.OpPushFalse, "OP_PUSH_FALSE"},
		{bytecode.OpPushNone, "OP_PUSH_NONE"},
		{bytecode.OpPushTrue, "OP_PUSH_TRUE"},
		{bytecode.OpReturn, "OP_RETURN"},
		{bytecode.OpSetProperty, "OP_SET_PROPERTY"},
		{bytecode.OpStoreLocal, "OP_STORE_LOCAL"},
		{bytecode.OpStoreVar, "OP_STORE_VAR"},
		{bytecode.OpSub, "OP_SUB"},
		{bytecode.OpAnd, "OP_AND"},
		{bytecode.OpOr, "OP_OR"},
		{bytecode.OpHalt, "OP_HALT"},
		{bytecode.Opcode(200), "OP_UNKNOWN"},
	}
	for _, test := range tests {
		if got := test.op.String(); got != test.want {
			t.Errorf("Opcode(%d).String() = %q, want %q", test.op, got, test.want)
		}
	}
}

func TestDisassembleInstructionValidChunk(t *testing.T) {
	chunk := bytecode.NewChunk()
	if _, err := chunk.AddConstant(value.NewNumeric(7)); err != nil {
		t.Fatal(err)
	}
	chunk.WriteOpcode(bytecode.OpPushConst)
	chunk.WriteByte(0)
	chunk.WriteOpcode(bytecode.OpAdd)
	chunk.WriteOpcode(bytecode.OpJump)
	chunk.WriteByte(6)
	chunk.WriteByte(0)
	chunk.WriteOpcode(bytecode.OpHalt)

	tests := []struct {
		name     string
		offset   int
		wantNext int
		wantLine string
	}{
		{"push constant", 0, 2, "0000  OP_PUSH_CONST       0 ('7')"},
		{"add", 2, 3, "0002  OP_ADD"},
		{"jump", 3, 6, "0003  OP_JUMP             6"},
		{"halt", 6, 7, "0006  OP_HALT"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var next int
			output := captureStdout(t, func() {
				next = bytecode.DisassembleInstruction(chunk, test.offset)
			})
			if next != test.wantNext {
				t.Fatalf("next offset = %d, want %d", next, test.wantNext)
			}
			if !strings.Contains(output, test.wantLine) {
				t.Fatalf("output = %q, want it to contain %q", output, test.wantLine)
			}
		})
	}
}

func TestDisassembleInstructionTruncatedAndBadConstants(t *testing.T) {
	tests := []struct {
		name     string
		chunk    *bytecode.Chunk
		offset   int
		wantNext int
		want     string
	}{
		{
			name:     "missing jump operands",
			chunk:    &bytecode.Chunk{Code: []byte{byte(bytecode.OpJump)}},
			offset:   0,
			wantNext: 1,
			want:     "truncated",
		},
		{
			name:     "missing closure operand",
			chunk:    &bytecode.Chunk{Code: []byte{byte(bytecode.OpClosure), 0}},
			offset:   0,
			wantNext: 2,
			want:     "truncated",
		},
		{
			name:     "offset beyond code",
			chunk:    &bytecode.Chunk{Code: []byte{byte(bytecode.OpHalt)}},
			offset:   5,
			wantNext: 6,
			want:     "truncated",
		},
		{
			name: "constant index out of range",
			chunk: &bytecode.Chunk{
				Code:      []byte{byte(bytecode.OpPushConst), 3},
				Constants: []value.Value{value.NewNumeric(1)},
			},
			offset:   0,
			wantNext: 2,
			want:     "bad constant",
		},
		{
			name: "closure constant index out of range",
			chunk: &bytecode.Chunk{
				Code:      []byte{byte(bytecode.OpClosure), 9, 0},
				Constants: []value.Value{value.NewNumeric(1)},
			},
			offset:   0,
			wantNext: 3,
			want:     "bad constant",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var next int
			output := captureStdout(t, func() {
				next = bytecode.DisassembleInstruction(test.chunk, test.offset)
			})
			if next != test.wantNext {
				t.Fatalf("next offset = %d, want %d", next, test.wantNext)
			}
			if !strings.Contains(output, test.want) {
				t.Fatalf("output = %q, want it to contain %q", output, test.want)
			}
		})
	}
}

func TestDisassembleTerminatesOnTruncatedChunk(t *testing.T) {
	chunk := &bytecode.Chunk{Code: []byte{byte(bytecode.OpJump)}}
	output := captureStdout(t, func() {
		bytecode.Disassemble(chunk, "truncated")
	})
	for _, want := range []string{"=== truncated ===", "OP_JUMP", "truncated"} {
		if !strings.Contains(output, want) {
			t.Fatalf("output = %q, want it to contain %q", output, want)
		}
	}
}
