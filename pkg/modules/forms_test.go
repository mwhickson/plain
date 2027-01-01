package modules

import (
	"errors"
	"fmt"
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
	testFormsUppercaseAttributes(t)
	testFormsMenuAndEventCallbacks(t)
	testFormsLayoutContainers(t)
	testFormsGridLayoutMapping(t)
	testFormsShowStopsFromGoroutine(t)
	testFormsShowReturnsWhenLastWindowHidden(t)
	testFormsModalLifecycle(t)
	testFormsNestedModalLifecycle(t)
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

// Uppercase backend attribute names must survive Forms.Get/Set normalization
// so attributes like SIZE on a TextBox or VISIBLE on a Form remain reachable.
func testFormsUppercaseAttributes(t *testing.T) {
	formsTestSession(t)
	win := callForms(t, "CreateWindow", value.NewString("Raw Attributes"))
	defer callForms(t, "Close", win)
	multi := callForms(t, "AddMultiLineTextBox", win, value.NewString(""))

	callForms(t, "Set", multi, value.NewString("SIZE"), value.NewString("72x12"))
	if got := callForms(t, "Get", multi, value.NewString("SIZE")); got.String() != "72x12" {
		t.Errorf("MultiLine SIZE = %q, want 72x12", got.String())
	}
	if got := callForms(t, "Get", win, value.NewString("VISIBLE")); got.String() != "NO" {
		t.Errorf("Form VISIBLE before Show = %q, want NO", got.String())
	}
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
	_, app, _ := currentFormsSession()

	// MainLoop must run on the locked UI thread; Stop is safe from a worker.
	go func() {
		time.Sleep(100 * time.Millisecond)
		_, _ = formsStop(nil)
	}()
	if _, err := formsShow([]value.Value{win}); err != nil {
		t.Fatalf("Show returned error: %v", err)
	}
	if got := app.LoopLevel(); got != 0 {
		t.Errorf("LoopLevel after Stop = %d, want 0", got)
	}
}

// testFormsShowReturnsWhenLastWindowHidden verifies that allowing the last
// visible window's CLOSE event ends the main loop without an explicit Stop.
func testFormsShowReturnsWhenLastWindowHidden(t *testing.T) {
	formsTestSession(t)
	win := callForms(t, "CreateWindow", value.NewString("Last Window"))
	defer callForms(t, "Close", win)
	h, _ := handleFromValue(win)
	_, app, _ := currentFormsSession()

	// Deliver a native-style close on the UI thread via POSTMESSAGE "CLOSE".
	if err := app.On(h, "POSTMESSAGE", func(forms.Event) forms.Action {
		return forms.Continue
	}); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		app.Post(h, "CLOSE")
	}()
	if _, err := formsShow([]value.Value{win}); err != nil {
		t.Fatalf("Show returned error: %v", err)
	}
	if got := app.LoopLevel(); got != 0 {
		t.Errorf("LoopLevel after last window closed = %d, want 0", got)
	}
	if vis, err := app.Get(h, "VISIBLE"); err != nil || vis != "NO" {
		t.Errorf("VISIBLE after CLOSE = %q, %v; want NO", vis, err)
	}
}

// testFormsModalLifecycle verifies that ShowModal runs a popup loop on the
// calling (UI) thread, returns when the modal is hidden, and leaves the outer
// main loop and other windows alive. PostMessage delivers the dismissal from a
// worker goroutine onto the UI thread.
func testFormsModalLifecycle(t *testing.T) {
	formsTestSession(t)
	_, app, err := currentFormsSession()
	if err != nil {
		t.Fatal(err)
	}
	mainWin := callForms(t, "CreateWindow", value.NewString("Main Lifecycle"))
	defer callForms(t, "Close", mainWin)
	mh, _ := handleFromValue(mainWin)
	if err := app.Show(mh); err != nil {
		t.Fatalf("Show(main): %v", err)
	}

	modalWin := callForms(t, "CreateWindow", value.NewString("Modal Lifecycle"))
	defer callForms(t, "Close", modalWin)
	dh, _ := handleFromValue(modalWin)

	var payload string
	if err := app.On(dh, "POSTMESSAGE", func(e forms.Event) forms.Action {
		payload = e.Value
		_ = app.Hide(dh)
		return forms.Continue
	}); err != nil {
		t.Fatal(err)
	}

	go func() {
		time.Sleep(100 * time.Millisecond)
		app.Post(dh, "hide-modal")
	}()

	if _, err := formsShowModal([]value.Value{modalWin}); err != nil {
		t.Fatalf("ShowModal returned error: %v", err)
	}
	if payload != "hide-modal" {
		t.Errorf("modal POSTMESSAGE payload = %q, want %q", payload, "hide-modal")
	}
	if got := app.LoopLevel(); got != 0 {
		t.Errorf("LoopLevel after modal = %d, want 0", got)
	}
	if _, err := app.Kind(mh); err != nil {
		t.Errorf("main window should remain live after modal: %v", err)
	}
	if _, err := app.Kind(dh); err != nil {
		t.Errorf("modal window should remain live after Hide: %v", err)
	}
	if vis, err := app.Get(dh, "VISIBLE"); err != nil || vis != "NO" {
		t.Errorf("modal VISIBLE after Hide = %q, %v; want NO", vis, err)
	}
	_ = app.Hide(mh)
}

