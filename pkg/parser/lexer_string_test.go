package parser

import "testing"

func TestUnterminatedStringProducesParserError(t *testing.T) {
	parser := NewParser(NewLexer(`"unterminated`))
	parser.ParseProgram()

	if len(parser.Errors()) == 0 {
		t.Fatal("expected an unterminated string to produce a parser error")
	}
}

func TestEmbeddedNULProducesParserError(t *testing.T) {
	parser := NewParser(NewLexer("PrintLine(1)\x00PrintLine(2)"))
	parser.ParseProgram()

	if len(parser.Errors()) == 0 {
		t.Fatal("expected an embedded NUL to produce a parser error")
	}
}
