package parser

import (
	"fmt"
	"plain/pkg/ast"
	"plain/pkg/diagnostics"
	"plain/pkg/token"
	"strconv"
)

// Precedence rankings for Pratt parsing
const (
	_ int = iota
	LOWEST
	LOGICALOR
	LOGICALAND
	EQUALS      // ==
	LESSGREATER // > or <
	SUM         // + or -
	PRODUCT     // * or /
	PREFIX      // -X or !X
	CALL        // myFunction(X), items[X], v.X
)

var precedences = map[token.TokenType]int{
	token.AND:      LOGICALAND,
	token.EQ:       EQUALS,
	token.NOTEQ:    EQUALS,
	token.OR:       LOGICALOR,
	token.LT:       LESSGREATER,
	token.LTE:      LESSGREATER,
	token.GT:       LESSGREATER,
	token.GTE:      LESSGREATER,
	token.PLUS:     SUM,
	token.MINUS:    SUM,
	token.SLASH:    PRODUCT,
	token.ASTERISK: PRODUCT,
	token.LPAREN:   CALL,
	token.LBRACKET: CALL,
	token.PERIOD:   CALL,
}

type (
	prefixParseFn func() ast.Expression
	infixParseFn  func(ast.Expression) ast.Expression
)

type Parser struct {
	l         *Lexer
	curToken  token.Token
	peekToken token.Token
	lastToken token.Token
	errors    []error

	prefixParseFns map[token.TokenType]prefixParseFn
	infixParseFns  map[token.TokenType]infixParseFn
	allowEquals    bool
}

func NewParser(l *Lexer) *Parser {
	p := &Parser{
		l:      l,
		errors: []error{},
	}

	// Read two tokens, so curToken and peekToken are both set
	p.nextToken()
	p.nextToken()

	// Register prefix parse functions
	p.prefixParseFns = make(map[token.TokenType]prefixParseFn)
	p.registerPrefix(token.FALSE, p.parseBooleanLiteral)
	p.registerPrefix(token.IDENT, p.parseIdentifier)
	p.registerPrefix(token.LBRACKET, p.parseListLiteral)
	p.registerPrefix(token.LPAREN, p.parseGroupedExpression)
	p.registerPrefix(token.MINUS, p.parsePrefixExpression)
	p.registerPrefix(token.NONE, p.parseNoneLiteral)
	p.registerPrefix(token.NUMBER, p.parseIntegerLiteral)
	p.registerPrefix(token.STRING, p.parseStringLiteral)
	p.registerPrefix(token.STRUCT, p.parseIdentifier)
	p.registerPrefix(token.TRUE, p.parseBooleanLiteral)

	// Register infix parse functions
	p.infixParseFns = make(map[token.TokenType]infixParseFn)
	p.registerInfix(token.ASTERISK, p.parseInfixExpression)
	p.registerInfix(token.AND, p.parseInfixExpression)
	p.registerInfix(token.ASSIGN, p.parseInfixExpression)
	p.registerInfix(token.EQ, p.parseInfixExpression)
	p.registerInfix(token.GT, p.parseInfixExpression)
	p.registerInfix(token.GTE, p.parseInfixExpression)
	p.registerInfix(token.LBRACKET, p.parseIndexExpression)
	p.registerInfix(token.LPAREN, p.parseCallExpression)
	p.registerInfix(token.LT, p.parseInfixExpression)
	p.registerInfix(token.LTE, p.parseInfixExpression)
	p.registerInfix(token.MINUS, p.parseInfixExpression)
	p.registerInfix(token.NOTEQ, p.parseInfixExpression)
	p.registerInfix(token.OR, p.parseInfixExpression)
	p.registerInfix(token.PERIOD, p.parsePropertyAccessExpression)
	p.registerInfix(token.PLUS, p.parseInfixExpression)
	p.registerInfix(token.SLASH, p.parseInfixExpression)

	return p
}

// Errors returns parser error messages. Messages are unchanged from previous
// releases; use ErrorList when source locations are needed.
func (p *Parser) Errors() []string {
	messages := make([]string, len(p.errors))
	for i, err := range p.errors {
		messages[i] = err.Error()
	}
	return messages
}