// testFormsNestedModalLifecycle checks that a modal opened from inside another
// modal's UI callback pumps its own event loop and returns cleanly.
func testFormsNestedModalLifecycle(t *testing.T) {
	formsTestSession(t)
	_, app, err := currentFormsSession()
	if err != nil {
		t.Fatal(err)
	}
	mainWin := callForms(t, "CreateWindow", value.NewString("Main Nested"))
	defer callForms(t, "Close", mainWin)
	mh, _ := handleFromValue(mainWin)
	if err := app.Show(mh); err != nil {
		t.Fatalf("Show(main): %v", err)
	}

	outerWin := callForms(t, "CreateWindow", value.NewString("Outer Modal"))
	defer callForms(t, "Close", outerWin)
	oh, _ := handleFromValue(outerWin)

	innerReady := make(chan forms.Handle, 1)
	var innerHandle forms.Handle
	if err := app.On(oh, "POSTMESSAGE", func(e forms.Event) forms.Action {
		inner := callForms(t, "CreateWindow", value.NewString("Inner Modal"))
		ih, _ := handleFromValue(inner)
		innerHandle = ih
		if err := app.On(ih, "POSTMESSAGE", func(forms.Event) forms.Action {
			_ = app.Hide(ih)
			return forms.Continue
		}); err != nil {
			t.Error(err)
		}
		innerReady <- ih
		if _, err := formsShowModal([]value.Value{inner}); err != nil {
			t.Error(err)
		}
		_ = app.Hide(oh)
		return forms.Continue
	}); err != nil {
		t.Fatal(err)
	}

	go func() {
		time.Sleep(100 * time.Millisecond)
		app.Post(oh, "open-inner")
		ih := <-innerReady
		time.Sleep(100 * time.Millisecond)
		app.Post(ih, "hide-inner")
	}()

	if _, err := formsShowModal([]value.Value{outerWin}); err != nil {
		t.Fatalf("outer ShowModal returned error: %v", err)
	}
	if innerHandle == forms.Zero {
		t.Fatal("nested modal was never created")
	}
	defer app.Destroy(innerHandle)
	if vis, err := app.Get(innerHandle, "VISIBLE"); err != nil || vis != "NO" {
		t.Errorf("inner modal VISIBLE = %q, %v; want NO", vis, err)
	}
	if vis, err := app.Get(oh, "VISIBLE"); err != nil || vis != "NO" {
		t.Errorf("outer modal VISIBLE = %q, %v; want NO", vis, err)
	}
	if _, err := app.Kind(mh); err != nil {
		t.Errorf("main window should remain live after nested modals: %v", err)
	}
	_ = app.Hide(mh)
}

// fakeFormsBackend implements the subset of forms.Backend exercised by the
// lifecycle builtins, allowing deterministic tests without a display.
type fakeFormsBackend struct {
	forms.Backend
	next         forms.Handle
	kinds        map[forms.Handle]forms.Kind
	events       map[forms.Handle]map[string]forms.EventFunc
	loop         int
	shows        int
	popups       int
	runs         int
	hides        int
	destroys     int
	stops        int
	messageBoxes int
	inputBoxes   int
	openFiles    int
	saveFiles    int
	onPopup      func()
}

func newFakeFormsBackend() *fakeFormsBackend {
	return &fakeFormsBackend{
		kinds:  make(map[forms.Handle]forms.Kind),
		events: make(map[forms.Handle]map[string]forms.EventFunc),
	}
}

