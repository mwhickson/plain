package modules

import (
	"runtime"
	"testing"
	"time"

	"plain/pkg/forms"
	"plain/pkg/value"
)

// IUP/GTK requires one OS thread for all attribute and callback calls, so all
// display subtests run synchronously on one locked thread.
func TestForms(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	testFormsWidgetsAndProperties(t)
	testFormsMenuAndEventCallbacks(t)
	testFormsLayoutContainers(t)
	testFormsGridLayoutMapping(t)
	testFormsShowStopsFromGoroutine(t)
}

// formsTestSession installs a callback executor that records invocations.
// IUP/GTK can only be initialized once per process, so all display tests share
// one Forms app and a single session.
func formsTestSession(t *testing.T) (*FormsSession, *[]string) {
	t.Helper()
	calls := []string{}
	session := BeginFormsSession(func(fn value.Value, args ...value.Value) (value.Value, error) {
		name := "<fn>"
		if fn.Obj != nil {
			if f, ok := fn.Obj.(*value.FunctionObject); ok {
				name = f.Name
			}
		}
		calls = append(calls, name)
		return value.NewNone(), nil
	})
	session.mu.Lock()
	session.active = true
	session.mu.Unlock()
	_, app, err := currentFormsSession()
	if err != nil {
		t.Skipf("display unavailable: %v", err)
	}
	if err := app.Init(); err != nil {
		t.Skipf("display unavailable: %v", err)
	}
	return session, &calls
}

func callForms(t *testing.T, name string, args ...value.Value) value.Value {
	t.Helper()
	exports := GetFormsModule().Obj.(map[string]value.Value)
	fn, ok := exports[name].Obj.(value.BuiltinFunction)
	if !ok {
		t.Fatalf("Forms.%s is not a builtin", name)
	}
	res, err := fn(args)
	if err != nil {
		t.Fatalf("Forms.%s(%v): %v", name, args, err)
	}
	return res
}

func valueListOf(items ...value.Value) value.Value {
	return value.Value{Type: value.ValList, Obj: items}
}

func testFormsWidgetsAndProperties(t *testing.T) {
	formsTestSession(t)

	win := callForms(t, "CreateWindow", value.NewString("PLAIN Forms Test"))
	if win.Type != value.ValHandle {
		t.Fatalf("CreateWindow type = %s", win.Type)
	}
	defer callForms(t, "Close", win)

	h, _ := handleFromValue(win)
	_, app, _ := currentFormsSession()
	size, _ := app.Get(h, "SIZE")
	if size != "480x320" {
		t.Fatalf("default SIZE = %q", size)
	}

	cb := value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(func([]value.Value) (value.Value, error) {
		return value.NewNone(), nil
	})}
	label := callForms(t, "AddLabel", win, value.NewString("Héllo, 世界"))
	button := callForms(t, "AddButton", win, value.NewString("OK"), cb)
	text := callForms(t, "AddTextBox", win, value.NewString("initial"))
	multi := callForms(t, "AddMultiLineTextBox", win, value.NewString("l1\nl2"))
	check := callForms(t, "AddCheckBox", win, value.NewString("Enabled"), cb)
	radio1 := callForms(t, "AddRadioButton", win, value.NewString("A"), value.NewString("grp"), cb)
	radio2 := callForms(t, "AddRadioButton", win, value.NewString("B"), value.NewString("grp"), cb)
	drop := callForms(t, "AddDropdown", win, valueListOf(value.NewString("One"), value.NewString("Two")), cb)

	checks := []struct {
		name string
		got  value.Value
		want string
	}{
		{"Label Text", callForms(t, "Get", label, value.NewString("Text")), "Héllo, 世界"},
		{"TextBox Value", callForms(t, "Get", text, value.NewString("Value")), "initial"},
		{"MultiLine Value", callForms(t, "Get", multi, value.NewString("Value")), "l1\nl2"},
		{"Dropdown Selected", callForms(t, "Get", drop, value.NewString("Selected")), "1"},
	}
	for _, c := range checks {
		if c.got.String() != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got.String(), c.want)
		}
	}

	callForms(t, "Set", text, value.NewString("Text"), value.NewString("changed ✓"))
	if got := callForms(t, "Get", text, value.NewString("Text")); got.String() != "changed ✓" {
		t.Fatalf("TextBox Text after Set = %q", got.String())
	}
	callForms(t, "Set", check, value.NewString("Checked"), value.NewBoolean(true))
	if got := callForms(t, "Get", check, value.NewString("Checked")); got.Type != value.ValBoolean || !got.Bool {
		t.Fatalf("CheckBox Checked = %v", got)
	}
	v1 := callForms(t, "Get", radio1, value.NewString("Checked"))
	v2 := callForms(t, "Get", radio2, value.NewString("Checked"))
	if !v1.Bool || v2.Bool {
		t.Fatalf("radio exclusivity = %v/%v", v1.Bool, v2.Bool)
	}
	callForms(t, "SetItems", drop, valueListOf(value.NewString("Red"), value.NewString("Green"), value.NewString("Blue")))
	if got := callForms(t, "Get", drop, value.NewString("Text")); got.Num != 1 && got.String() != "1" {
		t.Fatalf("Dropdown selection after SetItems = %q", got.String())
	}
	dh, _ := handleFromValue(drop)
	if got, err := app.Get(dh, "1"); err != nil || got != "Red" {
		t.Fatalf("Dropdown first item after SetItems = %q, %v", got, err)
	}
	callForms(t, "Set", drop, value.NewString("Selected"), value.NewNumeric(3))
	if got := callForms(t, "Get", drop, value.NewString("Selected")); got.Num != 3 {
		t.Fatalf("Dropdown Selected = %v", got.Num)
	}
	_ = button
}

