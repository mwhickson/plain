package parser_test

import (
	"plain/pkg/parser"
	"plain/pkg/token"
	"testing"
)

func TestLexerBasic(t *testing.T) {
	input := `Var total As Numeric = 10 + 20`

	tests := []struct {
		expectedType    token.TokenType
		expectedLiteral string
	}{
		{token.VAR, "Var"},
		{token.IDENT, "total"},
		{token.AS, "As"},
		{token.NUMERIC, "Numeric"},
		{token.ASSIGN, "="},
		{token.NUMBER, "10"},
		{token.PLUS, "+"},
		{token.NUMBER, "20"},
		{token.EOF, ""},
	}

	l := parser.NewLexer(input)

	for i, tt := range tests {
		tok := l.NextToken()

		if tok.Type != tt.expectedType {
			t.Fatalf("tests[%d] - tokentype wrong. expected=%q, got=%q",
				i, tt.expectedType, tok.Type)
		}

		if tok.Literal != tt.expectedLiteral {
			t.Fatalf("tests[%d] - literal wrong. expected=%q, got=%q",
				i, tt.expectedLiteral, tok.Literal)
		}
	}
}

func TestLexerDecimalAndPropertyAccessNumbers(t *testing.T) {
	l := parser.NewLexer("12.5 12.field")
	tests := []struct {
		expectedType    token.TokenType
		expectedLiteral string
	}{
		{token.NUMBER, "12.5"},
		{token.NUMBER, "12"},
		{token.PERIOD, "."},
		{token.IDENT, "field"},
		{token.EOF, ""},
	}
	for i, expected := range tests {
		got := l.NextToken()
		if got.Type != expected.expectedType || got.Literal != expected.expectedLiteral {
			t.Fatalf("token %d = (%q, %q), want (%q, %q)", i, got.Type, got.Literal, expected.expectedType, expected.expectedLiteral)
		}
	}
}

func TestLexerLineContinuation(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"LF", "first \\\n second"},
		{"CRLF", "first\\\r\nsecond"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := parser.NewLexer(tt.input)
			first := l.NextToken()
			second := l.NextToken()

			if first.Type != token.IDENT || first.Literal != "first" || first.Line != 1 {
				t.Fatalf("first token = %+v, want first identifier on line 1", first)
			}
			if second.Type != token.IDENT || second.Literal != "second" || second.Line != 2 {
				t.Fatalf("second token = %+v, want second identifier on line 2", second)
			}
			if tok := l.NextToken(); tok.Type != token.EOF {
				t.Fatalf("final token = %+v, want EOF", tok)
			}
		})
	}
}

func TestLexerKeywordsAreCaseInsensitive(t *testing.T) {
	tests := []struct {
		input string
		want  token.TokenType
	}{
		{"vAr", token.VAR},
		{"aS", token.AS},
		{"nUmErIc", token.NUMERIC},
		{"cOnSt", token.CONST},
		{"iF", token.IF},
		{"tHeN", token.THEN},
		{"eLsEiF", token.ELSEIF},
		{"eLsE", token.ELSE},
		{"eNd", token.END},
		{"wHiLe", token.WHILE},
		{"bReAk", token.BREAK},
		{"fOr", token.FOR},
		{"tO", token.TO},
		{"sTeP", token.STEP},
		{"sElEcT", token.SELECT},
		{"cAsE", token.CASE},
		{"fUnCtIoN", token.FUNCTION},
		{"rEtUrN", token.RETURN},
		{"sTrUcT", token.STRUCT},
		{"tRuE", token.TRUE},
		{"fAlSe", token.FALSE},
		{"nOnE", token.NONE},
		{"aNd", token.AND},
		{"oR", token.OR},
	}

	for _, tt := range tests {
		tok := parser.NewLexer(tt.input).NextToken()
		if tok.Type != tt.want || tok.Literal != tt.input {
			t.Errorf("NextToken(%q) = (%q, %q), want (%q, %q)", tt.input, tok.Type, tok.Literal, tt.want, tt.input)
		}
	}
}

func TestLexerOperatorsAndDelimiters(t *testing.T) {
	input := `= == != < <= > >= + - * / . , ( ) [ ]`
	tests := []struct {
		expectedType    token.TokenType
		expectedLiteral string
	}{
		{token.ASSIGN, "="},
		{token.EQ, "=="},
		{token.NOTEQ, "!="},
		{token.LT, "<"},
		{token.LTE, "<="},
		{token.GT, ">"},
		{token.GTE, ">="},
		{token.PLUS, "+"},
		{token.MINUS, "-"},
		{token.ASTERISK, "*"},
		{token.SLASH, "/"},
		{token.PERIOD, "."},
		{token.COMMA, ","},
		{token.LPAREN, "("},
		{token.RPAREN, ")"},
		{token.LBRACKET, "["},
		{token.RBRACKET, "]"},
		{token.EOF, ""},
	}

	l := parser.NewLexer(input)
	for i, expected := range tests {
		got := l.NextToken()
		if got.Type != expected.expectedType || got.Literal != expected.expectedLiteral {
			t.Fatalf("token %d = (%q, %q), want (%q, %q)", i, got.Type, got.Literal, expected.expectedType, expected.expectedLiteral)
		}
	}
}

func TestLexerSkipsSingleQuoteComments(t *testing.T) {
	input := "Var a As Numeric = 1 ' comment with = + - and 2\nVar b As Numeric = 2 ' trailing comment"
	tests := []struct {
		expectedType    token.TokenType
		expectedLiteral string
		expectedLine    int
	}{
		{token.VAR, "Var", 1},
		{token.IDENT, "a", 1},
		{token.AS, "As", 1},
		{token.NUMERIC, "Numeric", 1},
		{token.ASSIGN, "=", 1},
		{token.NUMBER, "1", 1},
		{token.VAR, "Var", 2},
		{token.IDENT, "b", 2},
		{token.AS, "As", 2},
		{token.NUMERIC, "Numeric", 2},
		{token.ASSIGN, "=", 2},
		{token.NUMBER, "2", 2},
		{token.EOF, "", 2},
	}

	l := parser.NewLexer(input)
	for i, expected := range tests {
		got := l.NextToken()
		if got.Type != expected.expectedType || got.Literal != expected.expectedLiteral || got.Line != expected.expectedLine {
			t.Fatalf("token %d = (%q, %q, line %d), want (%q, %q, line %d)",
				i, got.Type, got.Literal, got.Line, expected.expectedType, expected.expectedLiteral, expected.expectedLine)
		}
	}
}
