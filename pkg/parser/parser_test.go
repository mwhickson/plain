package parser_test

import (
	"plain/pkg/ast"
	"plain/pkg/diagnostics"
	"plain/pkg/parser"
	"testing"
)

func TestVarStatement(t *testing.T) {
	input := `Var total As Numeric = 10 + 20`

	l := parser.NewLexer(input)
	p := parser.NewParser(l)
	program := p.ParseProgram()

	if len(p.Errors()) > 0 {
		for _, err := range p.Errors() {
			t.Errorf("parser error: %v", err)
		}
		t.Fatalf("parser had %d errors", len(p.Errors()))
	}

	if program == nil {
		t.Fatalf("ParseProgram() returned nil")
	}

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain 1 statements. got=%d", len(program.Statements))
	}

	stmt := program.Statements[0]
	if stmt.String() != "Var total As Numeric = (10 + 20)" {
		t.Errorf("stmt.String() wrong. got=%q", stmt.String())
	}
}

func TestPropertyAccessAllowsKeywordNames(t *testing.T) {
	p := parser.NewParser(parser.NewLexer(`Var result As Numeric = Math.Var([1, 2])`))
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}
	if len(program.Statements) != 1 {
		t.Fatalf("parsed %d statements, want 1", len(program.Statements))
	}
}

func TestConstStatement(t *testing.T) {
	input := `Const answer As Numeric = 42`

	p := parser.NewParser(parser.NewLexer(input))
	program := p.ParseProgram()

	if len(p.Errors()) > 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}
	if got := program.Statements[0].String(); got != "Const answer As Numeric = 42" {
		t.Errorf("statement string = %q, want %q", got, "Const answer As Numeric = 42")
	}
}

func TestVarStatementWithoutInitializer(t *testing.T) {
	input := "Var room As Room\nroom.Id = 100"

	p := parser.NewParser(parser.NewLexer(input))
	program := p.ParseProgram()

	if len(p.Errors()) > 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}
	if len(program.Statements) != 2 {
		t.Fatalf("statement count = %d, want 2", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.VarStatement)
	if !ok {
		t.Fatalf("first statement has type %T, want *ast.VarStatement", program.Statements[0])
	}
	if stmt.Value != nil {
		t.Fatalf("initializer = %v, want nil", stmt.Value)
	}
}

func TestListLiteralAllowsTrailingComma(t *testing.T) {
	p := parser.NewParser(parser.NewLexer(`[1, 2,]`))
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement has type %T, want *ast.ExpressionStatement", program.Statements[0])
	}
	list, ok := stmt.Expression.(*ast.ListLiteral)
	if !ok {
		t.Fatalf("expression has type %T, want *ast.ListLiteral", stmt.Expression)
	}
	if len(list.Elements) != 2 {
		t.Fatalf("list has %d elements, want 2", len(list.Elements))
	}
}

func TestCallArgumentsStillRejectTrailingComma(t *testing.T) {
	p := parser.NewParser(parser.NewLexer(`PrintLine("value",)`))
	p.ParseProgram()
	if len(p.Errors()) == 0 {
		t.Fatal("expected parser error for trailing comma in call arguments")
	}
}

func TestUnaryMinusParsesAsSubtractionFromZero(t *testing.T) {
	p := parser.NewParser(parser.NewLexer(`Var n As Numeric = -1`))
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}

	stmt, ok := program.Statements[0].(*ast.VarStatement)
	if !ok {
		t.Fatalf("statement has type %T, want *ast.VarStatement", program.Statements[0])
	}
	if stmt.Value == nil {
		t.Fatal("unary minus initializer parsed as nil")
	}
	if got := stmt.Value.String(); got != "(0 - 1)" {
		t.Fatalf("initializer = %q, want %q", got, "(0 - 1)")
	}

	infix, ok := stmt.Value.(*ast.InfixExpression)
	if !ok {
		t.Fatalf("initializer has type %T, want *ast.InfixExpression", stmt.Value)
	}
	zero, ok := infix.Left.(*ast.IntegerLiteral)
	if !ok {
		t.Fatalf("left operand has type %T, want *ast.IntegerLiteral", infix.Left)
	}
	if zero.Value != 0 || zero.Literal != "0" {
		t.Fatalf("left operand = (%v, %q), want (0, \"0\")", zero.Value, zero.Literal)
	}
}