// ErrorList returns parser errors with source-line metadata attached.
func (p *Parser) ErrorList() []error {
	return append([]error(nil), p.errors...)
}

func (p *Parser) addError(line int, err error) {
	p.errors = append(p.errors, diagnostics.New(line, err))
}

func (p *Parser) ParseProgram() *ast.Program {
	program := &ast.Program{}
	program.Statements = []ast.Statement{}

	for p.curToken.Type != token.EOF {
		stmt := p.parseStatement()
		if stmt != nil {
			program.Statements = append(program.Statements, stmt)
		}
		p.nextToken()
	}

	return program
}

func (p *Parser) nextToken() {
	p.lastToken = p.curToken
	p.curToken = p.peekToken
	p.peekToken = p.l.NextToken()
}

// currentErrorLine falls back to the last real token when the parser has
// advanced onto EOF, so errors at end-of-file point at the failing statement.
func (p *Parser) currentErrorLine() int {
	if p.curToken.Type == token.EOF && p.lastToken.Line > 0 {
		return p.lastToken.Line
	}
	return p.curToken.Line
}

func (p *Parser) parseBlockStatement() []ast.Statement {
	var statements []ast.Statement
	p.nextToken() // Move past Then or Else

	for p.curToken.Type != token.EOF && p.curToken.Type != token.ELSE &&
		p.curToken.Type != token.ELSEIF && p.curToken.Type != token.CASE && p.curToken.Type != token.END {
		stmt := p.parseStatement()
		if stmt != nil {
			statements = append(statements, stmt)
		}
		p.nextToken()
	}

	return statements
}

func (p *Parser) parseBooleanLiteral() ast.Expression {
	return &ast.BooleanLiteral{Token: p.curToken, Value: p.curToken.Type == token.TRUE}
}

func (p *Parser) parseCallExpression(function ast.Expression) ast.Expression {
	exp := &ast.CallExpression{Token: p.curToken, Function: function}
	exp.Arguments = p.parseExpressionList(token.RPAREN, false)
	return exp
}

func (p *Parser) parseExpression(precedence int) ast.Expression {
	prefix := p.prefixParseFns[p.curToken.Type]
	if prefix == nil {
		p.noPrefixParseFnError(p.curToken.Type)
		return nil
	}
	leftExp := prefix()

	for !p.peekTokenIs(token.EOF) && precedence < p.peekPrecedence() {
		infix := p.infixParseFns[p.peekToken.Type]
		if infix == nil {
			return leftExp
		}

		p.nextToken()
		leftExp = infix(leftExp)
	}

	return leftExp
}

func (p *Parser) parseExpressionStatement() *ast.ExpressionStatement {
	stmt := &ast.ExpressionStatement{Token: p.curToken}
	stmt.Expression = p.parseExpression(LOWEST)

	if p.peekTokenIs(token.EOF) {
		p.nextToken()
	}

	return stmt
}

func (p *Parser) parseExpressionList(end token.TokenType, allowTrailingComma bool) []ast.Expression {
	var list []ast.Expression

	if p.peekTokenIs(end) {
		p.nextToken()
		return list
	}

	p.nextToken()
	list = append(list, p.parseExpression(LOWEST))

	for p.peekTokenIs(token.COMMA) {
		p.nextToken() // move to comma
		p.nextToken() // move past comma
		if allowTrailingComma && p.curToken.Type == end {
			return list
		}
		list = append(list, p.parseExpression(LOWEST))
	}

	if !p.expectPeek(end) {
		return nil
	}

	return list
}

func (p *Parser) parseForStatement() ast.Statement {
	forToken := p.curToken

	if !p.expectPeek(token.IDENT) {
		return nil
	}
	firstIdent := &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}

	if p.peekTokenIs(token.IN) || p.peekTokenIs(token.COMMA) {
		return p.parseForEachStatement(forToken, firstIdent)
	}

	stmt := &ast.ForStatement{Token: forToken, VarName: firstIdent}

	if !p.expectPeek(token.AS) {
		return nil
	}

	if !p.expectPeek(token.NUMERIC) {
		return nil
	}
	stmt.TypeName = p.curToken.Literal

	if !p.expectPeek(token.ASSIGN) {
		return nil
	}

	p.nextToken()
	stmt.Start = p.parseExpression(LOWEST)

	if !p.expectPeek(token.TO) {
		return nil
	}

	p.nextToken()
	stmt.End = p.parseExpression(LOWEST)

	// Check for optional Step
	if p.peekTokenIs(token.STEP) {
		p.nextToken() // move to STEP
		p.nextToken() // move past STEP
		stmt.Step = p.parseExpression(LOWEST)
	}

	// Parse loop body statements until End
	stmt.Body = p.parseLoopBlockStatement()

	if p.curToken.Type != token.END {
		p.peekError(token.END)
		return nil
	}

	if !p.expectPeek(token.FOR) {
		return nil
	}

	return stmt
}

