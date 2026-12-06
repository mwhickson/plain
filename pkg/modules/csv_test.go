package modules

import (
	"strings"
	"testing"

	"plain/pkg/value"
)

func TestCSVParseAndRead(t *testing.T) {
	input := "Name,Note\r\nAda,\"a,b\"\r\nLin,\"two\nlines\"\r\nQuote,\"a \"\"quoted\"\" value\"\r\n"
	want := value.Value{Type: value.ValList, Obj: []value.Value{
		{Type: value.ValList, Obj: []value.Value{value.NewString("Name"), value.NewString("Note")}},
		{Type: value.ValList, Obj: []value.Value{value.NewString("Ada"), value.NewString("a,b")}},
		{Type: value.ValList, Obj: []value.Value{value.NewString("Lin"), value.NewString("two\nlines")}},
		{Type: value.ValList, Obj: []value.Value{value.NewString("Quote"), value.NewString(`a "quoted" value`)}},
	}}

	for _, name := range []string{"Parse", "Read"} {
		t.Run(name, func(t *testing.T) {
			got := callCSV(t, name, value.NewString(input))
			if !value.EqualValues(got, want) {
				t.Fatalf("%s result = %v, want %v", name, got, want)
			}
		})
	}
}

func TestCSVParseOptionsAndHeaderRows(t *testing.T) {
	options := csvTestOptions(value.MapEntry{Key: value.NewString("Header"), Value: value.NewBoolean(true)})
	got := callCSV(t, "Parse", value.NewString("Name,Age\nAda,36\nLin,28\n"), options)
	rows := got.Obj.([]value.Value)
	if len(rows) != 2 {
		t.Fatalf("parsed rows = %d, want 2", len(rows))
	}
	first := rows[0].Obj.(map[string]value.Value)
	if first["Name"].Str != "Ada" || first["Age"].Str != "36" {
		t.Fatalf("first header row = %v", first)
	}

	empty := callCSV(t, "Parse", value.NewString(""), options)
	if len(empty.Obj.([]value.Value)) != 0 {
		t.Fatalf("empty input returned rows: %v", empty)
	}
}

func TestCSVParseRaggedRowsAndBlankLines(t *testing.T) {
	got := callCSV(t, "Parse", value.NewString("\nA,B\n1\n\n2,3,4\n"))
	want := value.Value{Type: value.ValList, Obj: []value.Value{
		{Type: value.ValList, Obj: []value.Value{value.NewString("A"), value.NewString("B")}},
		{Type: value.ValList, Obj: []value.Value{value.NewString("1")}},
		{Type: value.ValList, Obj: []value.Value{value.NewString("2"), value.NewString("3"), value.NewString("4")}},
	}}
	if !value.EqualValues(got, want) {
		t.Fatalf("ragged parse = %v, want %v", got, want)
	}
}

func TestCSVParseUnicodeDelimiter(t *testing.T) {
	options := csvTestOptions(value.MapEntry{Key: value.NewString("Delimiter"), Value: value.NewString("§")})
	got := callCSV(t, "Parse", value.NewString("a§b\n1§2"), options)
	want := value.Value{Type: value.ValList, Obj: []value.Value{
		{Type: value.ValList, Obj: []value.Value{value.NewString("a"), value.NewString("b")}},
		{Type: value.ValList, Obj: []value.Value{value.NewString("1"), value.NewString("2")}},
	}}
	if !value.EqualValues(got, want) {
		t.Fatalf("unicode delimiter parse = %v, want %v", got, want)
	}
}

func TestCSVParseRejectsInvalidInputAndOptions(t *testing.T) {
	header := csvTestOptions(value.MapEntry{Key: value.NewString("Header"), Value: value.NewBoolean(true)})
	tests := []struct {
		name string
		args []value.Value
		want string
	}{
		{"malformed quoting", []value.Value{value.NewString("a,b\n1,\"unterminated")}, "CSV.Parse() failed"},
		{"duplicate headers", []value.Value{value.NewString("Name,Name\nAda,Ada"), header}, "header \"Name\" is duplicated"},
		{"empty header", []value.Value{value.NewString("Name,\nAda,Ada"), header}, "header column 2 is empty"},
		{"header width mismatch", []value.Value{value.NewString("A,B\n1\n"), header}, "wrong number of fields"},
		{"unknown option", []value.Value{value.NewString("a,b"), csvTestOptions(value.MapEntry{Key: value.NewString("Unknown"), Value: value.NewBoolean(true)})}, "does not support option"},
		{"wrong option type", []value.Value{value.NewString("a,b"), value.NewString("Header")}, "options must be a Map"},
		{"wrong header type", []value.Value{value.NewString("A\n1"), csvTestOptions(value.MapEntry{Key: value.NewString("Header"), Value: value.NewString("yes")})}, "must be Boolean"},
		{"multi-character delimiter", []value.Value{value.NewString("a::b"), csvTestOptions(value.MapEntry{Key: value.NewString("Delimiter"), Value: value.NewString("::")})}, "one-character String"},
		{"quote delimiter", []value.Value{value.NewString("a,b"), csvTestOptions(value.MapEntry{Key: value.NewString("Delimiter"), Value: value.NewString("\"")})}, "must not be a quote"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := invokeCSV("Parse", test.args...)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want it to contain %q", err, test.want)
			}
		})
	}
}