func TestUnaryMinusPrecedence(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{`-2 * 3`, `((0 - 2) * 3)`},
		{`-(2 + 3)`, `(0 - (2 + 3))`},
		{`10 - -2`, `(10 - (0 - 2))`},
	}

	for _, tt := range tests {
		p := parser.NewParser(parser.NewLexer(tt.input))
		program := p.ParseProgram()
		if len(p.Errors()) > 0 {
			t.Fatalf("parser errors for %q: %v", tt.input, p.Errors())
		}
		if len(program.Statements) != 1 {
			t.Fatalf("%q produced %d statements, want 1", tt.input, len(program.Statements))
		}
		if got := program.Statements[0].String(); got != tt.want {
			t.Errorf("%q parsed as %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestUnaryMinusWithoutOperandReportsParserError(t *testing.T) {
	p := parser.NewParser(parser.NewLexer(`Var n As Numeric = -`))
	p.ParseProgram()
	if len(p.Errors()) == 0 {
		t.Fatal("expected parser error for unary minus without an operand")
	}
}

func TestWhileLoopWithBreakParses(t *testing.T) {
	input := `
While count < 3
	count = count + 1
	If count == 2 Then
		Break
	End If
End While
`

	p := parser.NewParser(parser.NewLexer(input))
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}
	if len(program.Statements) != 1 {
		t.Fatalf("statement count = %d, want 1", len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.WhileStatement)
	if !ok {
		t.Fatalf("statement has type %T, want *ast.WhileStatement", program.Statements[0])
	}
	if got := stmt.Condition.String(); got != "(count < 3)" {
		t.Errorf("condition = %q, want %q", got, "(count < 3)")
	}
	if len(stmt.Body) != 2 {
		t.Fatalf("body has %d statements, want 2", len(stmt.Body))
	}
	ifStmt, ok := stmt.Body[1].(*ast.IfStatement)
	if !ok {
		t.Fatalf("second body statement has type %T, want *ast.IfStatement", stmt.Body[1])
	}
	if len(ifStmt.Consequence) != 1 {
		t.Fatalf("consequence has %d statements, want 1", len(ifStmt.Consequence))
	}
	if _, ok := ifStmt.Consequence[0].(*ast.BreakStatement); !ok {
		t.Fatalf("consequence statement has type %T, want *ast.BreakStatement", ifStmt.Consequence[0])
	}
}

func TestSelectCaseWithCaseElseParses(t *testing.T) {
	input := `
Select Case value
Case 1, 2
	PrintLine("small")
Case Else
	PrintLine("other")
End Select
`

	p := parser.NewParser(parser.NewLexer(input))
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}
	if len(program.Statements) != 1 {
		t.Fatalf("statement count = %d, want 1", len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.SelectStatement)
	if !ok {
		t.Fatalf("statement has type %T, want *ast.SelectStatement", program.Statements[0])
	}
	if got := stmt.Value.String(); got != "value" {
		t.Errorf("selector = %q, want %q", got, "value")
	}
	if len(stmt.Cases) != 1 {
		t.Fatalf("case count = %d, want 1", len(stmt.Cases))
	}
	values := stmt.Cases[0].Values
	if len(values) != 2 || values[0].String() != "1" || values[1].String() != "2" {
		t.Fatalf("case values = %v, want [1 2]", values)
	}
	if len(stmt.Alternative) != 1 {
		t.Fatalf("Case Else body has %d statements, want 1", len(stmt.Alternative))
	}
	if _, ok := stmt.Alternative[0].(*ast.ExpressionStatement); !ok {
		t.Fatalf("Case Else statement has type %T, want *ast.ExpressionStatement", stmt.Alternative[0])
	}
}

func TestReceiverFunctionDeclarationParses(t *testing.T) {
	input := `
Function (v As Vector2D) Scale(factor As Numeric)
	v.X = v.X * factor
End Function
`

	p := parser.NewParser(parser.NewLexer(input))
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}

	stmt, ok := program.Statements[0].(*ast.FunctionStatement)
	if !ok {
		t.Fatalf("statement has type %T, want *ast.FunctionStatement", program.Statements[0])
	}
	if stmt.Receiver == nil {
		t.Fatal("receiver is nil, want (v As Vector2D)")
	}
	if got := stmt.Receiver.Name.Value; got != "v" {
		t.Errorf("receiver name = %q, want %q", got, "v")
	}
	if got := stmt.Receiver.TypeName; got != "Vector2D" {
		t.Errorf("receiver type = %q, want %q", got, "Vector2D")
	}
	if got := stmt.Name.Value; got != "Scale" {
		t.Errorf("function name = %q, want %q", got, "Scale")
	}
	if len(stmt.Parameters) != 1 {
		t.Fatalf("parameter count = %d, want 1", len(stmt.Parameters))
	}
	if got := stmt.Parameters[0].Name.Value; got != "factor" {
		t.Errorf("parameter name = %q, want %q", got, "factor")
	}
	if got := stmt.Parameters[0].TypeName; got != "Numeric" {
		t.Errorf("parameter type = %q, want %q", got, "Numeric")
	}
}

func TestStructDeclarationParses(t *testing.T) {
	input := `
Struct Vector2D
	X As Numeric
	Y As Numeric
End Struct
`

	p := parser.NewParser(parser.NewLexer(input))
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}

	stmt, ok := program.Statements[0].(*ast.StructStatement)
	if !ok {
		t.Fatalf("statement has type %T, want *ast.StructStatement", program.Statements[0])
	}
	if got := stmt.Name.Value; got != "Vector2D" {
		t.Errorf("struct name = %q, want %q", got, "Vector2D")
	}
	if len(stmt.Members) != 2 {
		t.Fatalf("member count = %d, want 2", len(stmt.Members))
	}
	for i, wantName := range []string{"X", "Y"} {
		if got := stmt.Members[i].Name.Value; got != wantName {
			t.Errorf("member %d name = %q, want %q", i, got, wantName)
		}
		if got := stmt.Members[i].TypeName; got != "Numeric" {
			t.Errorf("member %d type = %q, want %q", i, got, "Numeric")
		}
	}
}

func TestParserErrorCarriesSourceLineWithoutChangingMessage(t *testing.T) {
	source := "Var x As Numeric = 1\nVar y As\n"
	p := parser.NewParser(parser.NewLexer(source))
	p.ParseProgram()

	errs := p.ErrorList()
	if len(errs) == 0 {
		t.Fatal("expected a parser error")
	}
	if got := diagnostics.Line(errs[0]); got != 2 {
		t.Fatalf("diagnostics.Line(err) = %d, want 2", got)
	}
	if got := errs[0].Error(); got != "expected next token to be =, got EOF instead" {
		t.Fatalf("error message = %q, want the original message", got)
	}
	if got := p.Errors()[0]; got != errs[0].Error() {
		t.Fatalf("Errors()[0] = %q, want %q", got, errs[0].Error())
	}
}
