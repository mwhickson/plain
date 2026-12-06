package modules

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"

	"plain/pkg/value"
)

const xmlMaxDepth = 1024

type xmlNodeKind byte

const (
	xmlDocumentNode xmlNodeKind = iota
	xmlElementNode
	xmlTextNode
	xmlCommentNode
	xmlProcInstNode
)

type XMLNode struct {
	kind     xmlNodeKind
	name     xml.Name
	attrs    []xml.Attr
	text     string
	children []*XMLNode
}

type xmlQueryStep struct {
	descendant bool
	selector   string
	predicate  xmlPredicate
}

type xmlPredicate struct {
	index       int
	hasIndex    bool
	attrName    xmlNameTest
	attrValue   string
	hasAttrTest bool
}

type xmlNameTest struct {
	local string
	space string
	any   bool
}

func GetXMLModule() value.Value {
	return value.Value{
		Type: value.ValStruct,
		Obj: map[string]value.Value{
			"Decode":    {Type: value.ValBuiltin, Obj: value.BuiltinFunction(xmlParse)},
			"Parse":     {Type: value.ValBuiltin, Obj: value.BuiltinFunction(xmlParse)},
			"Query":     {Type: value.ValBuiltin, Obj: value.BuiltinFunction(xmlQuery)},
			"Select":    {Type: value.ValBuiltin, Obj: value.BuiltinFunction(xmlQuery)},
			"Serialize": {Type: value.ValBuiltin, Obj: value.BuiltinFunction(xmlSerialize)},
			"ToString":  {Type: value.ValBuiltin, Obj: value.BuiltinFunction(xmlSerialize)},
		},
	}
}

func xmlParse(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("XML.Parse() requires (String text)")
	}

	decoder := xml.NewDecoder(strings.NewReader(args[0].Str))
	decoder.Strict = true
	document := &XMLNode{kind: xmlDocumentNode}
	stack := []*XMLNode{document}
	rootElements := 0

	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return value.NewNone(), fmt.Errorf("XML.Parse() failed: %w", err)
		}
		switch token := token.(type) {
		case xml.StartElement:
			if len(stack) > xmlMaxDepth {
				return value.NewNone(), fmt.Errorf("XML.Parse() failed: maximum element depth of %d exceeded", xmlMaxDepth)
			}
			if len(stack) == 1 {
				rootElements++
				if rootElements > 1 {
					return value.NewNone(), fmt.Errorf("XML.Parse() failed: document has more than one root element")
				}
			}
			node := &XMLNode{
				kind:  xmlElementNode,
				name:  token.Name,
				attrs: append([]xml.Attr(nil), token.Attr...),
			}
			stack[len(stack)-1].appendChild(node)
			stack = append(stack, node)
		case xml.EndElement:
			if len(stack) == 1 || stack[len(stack)-1].name != token.Name {
				return value.NewNone(), fmt.Errorf("XML.Parse() failed: unexpected closing element %q", token.Name.Local)
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			text := string(token)
			if len(stack) == 1 && strings.TrimSpace(text) != "" {
				return value.NewNone(), fmt.Errorf("XML.Parse() failed: character data outside the root element")
			}
			stack[len(stack)-1].appendText(text)
		case xml.Comment:
			stack[len(stack)-1].appendChild(&XMLNode{kind: xmlCommentNode, text: string(token)})
		case xml.ProcInst:
			if strings.EqualFold(token.Target, "xml") && (rootElements != 0 || len(stack) != 1) {
				return value.NewNone(), fmt.Errorf("XML.Parse() failed: XML declaration must precede the root element")
			}
			stack[len(stack)-1].appendChild(&XMLNode{
				kind: xmlProcInstNode,
				name: xml.Name{Local: token.Target},
				text: string(token.Inst),
			})
		case xml.Directive:
			return value.NewNone(), fmt.Errorf("XML.Parse() failed: directives and DTDs are not supported")
		}
	}
	if len(stack) != 1 {
		return value.NewNone(), fmt.Errorf("XML.Parse() failed: unclosed element %q", stack[len(stack)-1].name.Local)
	}
	if rootElements != 1 {
		return value.NewNone(), fmt.Errorf("XML.Parse() failed: document must contain exactly one root element")
	}
	return value.Value{Type: value.ValXMLNode, Obj: document}, nil
}

