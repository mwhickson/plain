package modules

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"plain/pkg/value"
)

func TestActiveModuleExportSurface(t *testing.T) {
	want := map[string][]string{
		"System":      {"Exit", "SetErrorHandler"},
		"Console":     {"Clear", "Cls", "Input", "Print", "PrintLine", "WriteLine"},
		"List":        {"Append", "Clone", "Concat", "Contains", "Count", "Delete", "Empty", "Find", "First", "Last", "Len", "Reverse", "Skip", "Slice", "Sort", "SortAsc", "SortBy", "SortDesc", "Take", "Update"},
		"String":      {"Bin", "Chr", "Code", "Escape", "FromNumeric", "Hex", "InStr", "IndexOf", "IsNumeric", "Join", "LCase", "Left", "Len", "Length", "Lower", "LTrim", "Mid", "Oct", "Pad", "PadLeft", "PadRight", "ParseNumeric", "Quote", "Repeat", "Replace", "Reverse", "Right", "RTrim", "Split", "Str", "ToNumber", "ToNumeric", "Trim", "TrimLeft", "TrimRight", "TryToNumeric", "UCase", "Upper"},
		"Struct":      {"Clone", "ContainsKey", "HasKey", "Keys", "ToMap"},
		"Math":        {"Abs", "ACos", "Annuity", "ASin", "ATan", "Average", "Ceil", "Cos", "Deg", "E", "Floor", "HCos", "HSin", "HTan", "Ln", "Log", "LogN", "Max", "Mean", "Median", "Min", "Mod", "Mode", "Pi", "Pow", "Power", "PVal", "Rad", "Range", "Rem", "Round", "Sign", "Sin", "Sqrt", "SquareRoot", "StandardDeviation", "StdDev", "Sum", "Tan", "ToDegrees", "ToRadians", "Var", "Variance"},
		"Random":      {"Chance", "Choice", "Float", "Guid", "Int", "Seed", "Shuffle", "UUID"},
		"File":        {"AppendText", "Copy", "Delete", "Exists", "Length", "Move", "ReadBytes", "ReadLines", "ReadText", "Remove", "Size", "WriteBytes", "WriteText"},
		"Time":        {"Delay", "Format", "FormatDateTime", "Now", "Sleep", "Timestamp"},
		"Decimal":     {"Format", "Round"},
		"Environment": {"Architecture", "GetArch", "GetEnv", "GetHomeDir", "GetPlatform", "GetScriptDir", "GetTempDir", "HomeDir", "NewLine", "OS", "ScriptDir", "SetEnv", "TempDir"},
		"Map":         {"ContainsKey", "Count", "Delete", "Empty", "Entries", "Get", "GetOr", "Has", "Keys", "Len", "Remove", "Set", "Values"},
		"CSV":         {"Parse", "Read", "Stringify", "Write"},
		"JSON":        {"Decode", "Encode", "GetPath", "Parse", "Stringify"},
		"Testing":     {"Assert", "Equal", "NotEqual", "Throws"},
		"Database":    {"BeginTx", "Close", "Commit", "Connect", "Execute", "Open", "Query", "Rollback"},
		"Network":     {"Delete", "Get", "Post", "Put", "Request"},
		"XML":         {"Decode", "Parse", "Query", "Select", "Serialize", "ToString"},
		"Debugging":   {"Dump", "Inspect", "SetEnabled", "Trace"},
		"Log":         {"Debug", "Error", "Info", "SetLevel", "SetOutputFile", "Warn", "Warning"},
		"Locale":      {"Current", "FormatCurrency", "FormatDate", "FormatNumber", "GetSystemLocale"},
		"Forms":       {"AddButton", "AddCheckBox", "AddDropdown", "AddGridBox", "AddHBox", "AddLabel", "AddMultiLineTextBox", "AddRadioButton", "AddTextBox", "AddVBox", "Close", "CreateWindow", "Get", "Hide", "InputBox", "Message", "MessageBox", "On", "OpenFile", "Print", "SaveFile", "Set", "SetItems", "SetMenu", "Show", "ShowModal", "Stop"},
	}
	for _, module := range StandardModules() {
		exports := module.Value.Obj.(map[string]value.Value)
		got := make([]string, 0, len(exports))
		for name := range exports {
			got = append(got, name)
		}
		if !reflect.DeepEqual(sortedStrings(got), sortedStrings(want[module.Name])) {
			t.Errorf("%s exports = %v, want %v", module.Name, sortedStrings(got), sortedStrings(want[module.Name]))
		}
	}
}