func testFormsMenuAndEventCallbacks(t *testing.T) {
	_, calls := formsTestSession(t)
	win := callForms(t, "CreateWindow", value.NewString("Menu Test"))
	defer callForms(t, "Close", win)

	cb := value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(func(args []value.Value) (value.Value, error) {
		*calls = append(*calls, "callback:"+args[0].String())
		return value.NewNone(), nil
	})}
	menu := valueListOf(
		valueListOf(value.NewString("File"), valueListOf(
			valueListOf(value.NewString("Open..."), cb),
			valueListOf(value.NewString("-")),
			valueListOf(value.NewString("Exit"), cb),
		)),
		valueListOf(value.NewString("About"), cb),
	)
	callForms(t, "SetMenu", win, menu)

	_, app, _ := currentFormsSession()
	if !app.FireMenu("Open...") || !app.FireMenu("About") {
		t.Fatal("menu actions did not fire")
	}

	btn := callForms(t, "AddButton", win, value.NewString("Go"), cb)
	h, _ := handleFromValue(btn)
	if act, err := app.Fire(h, "ACTION", ""); err != nil || act != forms.Continue {
		t.Fatalf("button ACTION = %v, %v", act, err)
	}
	if len(*calls) != 3 {
		t.Fatalf("callbacks = %v, want 3 invocations", *calls)
	}
}

