package parser

import "plain/pkg/token"

type Lexer struct {
	input        string
	position     int  // current position in input (points to current char)
	readPosition int  // current reading position in input (after current char)
	ch           byte // current char under examination
	line         int  // current line number
}

func NewLexer(input string) *Lexer {
	l := &Lexer{input: input, line: 1}
	l.readChar()
	return l
}

func (l *Lexer) NextToken() token.Token {
	var tok token.Token

	l.skipWhitespace()

	tok.Line = l.line

	switch l.ch {
	case '\'':
		l.skipComment()
		return l.NextToken()
	case 0:
		if l.position < len(l.input) {
			tok = token.Token{Type: token.ILLEGAL, Literal: string(l.ch), Line: l.line}
		} else {
			tok.Literal = ""
			tok.Type = token.EOF
		}
	case '*':
		tok = token.Token{Type: token.ASTERISK, Literal: string(l.ch), Line: l.line}
	case ',':
		tok = token.Token{Type: token.COMMA, Literal: string(l.ch), Line: l.line}
	case '=':
		if l.peekChar() == '=' {
			ch := l.ch
			l.readChar()
			tok = token.Token{Type: token.EQ, Literal: string(ch) + string(l.ch), Line: l.line}
		} else {
			tok = token.Token{Type: token.ASSIGN, Literal: string(l.ch), Line: l.line}
		}
	case '>':
		if l.peekChar() == '=' {
			ch := l.ch
			l.readChar()
			tok = token.Token{Type: token.GTE, Literal: string(ch) + string(l.ch), Line: l.line}
		} else {
			tok = token.Token{Type: token.GT, Literal: string(l.ch), Line: l.line}
		}
	case '[':
		tok = token.Token{Type: token.LBRACKET, Literal: string(l.ch), Line: l.line}
	case '(':
		tok = token.Token{Type: token.LPAREN, Literal: string(l.ch), Line: l.line}
	case '<':
		if l.peekChar() == '=' {
			ch := l.ch
			l.readChar()
			tok = token.Token{Type: token.LTE, Literal: string(ch) + string(l.ch), Line: l.line}
		} else {
			tok = token.Token{Type: token.LT, Literal: string(l.ch), Line: l.line}
		}
	case '-':
		tok = token.Token{Type: token.MINUS, Literal: string(l.ch), Line: l.line}
	case '!':
		if l.peekChar() == '=' {
			ch := l.ch
			l.readChar()
			tok = token.Token{Type: token.NOTEQ, Literal: string(ch) + string(l.ch), Line: l.line}
		} else {
			tok = token.Token{Type: token.ILLEGAL, Literal: string(l.ch), Line: l.line}
		}
	case '.':
		tok = token.Token{Type: token.PERIOD, Literal: string(l.ch), Line: l.line}
	case '+':
		tok = token.Token{Type: token.PLUS, Literal: string(l.ch), Line: l.line}
	case ']':
		tok = token.Token{Type: token.RBRACKET, Literal: string(l.ch), Line: l.line}
	case ')':
		tok = token.Token{Type: token.RPAREN, Literal: string(l.ch), Line: l.line}
	case '/':
		tok = token.Token{Type: token.SLASH, Literal: string(l.ch), Line: l.line}
	case '"':
		literal, terminated := l.readString()
		tokType := token.TokenType(token.STRING)
		if !terminated {
			tokType = token.ILLEGAL
		}
		tok = token.Token{Type: tokType, Literal: literal, Line: l.line}
	default:
		if isLetter(l.ch) {
			tok.Literal = l.readIdentifier()
			tok.Type = token.LookupIdent(tok.Literal)
			return tok
		} else if isDigit(l.ch) {
			tok.Literal = l.readNumber()
			tok.Type = token.NUMBER
			return tok
		} else {
			tok = token.Token{Type: token.ILLEGAL, Literal: string(l.ch), Line: l.line}
		}
	}

	l.readChar()
	return tok
}

func isDigit(ch byte) bool {
	return '0' <= ch && ch <= '9'
}

func isLetter(ch byte) bool {
	return 'a' <= ch && ch <= 'z' || 'A' <= ch && ch <= 'Z' || ch == '_'
}

func (l *Lexer) peekChar() byte {
	if l.readPosition >= len(l.input) {
		return 0
	}
	return l.input[l.readPosition]
}

func (l *Lexer) readChar() {
	if l.readPosition >= len(l.input) {
		l.ch = 0 // ASCII NUL / EOF
	} else {
		l.ch = l.input[l.readPosition]
	}
	l.position = l.readPosition
	l.readPosition++
}

func (l *Lexer) readIdentifier() string {
	position := l.position
	for isLetter(l.ch) || isDigit(l.ch) {
		l.readChar()
	}
	return l.input[position:l.position]
}

func (l *Lexer) readNumber() string {
	position := l.position
	for isDigit(l.ch) {
		l.readChar()
	}
	if l.ch == '.' && isDigit(l.peekChar()) {
		l.readChar()
		for isDigit(l.ch) {
			l.readChar()
		}
	}
	return l.input[position:l.position]
}

func (l *Lexer) readString() (string, bool) {
	position := l.position + 1
	for {
		l.readChar()
		if l.ch == '"' || l.ch == 0 {
			break
		}
	}
	return l.input[position:l.position], l.ch == '"'
}

func (l *Lexer) skipComment() {
	for l.ch != '\n' && l.ch != 0 {
		l.readChar()
	}
}

func (l *Lexer) skipWhitespace() {
	for {
		switch l.ch {
		case ' ', '\t', '\r', '\n':
			if l.ch == '\n' {
				l.line++
			}
			l.readChar()
		case '\\':
			if !l.skipLineContinuation() {
				return
			}
		default:
			return
		}
	}
}

func (l *Lexer) skipLineContinuation() bool {
	position := l.readPosition
	for position < len(l.input) && (l.input[position] == ' ' || l.input[position] == '\t') {
		position++
	}
	if position >= len(l.input) || (l.input[position] != '\n' && l.input[position] != '\r') {
		return false
	}

	for l.position < position {
		l.readChar()
	}
	if l.ch == '\r' {
		l.readChar()
		if l.ch == '\n' {
			l.readChar()
		}
	} else {
		l.readChar()
	}
	l.line++
	return true
}