func sortedStrings(xs []string) []string {
	out := append([]string(nil), xs...)
	sort.Strings(out)
	return out
}

func TestListAndMathActiveFunctions(t *testing.T) {
	lm := GetListModule()
	numbers := value.Value{Type: value.ValList, Obj: []value.Value{value.NewNumeric(4), value.NewNumeric(1), value.NewNumeric(3), value.NewNumeric(2)}}
	if got := callModule(t, lm, "Empty"); len(got.Obj.([]value.Value)) != 0 {
		t.Fatal("List.Empty() should return empty List")
	}
	if got := callModule(t, lm, "Concat", numbers, value.Value{Type: value.ValList, Obj: []value.Value{value.NewNumeric(5)}}); len(got.Obj.([]value.Value)) != 5 {
		t.Fatalf("List.Concat() = %v", got)
	}
	if got := callModule(t, lm, "Find", numbers, value.NewNumeric(3)); got.Num != 3 {
		t.Fatalf("List.Find() = %v, want 3", got.Num)
	}
	if got := callModule(t, lm, "Find", numbers, value.NewString("missing")); got.Num != 0 {
		t.Fatalf("List.Find() missing = %v", got.Num)
	}
	if got := callModule(t, lm, "Slice", numbers, value.NewNumeric(2), value.NewNumeric(2)); len(got.Obj.([]value.Value)) != 2 {
		t.Fatalf("List.Slice() = %v", got)
	}
	if _, err := listTake([]value.Value{numbers, value.NewNumeric(1.2)}); err == nil {
		t.Fatal("List.Take accepted a fractional count")
	}

	mm := GetMathModule()
	for _, tc := range []struct {
		name string
		want float64
	}{{"Min", 1}, {"Max", 4}, {"Sum", 10}, {"Mean", 2.5}, {"Median", 2.5}, {"Range", 3}, {"Var", 1.25}, {"StdDev", math.Sqrt(1.25)}} {
		if got := callModule(t, mm, tc.name, numbers); math.Abs(got.Num-tc.want) > 1e-12 {
			t.Errorf("Math.%s() = %v, want %v", tc.name, got.Num, tc.want)
		}
	}
	if got := callModule(t, mm, "Mode", value.Value{Type: value.ValList, Obj: []value.Value{value.NewNumeric(3), value.NewNumeric(1), value.NewNumeric(3), value.NewNumeric(1)}}); got.Num != 1 {
		t.Fatalf("Math.Mode() tie result = %v, want 1", got.Num)
	}
	if got := callModule(t, mm, "Mode", numbers); got.Type != value.ValNone {
		t.Fatalf("Math.Mode() without duplicates = %v, want None", got)
	}
	if got := callModule(t, mm, "Annuity", value.NewNumeric(0), value.NewNumeric(3)); got.Num != 3 {
		t.Fatalf("Math.Annuity() zero rate = %v", got.Num)
	}
	if got := callModule(t, mm, "PVal", value.NewNumeric(0), value.Value{Type: value.ValList, Obj: []value.Value{value.NewNumeric(10), value.NewNumeric(20)}}); got.Num != 30 {
		t.Fatalf("Math.PVal() zero rate = %v", got.Num)
	}
	if got := callModule(t, mm, "Mod", value.NewNumeric(-5), value.NewNumeric(3)); got.Num != 1 {
		t.Fatalf("Math.Mod(-5,3) = %v, want 1", got.Num)
	}
	if got := callModule(t, mm, "Rem", value.NewNumeric(-5), value.NewNumeric(3)); got.Num != -2 {
		t.Fatalf("Math.Rem(-5,3) = %v, want -2", got.Num)
	}
	if got := callModule(t, mm, "Pi"); math.Abs(got.Num-math.Pi) > 1e-15 {
		t.Fatalf("Math.Pi() = %v", got.Num)
	}
}

