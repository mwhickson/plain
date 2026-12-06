package modules

import (
	"strings"
	"testing"

	"plain/pkg/value"
)

func TestXMLParseQueryAliasesAndNamespaces(t *testing.T) {
	source := `<?xml version="1.0"?><catalog xmlns="urn:books" id="root"><book id="a"><title>One &amp; Two</title><price>12.5</price></book><book id="b"><title>Three</title></book></catalog>`
	document := callXML(t, "Parse", value.NewString(source))
	if document.Type != value.ValXMLNode || !document.MatchesTypeName("XMLNode") {
		t.Fatalf("XML.Parse() result = %v, want XMLNode", document)
	}

	allBooks := callXML(t, "Query", document, value.NewString("catalog/book"))
	books, ok := allBooks.Obj.([]value.Value)
	if !ok || len(books) != 2 || books[0].Type != value.ValXMLNode {
		t.Fatalf("Query local-name path = %v, want two XMLNodes", allBooks)
	}
	selected := callXML(t, "Select", document, value.NewString("Q{urn:books}catalog/Q{urn:books}book[@id='b']/Q{urn:books}title/text()"))
	if selected.Type != value.ValString || selected.Str != "Three" {
		t.Fatalf("namespace/predicate/text Query = %v, want Three", selected)
	}
	firstTitle := callXML(t, "Query", document, value.NewString("catalog/book[1]/title/text()"))
	if firstTitle.Type != value.ValString || firstTitle.Str != "One & Two" {
		t.Fatalf("first text query = %v, want One & Two", firstTitle)
	}
	ids := callXML(t, "Query", document, value.NewString("//book/@id"))
	idValues, ok := ids.Obj.([]value.Value)
	if !ok || len(idValues) != 2 || idValues[0].Str != "a" || idValues[1].Str != "b" {
		t.Fatalf("attribute query = %v, want [a b]", ids)
	}
	allTitles := callXML(t, "Query", document, value.NewString("//text()"))
	titleValues, ok := allTitles.Obj.([]value.Value)
	if !ok || len(titleValues) != 3 {
		t.Fatalf("descendant text query = %v, want three text nodes", allTitles)
	}
	if missing := callXML(t, "Query", document, value.NewString("catalog/missing")); missing.Type != value.ValNone {
		t.Fatalf("missing query = %v, want None", missing)
	}
	serialized := callXML(t, "ToString", document)
	roundTrip := callXML(t, "Parse", serialized)
	namespaced := callXML(t, "Query", roundTrip, value.NewString(
		"Q{urn:books}catalog/Q{urn:books}book[2]/Q{urn:books}title/text()"))
	if namespaced.Type != value.ValString || namespaced.Str != "Three" {
		t.Fatalf("namespaced serialization round trip = %v", namespaced)
	}
}

func TestXMLDescendantPositionPredicateIsPerParent(t *testing.T) {
	document := callXML(t, "Parse", value.NewString(
		"<root><section><book id='a'/><book id='b'/></section>"+
			"<section><book id='c'/><book id='d'/></section></root>"))
	seconds := callXML(t, "Query", document, value.NewString("//book[2]"))
	nodes, ok := seconds.Obj.([]value.Value)
	if !ok || len(nodes) != 2 {
		t.Fatalf("second book per section = %v, want two XMLNodes", seconds)
	}
	firstID := callXML(t, "Query", nodes[0], value.NewString("@id"))
	secondID := callXML(t, "Query", nodes[1], value.NewString("@id"))
	if firstID.Str != "b" || secondID.Str != "d" {
		t.Fatalf("second book IDs = %v and %v, want b and d", firstID, secondID)
	}
}