func (f *fakeFormsBackend) Init() error { return nil }
func (f *fakeFormsBackend) CreateForm(title string, menu []forms.MenuItem) (forms.Handle, error) {
	f.next++
	f.kinds[f.next] = forms.Form
	return f.next, nil
}
func (f *fakeFormsBackend) SetSize(forms.Handle, int, int) error { return nil }
func (f *fakeFormsBackend) Show(forms.Handle) error              { f.shows++; return nil }
func (f *fakeFormsBackend) Popup(forms.Handle) (int, error) {
	f.popups++
	if f.onPopup != nil {
		f.onPopup()
	}
	return 0, nil
}
func (f *fakeFormsBackend) Hide(forms.Handle) error { f.hides++; return nil }
func (f *fakeFormsBackend) Run() (int, error)       { f.runs++; return 0, nil }
func (f *fakeFormsBackend) LoopLevel() int          { return f.loop }
func (f *fakeFormsBackend) Stop()                   { f.stops++; f.loop = 0 }
func (f *fakeFormsBackend) Destroy(h forms.Handle) {
	f.destroys++
	delete(f.kinds, h)
}
func (f *fakeFormsBackend) Kind(h forms.Handle) (forms.Kind, error) {
	k, ok := f.kinds[h]
	if !ok {
		return "", fmt.Errorf("forms: invalid handle %d", h)
	}
	return k, nil
}
func (f *fakeFormsBackend) On(h forms.Handle, event string, fn forms.EventFunc) error {
	if f.events[h] == nil {
		f.events[h] = make(map[string]forms.EventFunc)
	}
	f.events[h][event] = fn
	return nil
}
func (f *fakeFormsBackend) Handler(h forms.Handle, event string) (forms.EventFunc, error) {
	return f.events[h][event], nil
}
func (f *fakeFormsBackend) MessageBox(title, text string, buttons forms.MessageBoxButtons, icon forms.MessageBoxIcon) (forms.MessageBoxResponse, error) {
	f.messageBoxes++
	return forms.ResponseYes, nil
}
func (f *fakeFormsBackend) InputBox(title, prompt, initial string, maxLength int) (forms.InputResult, error) {
	f.inputBoxes++
	return forms.InputResult{Accepted: true, Text: "dialog result"}, nil
}
func (f *fakeFormsBackend) OpenFile(title, filter string) (forms.DialogResult, error) {
	f.openFiles++
	return forms.DialogResult{Accepted: true, Path: "/tmp/opened.json"}, nil
}
func (f *fakeFormsBackend) SaveFile(def, title, filter string) (forms.DialogResult, error) {
	f.saveFiles++
	return forms.DialogResult{Accepted: true, Path: "/tmp/saved.json"}, nil
}

// TestFormsLifecycleContract verifies the window lifecycle builtins against a
// fake backend: Show enters the loop only once, ShowModal uses Popup instead of
// Run, Hide/Close destroy cleanly, and callback faults surface to the VM.
func TestFormsLifecycleContract(t *testing.T) {
	var closeResult value.Value = value.NewBoolean(true)
	var closeErr error
	BeginFormsSession(func(fn value.Value, args ...value.Value) (value.Value, error) {
		return closeResult, closeErr
	})
	fake := newFakeFormsBackend()
	formsMu.Lock()
	prev := formsApp
	formsApp = forms.New(fake)
	formsMu.Unlock()
	defer func() {
		formsMu.Lock()
		formsApp = prev
		formsMu.Unlock()
	}()

	win := callForms(t, "CreateWindow", value.NewString("Fake"))
	h, _ := handleFromValue(win)
	if fake.shows != 0 || fake.runs != 0 || fake.popups != 0 {
		t.Fatalf("CreateWindow started UI: shows=%d runs=%d popups=%d", fake.shows, fake.runs, fake.popups)
	}

	callForms(t, "Show", win)
	if fake.shows != 1 || fake.runs != 1 {
		t.Fatalf("first Show: shows=%d runs=%d; want 1, 1", fake.shows, fake.runs)
	}
	// Re-entrant Show while the loop is active must not start a second loop.
	fake.loop = 1
	callForms(t, "Show", win)
	if fake.shows != 2 || fake.runs != 1 {
		t.Fatalf("re-entrant Show: shows=%d runs=%d; want 2, 1", fake.shows, fake.runs)
	}

	callForms(t, "ShowModal", win)
	if fake.popups != 1 || fake.runs != 1 {
		t.Fatalf("ShowModal: popups=%d runs=%d; want 1, 1", fake.popups, fake.runs)
	}

	// A fault recorded by a UI callback surfaces from ShowModal.
	session, _, _ := currentFormsSession()
	session.recordFault(errors.New("callback failed"))
	if _, err := formsShowModal([]value.Value{win}); err == nil || err.Error() != "callback failed" {
		t.Errorf("ShowModal fault = %v, want callback failed", err)
	}

	callForms(t, "Hide", win)
	if fake.hides != 1 {
		t.Errorf("Hide calls = %d, want 1", fake.hides)
	}

	cb := value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(func([]value.Value) (value.Value, error) {
		return value.NewNone(), nil
	})}
	callForms(t, "On", win, value.NewString("Close"), cb)
	_, app, _ := currentFormsSession()
	closeResult = value.NewBoolean(false)
	if act, err := app.Fire(h, "CLOSE", ""); err != nil || act != forms.Veto {
		t.Errorf("Close returning False = %v, %v; want Veto", act, err)
	}
	closeResult = value.NewBoolean(true)
	if act, err := app.Fire(h, "CLOSE", ""); err != nil || act != forms.Continue {
		t.Errorf("Close returning True = %v, %v; want Continue", act, err)
	}
	closeErr = errors.New("bad callback")
	if act, err := app.Fire(h, "CLOSE", ""); err != nil || act != forms.Veto {
		t.Errorf("Close returning error = %v, %v; want Veto", act, err)
	}
	if fake.stops != 1 {
		t.Errorf("callback fault should stop the UI loop: stops=%d, want 1", fake.stops)
	}
	closeErr = nil
	fake.stops = 0

	callForms(t, "Close", win)
	if fake.hides != 2 || fake.destroys != 1 {
		t.Errorf("Close: hides=%d destroys=%d; want 2, 1", fake.hides, fake.destroys)
	}
	if _, err := app.Kind(h); err == nil {
		t.Error("closed window is still live")
	}

	callForms(t, "Stop")
	if fake.stops != 1 || fake.loop != 0 {
		t.Errorf("Stop: stops=%d loop=%d; want 1, 0", fake.stops, fake.loop)
	}
}

