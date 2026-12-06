package parser

import "testing"

func TestUnterminatedStringProducesParserError(t *testing.T) {
	parser := NewParser(NewLexer(`"unterminated`))
	parser.ParseProgram()

	if len(parser.Errors()) == 0 {
		t.Fatal("expected an unterminated string to produce a parser error")
	}
}