func TestCSVStringifyListsAndWriteAlias(t *testing.T) {
	rows := value.Value{Type: value.ValList, Obj: []value.Value{
		{Type: value.ValList, Obj: []value.Value{value.NewString("Name"), value.NewString("Value")}},
		{Type: value.ValList, Obj: []value.Value{value.NewString("Ada"), value.NewString("a,b")}},
		{Type: value.ValList, Obj: []value.Value{value.NewNumeric(12.5), value.NewBoolean(true)}},
		{Type: value.ValList, Obj: []value.Value{value.NewNone(), value.NewString("line1\nline2")}},
	}}
	want := "Name,Value\nAda,\"a,b\"\n12.5,True\n,\"line1\nline2\"\n"
	for _, name := range []string{"Stringify", "Write"} {
		t.Run(name, func(t *testing.T) {
			got := callCSV(t, name, rows)
			if got.Str != want {
				t.Fatalf("%s result = %q, want %q", name, got.Str, want)
			}
		})
	}
}

func TestCSVStringifyQuotesAndRaggedRows(t *testing.T) {
	rows := value.Value{Type: value.ValList, Obj: []value.Value{
		{Type: value.ValList, Obj: []value.Value{value.NewString(`a "quoted" value`)}},
		{Type: value.ValList, Obj: []value.Value{value.NewString("short"), value.NewString("row")}},
	}}
	got := callCSV(t, "Stringify", rows)
	want := "\"a \"\"quoted\"\" value\"\nshort,row\n"
	if got.Str != want {
		t.Fatalf("ragged stringify = %q, want %q", got.Str, want)
	}
}

func TestCSVStringifyStructHeadersAreDeterministic(t *testing.T) {
	parsed := callCSV(t, "Parse",
		value.NewString("Name,Age\nAda,36\n"),
		csvTestOptions(value.MapEntry{Key: value.NewString("Header"), Value: value.NewBoolean(true)}),
	)
	withHeader := csvTestOptions(value.MapEntry{Key: value.NewString("Header"), Value: value.NewBoolean(true)})
	got := callCSV(t, "Stringify", parsed, withHeader)
	if got.Str != "Age,Name\n36,Ada\n" {
		t.Fatalf("header stringify = %q, want %q", got.Str, "Age,Name\n36,Ada\n")
	}
	withoutHeader := callCSV(t, "Stringify", parsed)
	if withoutHeader.Str != "36,Ada\n" {
		t.Fatalf("struct stringify = %q, want %q", withoutHeader.Str, "36,Ada\n")
	}
}

func TestCSVStringifyRejectsUnsupportedRowsAndCells(t *testing.T) {
	tests := []struct {
		name string
		rows value.Value
		opts []value.Value
		want string
	}{
		{"empty row", value.Value{Type: value.ValList, Obj: []value.Value{{Type: value.ValList, Obj: []value.Value{}}}}, nil, "has no fields"},
		{"mixed row types", value.Value{Type: value.ValList, Obj: []value.Value{{Type: value.ValList, Obj: []value.Value{value.NewString("x")}}, {Type: value.ValStruct, Obj: map[string]value.Value{"x": value.NewString("x")}}}}, nil, "all rows must use the same type"},
		{"composite cell", value.Value{Type: value.ValList, Obj: []value.Value{{Type: value.ValList, Obj: []value.Value{value.Value{Type: value.ValList, Obj: []value.Value{}}}}}}, nil, "cannot write a List value"},
		{"header with list rows", value.Value{Type: value.ValList, Obj: []value.Value{{Type: value.ValList, Obj: []value.Value{value.NewString("x")}}}}, []value.Value{csvTestOptions(value.MapEntry{Key: value.NewString("Header"), Value: value.NewBoolean(true)})}, "Header requires Struct rows"},
		{"different Struct fields", value.Value{Type: value.ValList, Obj: []value.Value{
			{Type: value.ValStruct, Obj: map[string]value.Value{"x": value.NewString("x")}},
			{Type: value.ValStruct, Obj: map[string]value.Value{"y": value.NewString("y")}},
		}}, nil, "different set of Struct fields"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			args := []value.Value{test.rows}
			args = append(args, test.opts...)
			_, err := invokeCSV("Stringify", args...)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want it to contain %q", err, test.want)
			}
		})
	}
}

func callCSV(t *testing.T, name string, args ...value.Value) value.Value {
	t.Helper()
	got, err := invokeCSV(name, args...)
	if err != nil {
		t.Fatalf("CSV.%s() error: %v", name, err)
	}
	return got
}

func invokeCSV(name string, args ...value.Value) (value.Value, error) {
	exports := GetCSVModule().Obj.(map[string]value.Value)
	builtin := exports[name].Obj.(value.BuiltinFunction)
	return builtin(args)
}

func csvTestOptions(entries ...value.MapEntry) value.Value {
	options := value.NewMap()
	mapObject := options.Obj.(*value.MapObject)
	for _, entry := range entries {
		key, err := value.MapKey(entry.Key)
		if err != nil {
			panic(err)
		}
		mapObject.Index[key] = len(mapObject.Entries)
		mapObject.Entries = append(mapObject.Entries, entry)
	}
	return options
}