func (p *Parser) parseForEachStatement(forToken token.Token, firstIdent *ast.Identifier) *ast.ForEachStatement {
	stmt := &ast.ForEachStatement{Token: forToken}

	if p.peekTokenIs(token.COMMA) {
		p.nextToken() // move to comma
		if !p.expectPeek(token.IDENT) {
			return nil
		}
		stmt.KeyName = firstIdent
		stmt.ValueName = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
	} else {
		stmt.ValueName = firstIdent
	}

	if !p.expectPeek(token.IN) {
		return nil
	}

	p.nextToken()
	stmt.Iterable = p.parseExpression(LOWEST)

	stmt.Body = p.parseLoopBlockStatement()
	if p.curToken.Type != token.END {
		p.peekError(token.END)
		return nil
	}
	if !p.expectPeek(token.FOR) {
		return nil
	}
	return stmt
}

func (p *Parser) parseLoopBlockStatement() []ast.Statement {
	var statements []ast.Statement
	p.nextToken() // Move from the loop header to its body.

	for p.curToken.Type != token.EOF && p.curToken.Type != token.END {
		stmt := p.parseStatement()
		if stmt != nil {
			statements = append(statements, stmt)
		}
		p.nextToken()
	}

	return statements
}

func (p *Parser) parseWhileStatement() *ast.WhileStatement {
	stmt := &ast.WhileStatement{Token: p.curToken}
	p.nextToken()
	stmt.Condition = p.parseCondition()
	stmt.Body = p.parseLoopBlockStatement()

	if p.curToken.Type != token.END {
		p.peekError(token.END)
		return nil
	}
	if !p.expectPeek(token.WHILE) {
		return nil
	}
	return stmt
}

func (p *Parser) parseFunctionStatement() *ast.FunctionStatement {
	stmt := &ast.FunctionStatement{Token: p.curToken}

	// Check for optional receiver: (v As Vector2D)
	if p.peekTokenIs(token.LPAREN) {
		p.nextToken() // move to LPAREN
		p.nextToken() // move to receiver identifier (e.g. 'v')

		ident := &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
		if !p.expectPeek(token.AS) {
			return nil
		}
		p.nextToken() // move to struct type name (e.g. 'Vector2D')
		typeName := p.curToken.Literal

		stmt.Receiver = &ast.StructMember{
			Token:    ident.Token,
			Name:     ident,
			TypeName: typeName,
		}

		if !p.expectPeek(token.RPAREN) {
			return nil
		}
	}

	// Expect and parse function name
	if !p.expectPeek(token.IDENT) {
		return nil
	}
	stmt.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	stmt.Parameters = p.parseFunctionParameters()

	// Optional Return Type: As TypeName
	if p.peekTokenIs(token.AS) {
		p.nextToken() // move to AS
		p.nextToken() // move to the type name
		stmt.ReturnType = p.curToken.Literal
	}

	// Parse function body statements until End Function
	stmt.Body = p.parseFunctionBlockStatement()

	if p.curToken.Type != token.END {
		p.peekError(token.END)
		return nil
	}

	if !p.expectPeek(token.FUNCTION) {
		return nil
	}

	return stmt
}

func (p *Parser) parseFunctionBlockStatement() []ast.Statement {
	var statements []ast.Statement
	p.nextToken() // Move past header / closing paren / return type

	for p.curToken.Type != token.EOF && p.curToken.Type != token.END {
		stmt := p.parseStatement()
		if stmt != nil {
			statements = append(statements, stmt)
		}
		p.nextToken()
	}

	return statements
}