func testFormsLayoutContainers(t *testing.T) {
	formsTestSession(t)
	win := callForms(t, "CreateWindow", value.NewString("Layout Test"))
	defer callForms(t, "Close", win)

	hbox := callForms(t, "AddHBox", win, value.NewNumeric(10))
	vbox := callForms(t, "AddVBox", win, value.NewNumeric(6))
	grid := callForms(t, "AddGridBox", win, value.NewNumeric(2), value.NewNumeric(4))
	_, app, _ := currentFormsSession()

	for _, c := range []struct {
		h    value.Value
		want forms.Kind
	}{
		{hbox, forms.HBox}, {vbox, forms.VBox}, {grid, forms.GridBox},
	} {
		h, err := handleFromValue(c.h)
		if err != nil {
			t.Fatal(err)
		}
		got, err := app.Kind(h)
		if err != nil || got != c.want {
			t.Errorf("kind = %q, %v; want %q", got, err, c.want)
		}
		if !forms.IsContainer(got) {
			t.Errorf("IsContainer(%q) = false", got)
		}
	}

	if got := callForms(t, "Get", hbox, value.NewString("Gap")); got.Num != 10 {
		t.Errorf("HBox Gap = %v, want 10", got)
	}
	if got := callForms(t, "Get", grid, value.NewString("Columns")); got.Num != 2 {
		t.Errorf("GridBox Columns = %v, want 2", got)
	}
	if got := callForms(t, "Get", grid, value.NewString("Gap")); got.Num != 4 {
		t.Errorf("GridBox Gap = %v, want 4", got)
	}

	label := callForms(t, "AddLabel", grid, value.NewString("Name:"))
	field := callForms(t, "AddTextBox", grid, value.NewString("Ada"))
	hboxButton := callForms(t, "AddButton", hbox, value.NewString("OK"))
	callForms(t, "AddLabel", vbox, value.NewString("Notes"))
	callForms(t, "Set", field, value.NewString("Expand"), value.NewBoolean(true))
	callForms(t, "Set", win, value.NewString("Margin"), value.NewString("12x12"))
	callForms(t, "Set", grid, value.NewString("Fill"), value.NewBoolean(true))
	if got := callForms(t, "Get", field, value.NewString("Expand")); !got.Bool {
		t.Errorf("TextBox Expand = %v, want True", got)
	}
	if got := callForms(t, "Get", grid, value.NewString("Fill")); !got.Bool {
		t.Errorf("GridBox Fill = %v, want True", got)
	}
	if got := callForms(t, "Get", win, value.NewString("Margin")); got.String() != "12x12" {
		t.Errorf("Form Margin = %q, want 12x12", got.String())
	}
	if got := callForms(t, "Get", field, value.NewString("Text")); got.String() != "Ada" {
		t.Errorf("TextBox Text = %q, want Ada", got.String())
	}

	// Radio groups are scoped to their parent container: same group name in
	// different containers must not interfere with one another.
	cb := value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(func([]value.Value) (value.Value, error) {
		return value.NewNone(), nil
	})}
	r1 := callForms(t, "AddRadioButton", hbox, value.NewString("A"), value.NewString("grp"), cb)
	r2 := callForms(t, "AddRadioButton", vbox, value.NewString("B"), value.NewString("grp"), cb)
	r3 := callForms(t, "AddRadioButton", hbox, value.NewString("C"), value.NewString("grp"), cb)
	states := []struct {
		name string
		got  value.Value
		want bool
	}{
		{"r1 (hbox first)", callForms(t, "Get", r1, value.NewString("Checked")), true},
		{"r2 (vbox first)", callForms(t, "Get", r2, value.NewString("Checked")), true},
		{"r3 (hbox second)", callForms(t, "Get", r3, value.NewString("Checked")), false},
	}
	for _, s := range states {
		if s.got.Bool != s.want {
			t.Errorf("%s Checked = %v, want %v", s.name, s.got.Bool, s.want)
		}
	}

	// Destroying a container cleans up its children (including radio groups).
	callForms(t, "Close", hbox)
	if _, err := formsGet([]value.Value{hboxButton, value.NewString("Text")}); err == nil {
		t.Error("destroyed HBox's child handle is still live")
	}
	if _, err := formsGet([]value.Value{r1, value.NewString("Checked")}); err == nil {
		t.Error("destroyed radio handle is still live")
	}
	if got := callForms(t, "Get", label, value.NewString("Text")); got.String() != "Name:" {
		t.Errorf("sibling GridBox label after HBox destroy = %q", got.String())
	}
}

