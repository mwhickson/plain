package modules

import (
	"testing"
	"time"

	"plain/pkg/forms"
	"plain/pkg/value"
)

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

func TestFormsWidgetsAndProperties(t *testing.T) {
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

func TestFormsMenuAndEventCallbacks(t *testing.T) {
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

func TestFormsShowStopsFromGoroutine(t *testing.T) {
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