func (p *Parser) parseFunctionParameters() []*ast.Parameter {
	var parameters []*ast.Parameter

	if p.peekTokenIs(token.RPAREN) {
		p.nextToken()
		return parameters
	}

	p.nextToken()

	ident := &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
	if !p.expectPeek(token.AS) {
		return nil
	}
	p.nextToken()
	typeName := p.curToken.Literal

	param := &ast.Parameter{Token: ident.Token, Name: ident, TypeName: typeName}
	parameters = append(parameters, param)

	for p.peekTokenIs(token.COMMA) {
		p.nextToken()
		p.nextToken()
		ident := &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
		if !p.expectPeek(token.AS) {
			return nil
		}
		p.nextToken()
		typeName := p.curToken.Literal
		param := &ast.Parameter{Token: ident.Token, Name: ident, TypeName: typeName}
		parameters = append(parameters, param)
	}

	if !p.expectPeek(token.RPAREN) {
		return nil
	}

	return parameters
}

func (p *Parser) parseGroupedExpression() ast.Expression {
	p.nextToken() // consume '('

	exp := p.parseExpression(LOWEST)

	if !p.expectPeek(token.RPAREN) {
		return nil
	}

	return exp
}

func (p *Parser) parseIfStatement() *ast.IfStatement {
	stmt := &ast.IfStatement{Token: p.curToken}

	// Parse the condition expression (e.g., total == 30)
	p.nextToken()
	stmt.Condition = p.parseCondition()

	if !p.expectPeek(token.THEN) {
		return nil
	}

	// Parse the consequence body until Else or End
	stmt.Consequence = p.parseBlockStatement()

	for p.curToken.Type == token.ELSEIF {
		p.nextToken()
		condition := p.parseCondition()
		if !p.expectPeek(token.THEN) {
			return nil
		}
		consequence := p.parseBlockStatement()
		stmt.ElseIfs = append(stmt.ElseIfs, ast.ElseIfBranch{
			Condition:   condition,
			Consequence: consequence,
		})
	}

	if p.curToken.Type == token.ELSE {
		stmt.Alternative = p.parseBlockStatement()
	}

	// Must terminate with End
	if p.curToken.Type != token.END {
		p.peekError(token.END)
		return nil
	}

	// Followed by If (End If)
	if !p.expectPeek(token.IF) {
		return nil
	}

	return stmt
}

func (p *Parser) parseCondition() ast.Expression {
	p.allowEquals = true
	defer func() { p.allowEquals = false }()
	return p.parseExpression(LOWEST)
}

func (p *Parser) parseSelectStatement() *ast.SelectStatement {
	stmt := &ast.SelectStatement{Token: p.curToken}
	if !p.expectPeek(token.CASE) {
		return nil
	}

	p.nextToken()
	stmt.Value = p.parseExpression(LOWEST)
	if !p.peekTokenIs(token.CASE) {
		p.peekError(token.CASE)
		return nil
	}

	seenElse := false
	for p.curToken.Type == token.CASE || p.peekTokenIs(token.CASE) {
		if p.curToken.Type != token.CASE {
			p.nextToken() // move to CASE
		}
		p.nextToken() // move past CASE

		if p.curToken.Type == token.ELSE {
			if seenElse {
				p.addError(p.curToken.Line, fmt.Errorf("duplicate Case Else"))
				return nil
			}
			seenElse = true
			stmt.Alternative = p.parseBlockStatement()
			continue
		}
		if seenElse {
			p.addError(p.curToken.Line, fmt.Errorf("Case clause cannot follow Case Else"))
			return nil
		}

		clause := ast.CaseClause{}
		for {
			clause.Values = append(clause.Values, p.parseExpression(LOWEST))
			if !p.peekTokenIs(token.COMMA) {
				break
			}
			p.nextToken()
			p.nextToken()
		}
		clause.Body = p.parseBlockStatement()
		stmt.Cases = append(stmt.Cases, clause)
	}

	if p.curToken.Type != token.END {
		p.peekError(token.END)
		return nil
	}
	if !p.expectPeek(token.SELECT) {
		return nil
	}
	return stmt
}

func (p *Parser) parseIdentifier() ast.Expression {
	return &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
}