// testFormsGridLayoutMapping checks that logical GridBox properties translate
// into real IUP layout attributes and produce the expected row/column count.
func testFormsGridLayoutMapping(t *testing.T) {
	formsTestSession(t)
	win := callForms(t, "CreateWindow", value.NewString("Grid Mapping"))
	defer callForms(t, "Close", win)
	grid := callForms(t, "AddGridBox", win, value.NewNumeric(2), value.NewNumeric(4))
	callForms(t, "Set", grid, value.NewString("Alignment"), value.NewString("ALEFT:ACENTER"))
	callForms(t, "Set", grid, value.NewString("Fill"), value.NewBoolean(true))
	for _, s := range []string{"A", "B", "C", "D"} {
		callForms(t, "AddLabel", grid, value.NewString(s))
	}
	_, app, _ := currentFormsSession()
	gh, err := handleFromValue(grid)
	if err != nil {
		t.Fatal(err)
	}
	wh, err := handleFromValue(win)
	if err != nil {
		t.Fatal(err)
	}
	// Show maps the native dialog and computes IUP's layout without entering
	// MainLoop, so NUMCOL/NUMLIN become readable.
	if err := app.Show(wh); err != nil {
		t.Fatalf("Show: %v", err)
	}
	want := map[string]string{
		"ORIENTATION":    "HORIZONTAL",
		"NUMDIV":         "2",
		"NUMCOL":         "2",
		"NUMLIN":         "2",
		"GAPCOL":         "4",
		"GAPLIN":         "4",
		"ALIGNMENTCOL":   "ALEFT",
		"ALIGNMENTLIN":   "ACENTER",
		"EXPANDCHILDREN": "YES",
	}
	for attr, expected := range want {
		got, err := app.Get(gh, attr)
		if err != nil || got != expected {
			t.Errorf("GridBox %s = %q, %v; want %q", attr, got, err, expected)
		}
	}
	if got := callForms(t, "Get", grid, value.NewString("Columns")); got.Num != 2 {
		t.Errorf("Columns = %v, want 2", got)
	}
	if got := callForms(t, "Get", grid, value.NewString("Rows")); got.Num != 0 {
		t.Errorf("Rows = %v, want 0", got)
	}
	if got := callForms(t, "Get", grid, value.NewString("Alignment")); got.String() != "ALEFT:ACENTER" {
		t.Errorf("Alignment = %q, want ALEFT:ACENTER", got.String())
	}

	// Rows=N switches GridBox to VERTICAL orientation with NUMDIV=N lines.
	rowWin := callForms(t, "CreateWindow", value.NewString("Grid Rows"))
	defer callForms(t, "Close", rowWin)
	rowGrid := callForms(t, "AddGridBox", rowWin, value.NewNumeric(0))
	callForms(t, "Set", rowGrid, value.NewString("Rows"), value.NewNumeric(2))
	for _, s := range []string{"A", "B", "C", "D"} {
		callForms(t, "AddLabel", rowGrid, value.NewString(s))
	}
	rwh, err := handleFromValue(rowWin)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Show(rwh); err != nil {
		t.Fatalf("Show rowWin: %v", err)
	}
	rh, err := handleFromValue(rowGrid)
	if err != nil {
		t.Fatal(err)
	}
	for attr, expected := range map[string]string{
		"ORIENTATION": "VERTICAL", "NUMDIV": "2", "NUMCOL": "2", "NUMLIN": "2",
	} {
		if got, err := app.Get(rh, attr); err != nil || got != expected {
			t.Errorf("row GridBox %s = %q, %v; want %q", attr, got, err, expected)
		}
	}
	if got := callForms(t, "Get", rowGrid, value.NewString("Rows")); got.Num != 2 {
		t.Errorf("Rows = %v, want 2", got)
	}
	if got := callForms(t, "Get", rowGrid, value.NewString("Columns")); got.Num != 0 {
		t.Errorf("Columns = %v, want 0", got)
	}
}

func testFormsShowStopsFromGoroutine(t *testing.T) {
	formsTestSession(t)
	win := callForms(t, "CreateWindow", value.NewString("Show Test"))
	defer callForms(t, "Close", win)

	done := make(chan error, 1)
	go func() {
		time.Sleep(100 * time.Millisecond)
		_, _ = formsStop(nil)
	}()
	go func() {
		_, err := formsShow([]value.Value{win})
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Show returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Show did not return after Stop")
	}
}