func (n *XMLNode) appendChild(child *XMLNode) {
	n.children = append(n.children, child)
}

func (n *XMLNode) appendText(text string) {
	if text == "" {
		return
	}
	if count := len(n.children); count > 0 && n.children[count-1].kind == xmlTextNode {
		n.children[count-1].text += text
		return
	}
	n.appendChild(&XMLNode{kind: xmlTextNode, text: text})
}

func xmlQuery(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValXMLNode || args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("XML.Query() requires (XMLNode, String expression)")
	}
	node, ok := args[0].Obj.(*XMLNode)
	if !ok || node == nil {
		return value.NewNone(), fmt.Errorf("XML.Query() received a malformed XMLNode")
	}
	steps, err := parseXMLQuery(args[1].Str)
	if err != nil {
		return value.NewNone(), fmt.Errorf("XML.Query() invalid expression: %w", err)
	}
	current := []value.Value{args[0]}
	for _, step := range steps {
		current = applyXMLQueryStep(current, step)
		if len(current) == 0 {
			return value.NewNone(), nil
		}
	}
	if len(current) == 1 {
		return current[0], nil
	}
	return value.Value{Type: value.ValList, Obj: current}, nil
}

func parseXMLQuery(expression string) ([]xmlQueryStep, error) {
	expression = strings.TrimSpace(expression)
	if expression == "" {
		return nil, fmt.Errorf("expression must not be empty")
	}
	if expression == "." {
		return nil, nil
	}

	var steps []xmlQueryStep
	i := 0
	descendant := false
	if strings.HasPrefix(expression, ".") {
		i++
		if i < len(expression) && expression[i] != '/' {
			return nil, fmt.Errorf("expected '/' after '.'")
		}
	}
	if i < len(expression) && expression[i] == '/' {
		i++
		if i < len(expression) && expression[i] == '/' {
			descendant = true
			i++
		}
	}

	for i < len(expression) {
		start := i
		bracketDepth, braceDepth := 0, 0
		var quote byte
		for i < len(expression) {
			ch := expression[i]
			if quote != 0 {
				if ch == quote {
					quote = 0
				}
				i++
				continue
			}
			switch ch {
			case '\'', '"':
				if bracketDepth > 0 {
					quote = ch
				}
			case '[':
				bracketDepth++
			case ']':
				bracketDepth--
				if bracketDepth < 0 {
					return nil, fmt.Errorf("unmatched ']'")
				}
			case '{':
				braceDepth++
			case '}':
				braceDepth--
				if braceDepth < 0 {
					return nil, fmt.Errorf("unmatched '}'")
				}
			case '/':
				if bracketDepth == 0 && braceDepth == 0 {
					goto stepEnd
				}
			}
			i++
		}
	stepEnd:
		if bracketDepth != 0 || braceDepth != 0 || quote != 0 {
			return nil, fmt.Errorf("unclosed predicate or qualified name")
		}
		raw := strings.TrimSpace(expression[start:i])
		if raw == "" {
			return nil, fmt.Errorf("empty path step")
		}
		step, err := parseXMLQueryStep(raw)
		if err != nil {
			return nil, err
		}
		step.descendant = descendant
		steps = append(steps, step)
		if i == len(expression) {
			break
		}
		i++
		if i < len(expression) && expression[i] == '/' {
			descendant = true
			i++
			if i < len(expression) && expression[i] == '/' {
				return nil, fmt.Errorf("more than two consecutive slashes")
			}
		} else {
			descendant = false
		}
		if i == len(expression) {
			return nil, fmt.Errorf("path must not end with '/'")
		}
	}
	if len(steps) == 0 {
		return nil, fmt.Errorf("expression must contain a path step")
	}
	return steps, nil
}