func (p *Parser) parseIndexExpression(left ast.Expression) ast.Expression {
	exp := &ast.IndexExpression{Token: p.curToken, Left: left}

	p.nextToken()
	exp.Index = p.parseExpression(LOWEST)

	if !p.expectPeek(token.RBRACKET) {
		return nil
	}

	return exp
}

func (p *Parser) parseInfixExpression(left ast.Expression) ast.Expression {
	operator := p.curToken.Literal
	if p.curToken.Type == token.AND {
		operator = "And"
	} else if p.curToken.Type == token.OR {
		operator = "Or"
	}
	expression := &ast.InfixExpression{
		Token:    p.curToken,
		Operator: operator,
		Left:     left,
	}

	precedence := p.curTokenPrecedence()
	p.nextToken()
	expression.Right = p.parseExpression(precedence)

	return expression
}

func (p *Parser) parseIntegerLiteral() ast.Expression {
	lit := &ast.IntegerLiteral{Token: p.curToken}
	val, err := strconv.ParseFloat(p.curToken.Literal, 64)
	if err != nil {
		p.addError(p.curToken.Line, fmt.Errorf("could not parse %q as number", p.curToken.Literal))
		return nil
	}
	lit.Value = val
	return lit
}

func (p *Parser) parseListLiteral() ast.Expression {
	array := &ast.ListLiteral{Token: p.curToken}
	array.Elements = p.parseExpressionList(token.RBRACKET, true)
	return array
}

func (p *Parser) parseNoneLiteral() ast.Expression {
	return &ast.NoneLiteral{Token: p.curToken}
}

func (p *Parser) parsePrefixExpression() ast.Expression {
	// Unary minus is desugared to (0 - operand), so no separate opcode is needed.
	operatorToken := p.curToken
	p.nextToken()

	operand := p.parseExpression(PREFIX)
	if operand == nil {
		return nil
	}

	return &ast.InfixExpression{
		Token:    operatorToken,
		Operator: "-",
		Left: &ast.IntegerLiteral{
			Token: token.Token{Type: token.NUMBER, Literal: "0", Line: operatorToken.Line},
			Value: 0,
		},
		Right: operand,
	}
}

func (p *Parser) parsePropertyAccessExpression(left ast.Expression) ast.Expression {
	exp := &ast.PropertyAccessExpression{Token: p.curToken, Left: left}

	if p.peekToken.Type != token.IDENT && !token.IsKeyword(p.peekToken.Type) {
		p.peekError(token.IDENT)
		return nil
	}
	p.nextToken()
	exp.Property = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}

	return exp
}

func (p *Parser) parseReturnStatement() *ast.ReturnStatement {
	stmt := &ast.ReturnStatement{Token: p.curToken}

	if p.peekTokenIs(token.END) || p.peekTokenIs(token.EOF) {
		return stmt // Return with no expression (implicitly returns None)
	}

	p.nextToken()
	stmt.ReturnValue = p.parseExpression(LOWEST)

	if p.peekTokenIs(token.EOF) {
		p.nextToken()
	}

	return stmt
}

func (p *Parser) parseStatement() ast.Statement {
	switch p.curToken.Type {
	case token.IF:
		return p.parseIfStatement()
	case token.SELECT:
		return p.parseSelectStatement()
	case token.FOR:
		return p.parseForStatement()
	case token.WHILE:
		return p.parseWhileStatement()
	case token.BREAK:
		return &ast.BreakStatement{Token: p.curToken}
	case token.CONTINUE:
		return &ast.ContinueStatement{Token: p.curToken}
	case token.FUNCTION:
		return p.parseFunctionStatement()
	case token.RETURN:
		return p.parseReturnStatement()
	case token.STRUCT:
		if p.peekTokenIs(token.IDENT) {
			return p.parseStructStatement()
		}
		return p.parseExpressionOrAssignment()
	case token.VAR, token.CONST:
		return p.parseVarStatement()
	default:
		return p.parseExpressionOrAssignment()
	}
}

