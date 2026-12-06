package token

import "strings"

type TokenType string

const (
	AND      = "AND"
	AS       = "AS"
	ASSIGN   = "="
	ASTERISK = "*"
	BREAK    = "BREAK"
	CASE     = "CASE"
	COMMA    = ","
	CONST    = "CONST"
	CONTINUE = "CONTINUE"
	ELSE     = "ELSE"
	ELSEIF   = "ELSEIF"
	END      = "END"
	EOF      = "EOF"
	EQ       = "=="
	FALSE    = "FALSE"
	FOR      = "FOR"
	FUNCTION = "FUNCTION"
	GT       = ">"
	GTE      = ">="
	IDENT    = "IDENT"
	IF       = "IF"
	ILLEGAL  = "ILLEGAL"
	IN       = "IN"
	LBRACKET = "["
	LPAREN   = "("
	LT       = "<"
	LTE      = "<="
	MINUS    = "-"
	NONE     = "NONE"
	NOTEQ    = "!="
	NUMBER   = "NUMBER"
	NUMERIC  = "NUMERIC"
	OR       = "OR"
	PERIOD   = "."
	PLUS     = "+"
	RBRACKET = "]"
	RETURN   = "RETURN"
	RPAREN   = ")"
	SELECT   = "SELECT"
	SLASH    = "/"
	STEP     = "STEP"
	STRING   = "STRING"
	STRUCT   = "STRUCT"
	THEN     = "THEN"
	TO       = "TO"
	TRUE     = "TRUE"
	VAR      = "VAR"
	WHILE    = "WHILE"
)

var keywords = map[string]TokenType{
	"and":      AND,
	"as":       AS,
	"break":    BREAK,
	"case":     CASE,
	"const":    CONST,
	"continue": CONTINUE,
	"else":     ELSE,
	"elseif":   ELSEIF,
	"end":      END,
	"false":    FALSE,
	"for":      FOR,
	"function": FUNCTION,
	"if":       IF,
	"in":       IN,
	"none":     NONE,
	"numeric":  NUMERIC,
	"or":       OR,
	"return":   RETURN,
	"select":   SELECT,
	"step":     STEP,
	"struct":   STRUCT,
	"then":     THEN,
	"to":       TO,
	"true":     TRUE,
	"var":      VAR,
	"while":    WHILE,
}

func LookupIdent(ident string) TokenType {
	if tok, ok := keywords[strings.ToLower(ident)]; ok {
		return tok
	}
	return IDENT
}

func IsKeyword(tokenType TokenType) bool {
	for _, keywordType := range keywords {
		if tokenType == keywordType {
			return true
		}
	}
	return false
}

type Token struct {
	Type    TokenType
	Literal string
	Line    int
}