func parseXMLQueryStep(raw string) (xmlQueryStep, error) {
	step := xmlQueryStep{}
	open := strings.IndexByte(raw, '[')
	if open >= 0 {
		if !strings.HasSuffix(raw, "]") || strings.Contains(raw[open+1:len(raw)-1], "[") {
			return step, fmt.Errorf("invalid predicate in %q", raw)
		}
		predicateText := strings.TrimSpace(raw[open+1 : len(raw)-1])
		raw = strings.TrimSpace(raw[:open])
		if predicateText == "" {
			return step, fmt.Errorf("empty predicate")
		}
		if index, err := strconv.Atoi(predicateText); err == nil {
			if index < 1 {
				return step, fmt.Errorf("predicate index must be greater than zero")
			}
			step.predicate.index, step.predicate.hasIndex = index, true
		} else {
			predicate, err := parseXMLAttributePredicate(predicateText)
			if err != nil {
				return step, err
			}
			step.predicate = predicate
		}
	}
	if raw == "" {
		return step, fmt.Errorf("path step must not be empty")
	}
	switch {
	case raw == ".":
		step.selector = raw
	case raw == "text()":
		step.selector = raw
	case strings.HasPrefix(raw, "@"):
		if _, err := parseXMLNameTest(raw[1:]); err != nil {
			return step, err
		}
		step.selector = raw
	default:
		if _, err := parseXMLNameTest(raw); err != nil {
			return step, err
		}
		step.selector = raw
	}
	return step, nil
}

func parseXMLAttributePredicate(text string) (xmlPredicate, error) {
	if !strings.HasPrefix(text, "@") {
		return xmlPredicate{}, fmt.Errorf("only numeric and attribute-equality predicates are supported")
	}
	equal := strings.IndexByte(text, '=')
	if equal < 2 || equal == len(text)-1 {
		return xmlPredicate{}, fmt.Errorf("attribute predicate must use @name='value'")
	}
	name, literal := strings.TrimSpace(text[1:equal]), strings.TrimSpace(text[equal+1:])
	if len(literal) < 2 || (literal[0] != '\'' && literal[0] != '"') || literal[len(literal)-1] != literal[0] {
		return xmlPredicate{}, fmt.Errorf("attribute predicate value must be quoted")
	}
	nameTest, err := parseXMLNameTest(name)
	if err != nil {
		return xmlPredicate{}, err
	}
	return xmlPredicate{
		attrName:    nameTest,
		attrValue:   literal[1 : len(literal)-1],
		hasAttrTest: true,
	}, nil
}

func parseXMLNameTest(name string) (xmlNameTest, error) {
	if name == "*" {
		return xmlNameTest{any: true}, nil
	}
	if strings.HasPrefix(name, "Q{") {
		close := strings.IndexByte(name[2:], '}')
		if close < 0 {
			return xmlNameTest{}, fmt.Errorf("invalid expanded XML name %q", name)
		}
		close += 2
		local := name[close+1:]
		if local == "" || strings.ContainsAny(local, "/[]{}:") {
			return xmlNameTest{}, fmt.Errorf("invalid expanded XML name %q", name)
		}
		return xmlNameTest{space: name[2:close], local: local}, nil
	}
	if name == "" || strings.ContainsAny(name, "/[]{}:@ \t\r\n") {
		return xmlNameTest{}, fmt.Errorf("invalid XML name test %q", name)
	}
	return xmlNameTest{local: name}, nil
}