// TestFormsDialogsInsideModalCallback verifies that native dialog builtins can
// be invoked while a modal Popup is running, and that closing a handle twice or
// closing a control handle is safe.
func TestFormsDialogsInsideModalCallback(t *testing.T) {
	fake := newFakeFormsBackend()
	formsMu.Lock()
	prev := formsApp
	formsApp = forms.New(fake)
	formsMu.Unlock()
	defer func() {
		formsMu.Lock()
		formsApp = prev
		formsMu.Unlock()
	}()

	var dialogErr error
	callback := value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(func([]value.Value) (value.Value, error) {
		if got, err := formsMessageBox([]value.Value{
			value.NewString("Confirm"), value.NewString("Continue?"), value.NewString("YesNo"),
		}); err != nil || got.String() != "Yes" {
			dialogErr = fmt.Errorf("MessageBox = %q, %v", got.String(), err)
		}
		if got, err := formsInputBox([]value.Value{value.NewString("Prompt"), value.NewString("Value:")}); err != nil || got.Obj.(map[string]value.Value)["Text"].String() != "dialog result" {
			dialogErr = fmt.Errorf("InputBox = %v, %v", got, err)
		}
		if got, err := formsOpenFile([]value.Value{value.NewString("Open")}); err != nil || got.Obj.(map[string]value.Value)["Path"].String() != "/tmp/opened.json" {
			dialogErr = fmt.Errorf("OpenFile = %v, %v", got, err)
		}
		if got, err := formsSaveFile([]value.Value{value.NewString("a.json"), value.NewString("Save")}); err != nil || got.Obj.(map[string]value.Value)["Path"].String() != "/tmp/saved.json" {
			dialogErr = fmt.Errorf("SaveFile = %v, %v", got, err)
		}
		return value.NewNone(), nil
	})}
	session := BeginFormsSession(func(fn value.Value, args ...value.Value) (value.Value, error) {
		builtin, ok := fn.Obj.(value.BuiltinFunction)
		if !ok {
			return value.NewNone(), fmt.Errorf("malformed callback")
		}
		return builtin(args)
	})
	fake.onPopup = func() {
		_, _, _ = currentFormsSession()
		if _, err := session.invoke(formsApp, callback); err != nil {
			dialogErr = err
		}
	}

	win := callForms(t, "CreateWindow", value.NewString("Dialogs In Modal"))
	if _, err := formsShowModal([]value.Value{win}); err != nil {
		t.Fatalf("ShowModal: %v", err)
	}
	if dialogErr != nil {
		t.Fatal(dialogErr)
	}
	if fake.messageBoxes != 1 || fake.inputBoxes != 1 || fake.openFiles != 1 || fake.saveFiles != 1 {
		t.Errorf("dialog counts = %d/%d/%d/%d, want 1 each", fake.messageBoxes, fake.inputBoxes, fake.openFiles, fake.saveFiles)
	}

	// Closing the same window twice must not panic or leave it live.
	callForms(t, "Close", win)
	callForms(t, "Close", win)
	h, _ := handleFromValue(win)
	if _, err := formsApp.Kind(h); err == nil {
		t.Error("double-closed window is still live")
	}
}