func TestStringStructAndRandomActiveFunctions(t *testing.T) {
	sm := GetStringModule()
	checks := map[string]struct {
		args []value.Value
		want string
	}{
		"Bin": {[]value.Value{value.NewNumeric(10)}, "1010"}, "Oct": {[]value.Value{value.NewNumeric(8)}, "10"}, "Hex": {[]value.Value{value.NewNumeric(255)}, "ff"},
		"Pad": {[]value.Value{value.NewString("x"), value.NewNumeric(4)}, " x  "}, "PadLeft": {[]value.Value{value.NewString("x"), value.NewNumeric(3)}, "  x"}, "PadRight": {[]value.Value{value.NewString("x"), value.NewNumeric(3)}, "x  "},
		"Quote": {[]value.Value{value.NewString("x")}, `"x"`}, "Repeat": {[]value.Value{value.NewString("ab"), value.NewNumeric(2)}, "abab"}, "Reverse": {[]value.Value{value.NewString("abc")}, "cba"},
		"TrimLeft": {[]value.Value{value.NewString("  x ")}, "x "}, "TrimRight": {[]value.Value{value.NewString("  x ")}, "  x"}, "Escape": {[]value.Value{value.NewString("a\nb")}, `"a\nb"`},
	}
	for name, tc := range checks {
		got := callModule(t, sm, name, tc.args...)
		if got.Str != tc.want {
			t.Errorf("String.%s() = %q, want %q", name, got.Str, tc.want)
		}
	}
	if got := callModule(t, sm, "InStr", value.NewString("héllo"), value.NewString("ll")); got.Num != 3 {
		t.Errorf("String.InStr() = %v, want 3", got.Num)
	}
	if got := callModule(t, sm, "Code", value.NewString("é")); got.Num != 233 {
		t.Errorf("String.Code() = %v", got.Num)
	}
	if got := callModule(t, sm, "Quote", value.NewString("x"), value.NewString("["), value.NewString("]")); got.Str != "[x]" {
		t.Errorf("String.Quote() = %q", got.Str)
	}

	st := GetStructModule()
	original := value.Value{Type: value.ValStruct, Obj: map[string]value.Value{"Name": value.NewString("Ada"), "Scores": value.Value{Type: value.ValList, Obj: []value.Value{value.NewNumeric(1)}}}}
	cloned := callModule(t, st, "Clone", original)
	cloned.Obj.(map[string]value.Value)["Scores"].Obj.([]value.Value)[0] = value.NewNumeric(9)
	if original.Obj.(map[string]value.Value)["Scores"].Obj.([]value.Value)[0].Num != 1 {
		t.Fatal("Struct.Clone() did not deep clone")
	}
	if got := callModule(t, st, "ToMap", original); got.Type != value.ValMap {
		t.Fatalf("Struct.ToMap() type = %v", got.Type)
	}

	rm := GetRandomModule()
	callModule(t, rm, "Seed", value.NewNumeric(3))
	guid := callModule(t, rm, "Guid").Str
	if len(guid) != 36 || guid[8] != '-' || guid[13] != '-' || guid[18] != '-' || guid[23] != '-' {
		t.Fatalf("Random.Guid() = %q, want GUID format", guid)
	}
	if got := callModule(t, rm, "Choice", value.Value{Type: value.ValList, Obj: []value.Value{}}); got.Type != value.ValNone {
		t.Fatalf("Random.Choice(empty) = %v", got)
	}
}

func TestFileActiveOperations(t *testing.T) {
	m := GetFileModule()
	dir := t.TempDir()
	src := filepath.Join(dir, "source.txt")
	copyPath := filepath.Join(dir, "copy.txt")
	moved := filepath.Join(dir, "moved.txt")
	callModule(t, m, "WriteText", value.NewString(src), value.NewString("one\ntwo\n"))
	lines := callModule(t, m, "ReadLines", value.NewString(src)).Obj.([]value.Value)
	if len(lines) != 2 || lines[0].Str != "one" || lines[1].Str != "two" {
		t.Fatalf("File.ReadLines() = %v", lines)
	}
	if got := callModule(t, m, "Length", value.NewString(src)); got.Num != 8 {
		t.Fatalf("File.Length() = %v, want 8", got.Num)
	}
	callModule(t, m, "Copy", value.NewString(src), value.NewString(copyPath))
	if _, err := os.Stat(copyPath); err != nil {
		t.Fatal(err)
	}
	callModule(t, m, "Move", value.NewString(copyPath), value.NewString(moved))
	if _, err := os.Stat(copyPath); !os.IsNotExist(err) {
		t.Fatalf("File.Move() source remains: %v", err)
	}
	callModule(t, m, "Delete", value.NewString(moved))
	if _, err := os.Stat(moved); !os.IsNotExist(err) {
		t.Fatalf("File.Delete() destination remains: %v", err)
	}
}