func applyXMLQueryStep(contexts []value.Value, step xmlQueryStep) []value.Value {
	var matches []value.Value
	for _, context := range contexts {
		node, ok := context.Obj.(*XMLNode)
		if !ok || node == nil {
			continue
		}
		var contextMatches []value.Value
		switch {
		case step.selector == ".":
			contextMatches = append(contextMatches, context)
		case step.selector == "text()":
			if step.descendant {
				appendXMLDescendantText(&contextMatches, node)
			} else {
				appendXMLChildText(&contextMatches, node)
			}
		case strings.HasPrefix(step.selector, "@"):
			nameTest, _ := parseXMLNameTest(step.selector[1:])
			if step.descendant {
				appendXMLDescendantAttributes(&contextMatches, node, nameTest)
			} else {
				appendXMLChildAttributes(&contextMatches, node, nameTest)
			}
		case step.descendant:
			appendXMLDescendantMatches(&contextMatches, node, step.selector, step.predicate)
		default:
			for _, child := range node.children {
				if child.kind == xmlElementNode && matchesXMLName(child.name, xmlNameTestForStep(step.selector)) {
					contextMatches = append(contextMatches, value.Value{Type: value.ValXMLNode, Obj: child})
				}
			}
		}
		if !step.descendant || step.selector == "text()" || strings.HasPrefix(step.selector, "@") {
			contextMatches = filterXMLQueryMatches(contextMatches, step.predicate)
		}
		matches = append(matches, contextMatches...)
	}
	return matches
}

func filterXMLQueryMatches(matches []value.Value, predicate xmlPredicate) []value.Value {
	if predicate.hasAttrTest {
		filtered := make([]value.Value, 0, len(matches))
		for _, match := range matches {
			node, ok := match.Obj.(*XMLNode)
			if !ok || node.kind != xmlElementNode {
				continue
			}
			for _, attr := range node.attrs {
				if matchesXMLName(attr.Name, predicate.attrName) && attr.Value == predicate.attrValue {
					filtered = append(filtered, match)
					break
				}
			}
		}
		matches = filtered
	}
	if predicate.hasIndex {
		index := predicate.index - 1
		if index < len(matches) {
			return []value.Value{matches[index]}
		}
		return nil
	}
	return matches
}

func xmlNameTestForStep(selector string) xmlNameTest {
	nameTest, _ := parseXMLNameTest(selector)
	return nameTest
}

func appendXMLDescendantMatches(matches *[]value.Value, node *XMLNode, selector string, predicate xmlPredicate) {
	nameTest := xmlNameTestForStep(selector)
	var children []value.Value
	for _, child := range node.children {
		if child.kind != xmlElementNode {
			continue
		}
		if matchesXMLName(child.name, nameTest) {
			children = append(children, value.Value{Type: value.ValXMLNode, Obj: child})
		}
	}
	children = filterXMLQueryMatches(children, predicate)
	*matches = append(*matches, children...)
	for _, child := range node.children {
		if child.kind == xmlElementNode {
			appendXMLDescendantMatches(matches, child, selector, predicate)
		}
	}
}

func appendXMLChildText(matches *[]value.Value, node *XMLNode) {
	for _, child := range node.children {
		if child.kind == xmlTextNode {
			*matches = append(*matches, value.NewString(child.text))
		}
	}
}

func appendXMLDescendantText(matches *[]value.Value, node *XMLNode) {
	appendXMLChildText(matches, node)
	for _, child := range node.children {
		if child.kind == xmlElementNode {
			appendXMLDescendantText(matches, child)
		}
	}
}

func appendXMLChildAttributes(matches *[]value.Value, node *XMLNode, nameTest xmlNameTest) {
	if node.kind != xmlElementNode {
		return
	}
	for _, attr := range node.attrs {
		if matchesXMLName(attr.Name, nameTest) {
			*matches = append(*matches, value.NewString(attr.Value))
		}
	}
}

func appendXMLDescendantAttributes(matches *[]value.Value, node *XMLNode, nameTest xmlNameTest) {
	appendXMLChildAttributes(matches, node, nameTest)
	for _, child := range node.children {
		if child.kind == xmlElementNode {
			appendXMLDescendantAttributes(matches, child, nameTest)
		}
	}
}

