package parser

import "testing"

func FuzzParserHandlesArbitrarySource(f *testing.F) {
	for _, source := range []string{
		"",
		`Var value As Numeric = 1 + 2`,
		`If True Then
End If`,
		`"unterminated`,
		"PrintLine(1)\x00PrintLine(2)",
		`Function f(x As Numeric)
Return x
End Function`,
	} {
		f.Add(source)
	}

	f.Fuzz(func(t *testing.T, source string) {
		parser := NewParser(NewLexer(source))
		parser.ParseProgram()
	})
}