func (p *Parser) parseExpressionOrAssignment() ast.Statement {
	exp := p.parseExpression(LOWEST)
	if p.peekTokenIs(token.ASSIGN) {
		stmt := &ast.AssignmentStatement{Token: p.curToken, Left: exp}
		p.nextToken()
		p.nextToken()
		stmt.Value = p.parseExpression(LOWEST)
		if p.peekTokenIs(token.EOF) {
			p.nextToken()
		}
		return stmt
	}
	return &ast.ExpressionStatement{Token: p.curToken, Expression: exp}
}

func (p *Parser) parseStringLiteral() ast.Expression {
	return &ast.StringLiteral{Token: p.curToken, Value: p.curToken.Literal}
}

func (p *Parser) parseStructMembers() []*ast.StructMember {
	var members []*ast.StructMember
	p.nextToken() // Move past Struct name

	for p.curToken.Type != token.EOF && p.curToken.Type != token.END {
		if p.curToken.Type == token.IDENT {
			ident := &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
			if !p.expectPeek(token.AS) {
				return nil
			}
			p.nextToken()
			typeName := p.curToken.Literal

			members = append(members, &ast.StructMember{
				Token:    ident.Token,
				Name:     ident,
				TypeName: typeName,
			})
		}
		p.nextToken()
	}

	return members
}

func (p *Parser) parseStructStatement() *ast.StructStatement {
	stmt := &ast.StructStatement{Token: p.curToken}

	if !p.expectPeek(token.IDENT) {
		return nil
	}
	stmt.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}

	// Parse members until END STRUCT
	stmt.Members = p.parseStructMembers()

	if p.curToken.Type != token.END {
		p.peekError(token.END)
		return nil
	}

	if !p.expectPeek(token.STRUCT) {
		return nil
	}

	return stmt
}

func (p *Parser) parseVarStatement() *ast.VarStatement {
	stmt := &ast.VarStatement{Token: p.curToken}

	if !p.expectPeek(token.IDENT) {
		return nil
	}

	stmt.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}

	// Optional As TypeName clause
	if p.peekTokenIs(token.AS) {
		p.nextToken() // move to AS
		p.nextToken() // move to TypeName
		stmt.TypeName = p.curToken.Literal
	}

	if !p.peekTokenIs(token.ASSIGN) {
		if stmt.Token.Type == token.VAR && stmt.TypeName != "" &&
			(p.peekTokenIs(token.EOF) || p.peekToken.Line > p.curToken.Line) {
			return stmt
		}
		if !p.expectPeek(token.ASSIGN) {
			return nil
		}
	} else {
		p.nextToken()
	}

	p.nextToken()

	stmt.Value = p.parseExpression(LOWEST)

	if p.peekTokenIs(token.EOF) {
		p.nextToken()
	}

	return stmt
}

// Helper methods
func (p *Parser) peekPrecedence() int {
	if p.allowEquals && p.peekToken.Type == token.ASSIGN {
		return EQUALS
	}
	if p, ok := precedences[p.peekToken.Type]; ok {
		return p
	}
	return LOWEST
}

func (p *Parser) curTokenPrecedence() int {
	if p.allowEquals && p.curToken.Type == token.ASSIGN {
		return EQUALS
	}
	if p, ok := precedences[p.curToken.Type]; ok {
		return p
	}
	return LOWEST
}

func (p *Parser) expectPeek(t token.TokenType) bool {
	if p.peekTokenIs(t) {
		p.nextToken()
		return true
	} else {
		p.peekError(t)
		return false
	}
}

func (p *Parser) peekError(t token.TokenType) {
	line := p.peekToken.Line
	if p.peekToken.Type == token.EOF {
		line = p.currentErrorLine()
	}
	p.addError(line, fmt.Errorf("expected next token to be %s, got %s instead", t, p.peekToken.Type))
}

func (p *Parser) peekTokenIs(t token.TokenType) bool {
	return p.peekToken.Type == t
}

func (p *Parser) noPrefixParseFnError(t token.TokenType) {
	p.addError(p.currentErrorLine(), fmt.Errorf("no prefix parse function for %s found", t))
}

func (p *Parser) registerInfix(tokenType token.TokenType, fn infixParseFn) {
	p.infixParseFns[tokenType] = fn
}

func (p *Parser) registerPrefix(tokenType token.TokenType, fn prefixParseFn) {
	p.prefixParseFns[tokenType] = fn
}