func matchesXMLName(name xml.Name, test xmlNameTest) bool {
	if test.any {
		return true
	}
	if test.space != "" {
		return name.Space == test.space && name.Local == test.local
	}
	return name.Local == test.local
}

func xmlSerialize(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 || args[0].Type != value.ValXMLNode {
		return value.NewNone(), fmt.Errorf("XML.ToString() requires (XMLNode [, Map options])")
	}
	node, ok := args[0].Obj.(*XMLNode)
	if !ok || node == nil {
		return value.NewNone(), fmt.Errorf("XML.ToString() received a malformed XMLNode")
	}
	pretty, indent, err := parseXMLOptions(args[1:])
	if err != nil {
		return value.NewNone(), err
	}

	var output bytes.Buffer
	encoder := xml.NewEncoder(&output)
	if pretty {
		encoder.Indent("", indent)
	}
	if err := encodeXMLNode(encoder, node); err != nil {
		return value.NewNone(), fmt.Errorf("XML.ToString() failed: %w", err)
	}
	if err := encoder.Flush(); err != nil {
		return value.NewNone(), fmt.Errorf("XML.ToString() failed: %w", err)
	}
	return value.NewString(output.String()), nil
}

func parseXMLOptions(args []value.Value) (bool, string, error) {
	pretty, indent := false, "  "
	if len(args) == 0 {
		return pretty, indent, nil
	}
	if len(args) != 1 || args[0].Type != value.ValMap {
		return false, "", fmt.Errorf("XML.ToString() options must be a Map")
	}
	m, ok := args[0].Obj.(*value.MapObject)
	if !ok || m == nil {
		return false, "", fmt.Errorf("XML.ToString() options must be a well-formed Map")
	}
	seen := make(map[string]bool, len(m.Entries))
	for _, entry := range m.Entries {
		if entry.Key.Type != value.ValString {
			return false, "", fmt.Errorf("XML.ToString() option keys must be Strings")
		}
		name := entry.Key.Str
		if seen[name] {
			return false, "", fmt.Errorf("XML.ToString() option %q is duplicated", name)
		}
		seen[name] = true
		switch name {
		case "Pretty":
			if entry.Value.Type != value.ValBoolean {
				return false, "", fmt.Errorf("XML.ToString() option %q must be Boolean", name)
			}
			pretty = entry.Value.Bool
		case "Indent":
			if entry.Value.Type != value.ValString {
				return false, "", fmt.Errorf("XML.ToString() option %q must be String", name)
			}
			if strings.ContainsAny(entry.Value.Str, "\r\n") {
				return false, "", fmt.Errorf("XML.ToString() option %q must not contain line breaks", name)
			}
			indent = entry.Value.Str
		default:
			return false, "", fmt.Errorf("XML.ToString() does not support option %q", name)
		}
	}
	return pretty, indent, nil
}

func encodeXMLNode(encoder *xml.Encoder, node *XMLNode) error {
	switch node.kind {
	case xmlDocumentNode:
		for _, child := range node.children {
			if err := encodeXMLNode(encoder, child); err != nil {
				return err
			}
		}
	case xmlElementNode:
		start := xml.StartElement{Name: node.name, Attr: append([]xml.Attr(nil), node.attrs...)}
		if err := encoder.EncodeToken(start); err != nil {
			return err
		}
		for _, child := range node.children {
			if err := encodeXMLNode(encoder, child); err != nil {
				return err
			}
		}
		if err := encoder.EncodeToken(start.End()); err != nil {
			return err
		}
	case xmlTextNode:
		return encoder.EncodeToken(xml.CharData([]byte(node.text)))
	case xmlCommentNode:
		return encoder.EncodeToken(xml.Comment([]byte(node.text)))
	case xmlProcInstNode:
		return encoder.EncodeToken(xml.ProcInst{
			Target: node.name.Local,
			Inst:   []byte(node.text),
		})
	default:
		return fmt.Errorf("unknown XML node kind")
	}
	return nil
}