func TestXMLSerializeEscapingFormattingAndRoundTrip(t *testing.T) {
	document := callXML(t, "Decode", value.NewString(`<root item="a&amp;b"><child>one &lt; two &amp; three</child></root>`))
	compact := callXML(t, "ToString", document)
	if !strings.Contains(compact.Str, `item="a&amp;b"`) ||
		!strings.Contains(compact.Str, `one &lt; two &amp; three`) {
		t.Fatalf("serialized XML did not preserve escaping: %q", compact.Str)
	}
	reparsed := callXML(t, "Parse", compact)
	text := callXML(t, "Query", reparsed, value.NewString("root/child/text()"))
	if text.Type != value.ValString || text.Str != "one < two & three" {
		t.Fatalf("round-trip text = %v", text)
	}

	prettyOptions := xmlTestOptions(
		value.MapEntry{Key: value.NewString("Pretty"), Value: value.NewBoolean(true)},
		value.MapEntry{Key: value.NewString("Indent"), Value: value.NewString("\t")},
	)
	pretty := callXML(t, "Serialize", document, prettyOptions)
	if !strings.Contains(pretty.Str, "\n\t<child>") {
		t.Fatalf("pretty XML = %q", pretty.Str)
	}
}

func TestXMLRejectsMalformedDocumentsAndDTD(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{"unclosed element", "<root><child></root>", "XML.Parse() failed"},
		{"multiple roots", "<one/><two/>", "more than one root element"},
		{"text outside root", "before<root/>", "character data outside the root"},
		{"unknown entity", "<root>&custom;</root>", "XML.Parse() failed"},
		{"external DTD", `<!DOCTYPE root SYSTEM "http://127.0.0.1/secret"><root/>`, "directives and DTDs are not supported"},
		{"internal DTD", `<!DOCTYPE root [<!ENTITY secret "value">]><root>&secret;</root>`, "directives and DTDs are not supported"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := invokeXML("Parse", value.NewString(test.text))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("XML.Parse() error = %v, want %q", err, test.want)
			}
		})
	}
	deepDocument := strings.Repeat("<a>", xmlMaxDepth+1) + strings.Repeat("</a>", xmlMaxDepth+1)
	if _, err := invokeXML("Parse", value.NewString(deepDocument)); err == nil ||
		!strings.Contains(err.Error(), "maximum element depth") {
		t.Fatalf("deep XML error = %v", err)
	}
}

func TestXMLRejectsInvalidQueriesAndSerializationOptions(t *testing.T) {
	document := callXML(t, "Parse", value.NewString("<root><item id=\"1\"/></root>"))
	_, err := invokeXML("Query", document, value.NewString("root/item[0]"))
	if err == nil || !strings.Contains(err.Error(), "greater than zero") {
		t.Fatalf("zero query index error = %v", err)
	}
	_, err = invokeXML("ToString", document, value.NewString("Pretty"))
	if err == nil || !strings.Contains(err.Error(), "options must be a Map") {
		t.Fatalf("wrong serialization options error = %v", err)
	}
	_, err = invokeXML("ToString", document, xmlTestOptions(
		value.MapEntry{Key: value.NewString("Unknown"), Value: value.NewBoolean(true)},
	))
	if err == nil || !strings.Contains(err.Error(), "does not support option") {
		t.Fatalf("unknown serialization option error = %v", err)
	}
}

func callXML(t *testing.T, name string, args ...value.Value) value.Value {
	t.Helper()
	got, err := invokeXML(name, args...)
	if err != nil {
		t.Fatalf("XML.%s() error: %v", name, err)
	}
	return got
}

func invokeXML(name string, args ...value.Value) (value.Value, error) {
	exports := GetXMLModule().Obj.(map[string]value.Value)
	builtin := exports[name].Obj.(value.BuiltinFunction)
	return builtin(args)
}

func xmlTestOptions(entries ...value.MapEntry) value.Value {
	m := value.NewMap()
	object := m.Obj.(*value.MapObject)
	for _, entry := range entries {
		key, err := value.MapKey(entry.Key)
		if err != nil {
			panic(err)
		}
		object.Index[key] = len(object.Entries)
		object.Entries = append(object.Entries, entry)
	}
	return m
}
