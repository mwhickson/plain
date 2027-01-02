package modules

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	"plain/pkg/forms"
	"plain/pkg/value"
)

// FormsCallbackExecutor invokes a PLAIN function or closure from a native UI
// event on the IUP/UI thread. The VM supplies the implementation.
type FormsCallbackExecutor func(fn value.Value, args ...value.Value) (value.Value, error)

// FormsSession ties registered GUI callbacks to one VM instance. PLAIN's REPL
// compiles and runs a new VM per session while IUP can only be opened once per
// process, so stale callbacks from an earlier session are ignored rather than
// executed against the wrong bytecode chunk.
type FormsSession struct {
	mu       sync.Mutex
	executor FormsCallbackExecutor
	active   bool
	fault    error
}

var (
	formsMu          sync.Mutex
	formsApp         *forms.App
	formsSession     *FormsSession
	formsNextSession uint64
)

// BeginFormsSession deactivates the previous session and installs a new one.
func BeginFormsSession(executor FormsCallbackExecutor) *FormsSession {
	formsMu.Lock()
	defer formsMu.Unlock()
	if formsSession != nil {
		formsSession.mu.Lock()
		formsSession.active = false
		formsSession.mu.Unlock()
	}
	s := &FormsSession{executor: executor, active: true}
	formsNextSession++
	formsSession = s
	return s
}

// FormsApp returns the singleton forms app used by the Forms module.
func FormsApp() *forms.App {
	formsMu.Lock()
	defer formsMu.Unlock()
	if formsApp == nil {
		formsApp = forms.New(nil)
	}
	return formsApp
}

// currentFormsSession returns the active session and the singleton app.
func currentFormsSession() (*FormsSession, *forms.App, error) {
	formsMu.Lock()
	defer formsMu.Unlock()
	if formsSession == nil {
		return nil, nil, fmt.Errorf("Forms: no active VM session")
	}
	formsSession.mu.Lock()
	active := formsSession.active
	formsSession.mu.Unlock()
	if !active {
		return nil, nil, fmt.Errorf("Forms: callbacks belong to an expired session")
	}
	if formsApp == nil {
		formsApp = forms.New(nil)
	}
	return formsSession, formsApp, nil
}

func (s *FormsSession) recordFault(err error) {
	s.mu.Lock()
	if s.fault == nil {
		s.fault = err
	}
	s.mu.Unlock()
}

func (s *FormsSession) takeFault() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.fault
	s.fault = nil
	return err
}

// invoke calls a PLAIN callback if this session is still active. Runtime errors
// are recorded on the session and stop the UI loop so Forms.Show can surface
// them through normal VM error handling.
func (s *FormsSession) invoke(app *forms.App, fn value.Value, args ...value.Value) (value.Value, error) {
	s.mu.Lock()
	active := s.active && s.executor != nil
	exec := s.executor
	s.mu.Unlock()
	if !active || isNone(fn) {
		return value.NewNone(), nil
	}
	result, err := exec(fn, args...)
	if err != nil {
		s.recordFault(err)
		app.Stop()
	}
	return result, err
}

func isNone(v value.Value) bool {
	return v.Type == value.ValNone || v.Obj == nil && v.Type != value.ValBuiltin
}

// handleFromValue extracts a forms handle from a PLAIN ValHandle.
func handleFromValue(v value.Value) (forms.Handle, error) {
	if v.Type != value.ValHandle {
		return forms.Zero, fmt.Errorf("Forms: expected a Handle, got %s", v.Type)
	}
	h, ok := v.Obj.(forms.Handle)
	if !ok || h == forms.Zero {
		return forms.Zero, fmt.Errorf("Forms: malformed Handle")
	}
	return h, nil
}

func handleValue(h forms.Handle) value.Value {
	return value.Value{Type: value.ValHandle, Obj: h}
}

func argString(args []value.Value, index int, name string) (string, error) {
	if index >= len(args) {
		return "", fmt.Errorf("Forms: missing %s argument", name)
	}
	return args[index].String(), nil
}

func optionalString(args []value.Value, index int, def string) string {
	if index >= len(args) || args[index].Type == value.ValNone {
		return def
	}
	return args[index].String()
}

func callbackArg(args []value.Value, index int) (value.Value, error) {
	if index >= len(args) {
		return value.NewNone(), nil
	}
	fn := args[index]
	switch fn.Type {
	case value.ValFunction, value.ValClosure, value.ValBuiltin:
		return fn, nil
	default:
		return value.NewNone(), fmt.Errorf("Forms: callback argument must be a Function or Closure, got %s", fn.Type)
	}
}

func GetFormsModule() value.Value {
	builtins := map[string]value.BuiltinFunction{
		"CreateWindow":        formsCreateWindow,
		"Show":                formsShow,
		"ShowModal":           formsShowModal,
		"Hide":                formsHide,
		"Close":               formsClose,
		"Stop":                formsStop,
		"AddButton":           formsAddButton,
		"AddTextBox":          formsAddTextBox,
		"AddMultiLineTextBox": formsAddMultiLineTextBox,
		"AddLabel":            formsAddLabel,
		"AddCheckBox":         formsAddCheckBox,
		"AddRadioButton":      formsAddRadioButton,
		"AddDropdown":         formsAddDropdown,
		"AddHBox":             formsAddHBox,
		"AddVBox":             formsAddVBox,
		"AddGridBox":          formsAddGridBox,
		"AddScrollBox":        formsAddScrollBox,
		"SetMenu":             formsSetMenu,
		"Set":                 formsSet,
		"Get":                 formsGet,
		"SetItems":            formsSetItems,
		"On":                  formsOn,
		"OpenFile":            formsOpenFile,
		"SaveFile":            formsSaveFile,
		"Print":               formsPrint,
		"Message":             formsMessage,
		"MessageBox":          formsMessageBox,
		"InputBox":            formsInputBox,
	}

	exports := make(map[string]value.Value, len(builtins))
	for name, fn := range builtins {
		exports[name] = value.Value{Type: value.ValBuiltin, Obj: fn}
	}
	return value.Value{Type: value.ValStruct, Obj: exports}
}

func formsCreateWindow(args []value.Value) (value.Value, error) {
	title, err := argString(args, 0, "title")
	if err != nil {
		return value.NewNone(), err
	}
	width, height := 480, 320
	if len(args) > 1 && args[1].Type == value.ValNumeric {
		width = int(args[1].Num)
	}
	if len(args) > 2 && args[2].Type == value.ValNumeric {
		height = int(args[2].Num)
	}
	_, app, err := currentFormsSession()
	if err != nil {
		return value.NewNone(), err
	}
	if err := app.Init(); err != nil {
		return value.NewNone(), err
	}
	h, err := app.CreateForm(title, nil)
	if err != nil {
		return value.NewNone(), err
	}
	if err := app.SetSize(h, width, height); err != nil {
		app.Destroy(h)
		return value.NewNone(), err
	}
	return handleValue(h), nil
}

func formsShow(args []value.Value) (value.Value, error) {
	return formsRun(args, false)
}

func formsShowModal(args []value.Value) (value.Value, error) {
	return formsRun(args, true)
}

func formsRun(args []value.Value, modal bool) (value.Value, error) {
	if len(args) < 1 {
		return value.NewNone(), fmt.Errorf("Forms: Show requires a window handle")
	}
	h, err := handleFromValue(args[0])
	if err != nil {
		return value.NewNone(), err
	}
	session, app, err := currentFormsSession()
	if err != nil {
		return value.NewNone(), err
	}

	if modal {
		// A real modal popup: blocks until this window is hidden/closed, while
		// keeping the outer main loop (and other windows) alive.
		if _, err := app.Popup(h); err != nil {
			return value.NewNone(), err
		}
	} else {
		if err := app.Show(h); err != nil {
			return value.NewNone(), err
		}
		// Start (or re-enter) the main loop only when not already running.
		if app.LoopLevel() == 0 {
			if _, err := app.Run(); err != nil {
				return value.NewNone(), err
			}
		}
	}
	if fault := session.takeFault(); fault != nil {
		return value.NewNone(), fault
	}
	return value.NewNone(), nil
}

func formsHide(args []value.Value) (value.Value, error) {
	if len(args) < 1 {
		return value.NewNone(), fmt.Errorf("Forms: Hide requires a window handle")
	}
	h, err := handleFromValue(args[0])
	if err != nil {
		return value.NewNone(), err
	}
	_, app, err := currentFormsSession()
	if err != nil {
		return value.NewNone(), err
	}
	if err := app.Hide(h); err != nil {
		return value.NewNone(), err
	}
	return value.NewNone(), nil
}

func formsClose(args []value.Value) (value.Value, error) {
	if len(args) < 1 {
		return value.NewNone(), fmt.Errorf("Forms: Close requires a handle")
	}
	h, err := handleFromValue(args[0])
	if err != nil {
		return value.NewNone(), err
	}
	_, app, err := currentFormsSession()
	if err != nil {
		return value.NewNone(), err
	}
	// Hide a modal dialog before destroying it so an active Popup loop exits
	// cleanly even when Close is called from one of the dialog's callbacks.
	if kind, err := app.Kind(h); err == nil && kind == forms.Form {
		_ = app.Hide(h)
	}
	app.Destroy(h)
	return value.NewNone(), nil
}

func formsStop(args []value.Value) (value.Value, error) {
	_, app, err := currentFormsSession()
	if err != nil {
		return value.NewNone(), err
	}
	app.Stop()
	return value.NewNone(), nil
}

func controlArgs(args []value.Value, name string) (session *FormsSession, app *forms.App, parent forms.Handle, err error) {
	if len(args) < 1 {
		return nil, nil, forms.Zero, fmt.Errorf("Forms: %s requires a parent window", name)
	}
	parent, err = handleFromValue(args[0])
	if err != nil {
		return nil, nil, forms.Zero, err
	}
	session, app, err = currentFormsSession()
	return session, app, parent, err
}

func wireAction(session *FormsSession, app *forms.App, h forms.Handle, fn value.Value, valueKey bool) error {
	if isNone(fn) {
		return nil
	}
	return app.On(h, "ACTION", func(e forms.Event) forms.Action {
		val := e.Value
		if !valueKey {
			val = ""
		}
		_, err := session.invoke(app, fn, handleValue(e.Source), value.NewString(val))
		if err != nil {
			return forms.Veto
		}
		return forms.Continue
	})
}

func formsAddButton(args []value.Value) (value.Value, error) {
	session, app, parent, err := controlArgs(args, "AddButton")
	if err != nil {
		return value.NewNone(), err
	}
	label, err := argString(args, 1, "label")
	if err != nil {
		return value.NewNone(), err
	}
	cb, err := callbackArg(args, 2)
	if err != nil {
		return value.NewNone(), err
	}
	h, err := app.CreateControl(parent, forms.ControlSpec{Kind: forms.Button, Title: label})
	if err != nil {
		return value.NewNone(), err
	}
	if err := wireAction(session, app, h, cb, false); err != nil {
		app.Destroy(h)
		return value.NewNone(), err
	}
	return handleValue(h), nil
}

func formsAddTextBox(args []value.Value) (value.Value, error) {
	return addTextBox(args, false)
}

func formsAddMultiLineTextBox(args []value.Value) (value.Value, error) {
	return addTextBox(args, true)
}

func addTextBox(args []value.Value, multiline bool) (value.Value, error) {
	session, app, parent, err := controlArgs(args, "AddTextBox")
	if err != nil {
		return value.NewNone(), err
	}
	initial := optionalString(args, 1, "")
	cb, err := callbackArg(args, 2)
	if err != nil {
		return value.NewNone(), err
	}
	h, err := app.CreateControl(parent, forms.ControlSpec{
		Kind: forms.TextBox, Value: initial, Multiline: multiline,
	})
	if err != nil {
		return value.NewNone(), err
	}
	if !isNone(cb) {
		if err := app.On(h, "VALUECHANGED", func(e forms.Event) forms.Action {
			_, err := session.invoke(app, cb, handleValue(e.Source), value.NewString(e.Value))
			if err != nil {
				return forms.Veto
			}
			return forms.Continue
		}); err != nil {
			app.Destroy(h)
			return value.NewNone(), err
		}
	}
	return handleValue(h), nil
}

func formsAddLabel(args []value.Value) (value.Value, error) {
	_, app, parent, err := controlArgs(args, "AddLabel")
	if err != nil {
		return value.NewNone(), err
	}
	text, err := argString(args, 1, "text")
	if err != nil {
		return value.NewNone(), err
	}
	h, err := app.CreateControl(parent, forms.ControlSpec{Kind: forms.Label, Title: text})
	if err != nil {
		return value.NewNone(), err
	}
	return handleValue(h), nil
}

func formsAddCheckBox(args []value.Value) (value.Value, error) {
	session, app, parent, err := controlArgs(args, "AddCheckBox")
	if err != nil {
		return value.NewNone(), err
	}
	label, err := argString(args, 1, "label")
	if err != nil {
		return value.NewNone(), err
	}
	cb, err := callbackArg(args, 2)
	if err != nil {
		return value.NewNone(), err
	}
	h, err := app.CreateControl(parent, forms.ControlSpec{Kind: forms.CheckBox, Title: label})
	if err != nil {
		return value.NewNone(), err
	}
	if err := wireAction(session, app, h, cb, true); err != nil {
		app.Destroy(h)
		return value.NewNone(), err
	}
	return handleValue(h), nil
}

func formsAddRadioButton(args []value.Value) (value.Value, error) {
	session, app, parent, err := controlArgs(args, "AddRadioButton")
	if err != nil {
		return value.NewNone(), err
	}
	label, err := argString(args, 1, "label")
	if err != nil {
		return value.NewNone(), err
	}
	group, err := argString(args, 2, "group")
	if err != nil {
		return value.NewNone(), err
	}
	cb, err := callbackArg(args, 3)
	if err != nil {
		return value.NewNone(), err
	}
	h, err := app.CreateControl(parent, forms.ControlSpec{
		Kind: forms.RadioButton, Title: label, Group: group,
	})
	if err != nil {
		return value.NewNone(), err
	}
	if err := wireAction(session, app, h, cb, true); err != nil {
		app.Destroy(h)
		return value.NewNone(), err
	}
	return handleValue(h), nil
}

func formsAddDropdown(args []value.Value) (value.Value, error) {
	session, app, parent, err := controlArgs(args, "AddDropdown")
	if err != nil {
		return value.NewNone(), err
	}
	if len(args) < 2 {
		return value.NewNone(), fmt.Errorf("Forms: AddDropdown requires an items List")
	}
	items, err := stringList(args[1], "items")
	if err != nil {
		return value.NewNone(), err
	}
	cb, err := callbackArg(args, 2)
	if err != nil {
		return value.NewNone(), err
	}
	h, err := app.CreateControl(parent, forms.ControlSpec{Kind: forms.Dropdown, Items: items})
	if err != nil {
		return value.NewNone(), err
	}
	if err := wireAction(session, app, h, cb, true); err != nil {
		app.Destroy(h)
		return value.NewNone(), err
	}
	return handleValue(h), nil
}

func stringList(v value.Value, name string) ([]string, error) {
	list, ok := v.Obj.([]value.Value)
	if v.Type != value.ValList || !ok {
		return nil, fmt.Errorf("Forms: %s must be a List", name)
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, item.String())
	}
	return out, nil
}

func formsAddHBox(args []value.Value) (value.Value, error) {
	return addContainer(args, forms.HBox)
}

func formsAddVBox(args []value.Value) (value.Value, error) {
	return addContainer(args, forms.VBox)
}

func formsAddGridBox(args []value.Value) (value.Value, error) {
	return addContainer(args, forms.GridBox)
}

func formsAddScrollBox(args []value.Value) (value.Value, error) {
	return addContainer(args, forms.ScrollBox)
}

// addContainer creates a layout container under a window or another container:
//
//	AddHBox(parent [, gap])
//	AddVBox(parent [, gap])
//	AddGridBox(parent [, columns [, gap]])
func addContainer(args []value.Value, kind forms.Kind) (value.Value, error) {
	_, app, parent, err := controlArgs(args, "Add"+string(kind))
	if err != nil {
		return value.NewNone(), err
	}
	spec := forms.ContainerSpec{Kind: kind}
	if kind == forms.GridBox {
		if len(args) > 1 && args[1].Type == value.ValNumeric {
			spec.Columns = int(args[1].Num)
		}
		if len(args) > 2 && args[2].Type == value.ValNumeric {
			spec.Gap = int(args[2].Num)
		}
	} else if len(args) > 1 && args[1].Type == value.ValNumeric {
		spec.Gap = int(args[1].Num)
	}
	h, err := app.CreateContainer(parent, spec)
	if err != nil {
		return value.NewNone(), err
	}
	return handleValue(h), nil
}

func formsSetMenu(args []value.Value) (value.Value, error) {
	if len(args) < 2 {
		return value.NewNone(), fmt.Errorf("Forms: SetMenu requires a window and a menu List")
	}
	h, err := handleFromValue(args[0])
	if err != nil {
		return value.NewNone(), err
	}
	session, app, err := currentFormsSession()
	if err != nil {
		return value.NewNone(), err
	}
	menu, err := parseMenu(session, app, args[1])
	if err != nil {
		return value.NewNone(), err
	}
	if err := app.SetMenu(h, menu); err != nil {
		return value.NewNone(), err
	}
	return value.NewNone(), nil
}

// parseMenu converts PLAIN's nested List menu description into forms.MenuItem:
//
//	["File", [ ["Open...", OnOpen], ["-"], ["Exit", OnExit] ]]   (submenu)
//	["About", OnAbout]                                          (leaf action)
//	["-"]                                                       (separator)
func parseMenu(session *FormsSession, app *forms.App, v value.Value) ([]forms.MenuItem, error) {
	entries, err := valueList(v, "menu")
	if err != nil {
		return nil, err
	}
	items := make([]forms.MenuItem, 0, len(entries))
	for i, entry := range entries {
		fields, err := valueList(entry, fmt.Sprintf("menu entry %d", i+1))
		if err != nil {
			return nil, err
		}
		if len(fields) == 0 || fields[0].Type != value.ValString {
			return nil, fmt.Errorf("Forms: menu entry %d must begin with a String title", i+1)
		}
		title := fields[0].Str
		if title == "-" {
			items = append(items, forms.MenuItem{Title: "-"})
			continue
		}
		if len(fields) < 2 {
			return nil, fmt.Errorf("Forms: menu entry %q needs children or an Action", title)
		}
		if fields[1].Type == value.ValList {
			children, err := parseMenu(session, app, fields[1])
			if err != nil {
				return nil, err
			}
			items = append(items, forms.MenuItem{Title: title, Children: children})
			continue
		}
		cb, err := callbackArg([]value.Value{fields[1]}, 0)
		if err != nil {
			return nil, fmt.Errorf("Forms: menu entry %q: %w", title, err)
		}
		action := cb
		items = append(items, forms.MenuItem{
			Title: title,
			Action: func() {
				_, _ = session.invoke(app, action)
			},
		})
	}
	return items, nil
}

func valueList(v value.Value, name string) ([]value.Value, error) {
	list, ok := v.Obj.([]value.Value)
	if v.Type != value.ValList || !ok {
		return nil, fmt.Errorf("Forms: %s must be a List", name)
	}
	return list, nil
}

var booleanProperties = map[string]bool{
	"checked":  true,
	"enabled":  true,
	"readonly": true,
	"expand":   true,
	"fill":     true,
}

var numericProperties = map[string]bool{
	"gap":      true,
	"columns":  true,
	"rows":     true,
	"selected": true,
}

func normalizeProperty(key string) (string, bool) {
	name := strings.ToLower(strings.TrimSpace(key))
	switch name {
	case "text", "title", "caption", "value", "size", "minsize", "rastersize", "margin", "alignment", "scrollbar",
		"checked", "enabled", "active", "readonly", "expand", "fill",
		"gap", "columns", "rows", "selected":
		return name, true
	}
	return name, false
}

func formsSet(args []value.Value) (value.Value, error) {
	if len(args) < 3 {
		return value.NewNone(), fmt.Errorf("Forms: Set requires handle, property, and value")
	}
	h, err := handleFromValue(args[0])
	if err != nil {
		return value.NewNone(), err
	}
	// Uppercase raw attribute names are accepted as a backend escape hatch.
	// Check them before normalization so e.g. "SIZE" on a TextBox is not
	// folded into the normalized "size" property (which only applies to Forms).
	raw := args[1].String()
	var prop string
	if isUpperAttribute(raw) {
		prop = raw
	} else {
		var ok bool
		prop, ok = normalizeProperty(raw)
		if !ok {
			return value.NewNone(), fmt.Errorf("Forms: unknown property %q", raw)
		}
	}
	_, app, err := currentFormsSession()
	if err != nil {
		return value.NewNone(), err
	}
	val := args[2].String()
	if booleanProperties[prop] {
		switch args[2].Type {
		case value.ValBoolean:
			if args[2].Bool {
				val = "YES"
			} else {
				val = "NO"
			}
		case value.ValNumeric:
			if args[2].Num != 0 {
				val = "YES"
			} else {
				val = "NO"
			}
		default:
			switch strings.ToUpper(val) {
			case "YES", "TRUE", "1", "ON":
				val = "YES"
			case "NO", "FALSE", "0", "OFF":
				val = "NO"
			default:
				return value.NewNone(), fmt.Errorf("Forms: %s expects a Boolean", prop)
			}
		}
	}
	if numericProperties[prop] && args[2].Type == value.ValNumeric {
		val = strconv.Itoa(int(args[2].Num))
	}
	if prop == "selected" {
		prop = "VALUE"
	}
	if err := app.Set(h, prop, val); err != nil {
		return value.NewNone(), err
	}
	return value.NewNone(), nil
}

func isUpperAttribute(key string) bool {
	if key == "" {
		return false
	}
	for _, r := range key {
		if !((r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
			return false
		}
	}
	return true
}

func formsGet(args []value.Value) (value.Value, error) {
	if len(args) < 2 {
		return value.NewNone(), fmt.Errorf("Forms: Get requires handle and property")
	}
	h, err := handleFromValue(args[0])
	if err != nil {
		return value.NewNone(), err
	}
	key := args[1].String()
	var prop string
	if isUpperAttribute(key) {
		prop = key
	} else {
		var ok bool
		prop, ok = normalizeProperty(key)
		if !ok {
			return value.NewNone(), fmt.Errorf("Forms: unknown property %q", key)
		}
	}
	_, app, err := currentFormsSession()
	if err != nil {
		return value.NewNone(), err
	}
	lookup := prop
	if prop == "selected" {
		lookup = "VALUE"
	}
	raw, err := app.Get(h, lookup)
	if err != nil {
		return value.NewNone(), err
	}
	if booleanProperties[prop] {
		return value.NewBoolean(raw == "YES"), nil
	}
	if numericProperties[prop] {
		n, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			n = 0
		}
		return value.NewNumeric(n), nil
	}
	return value.NewString(raw), nil
}

func formsSetItems(args []value.Value) (value.Value, error) {
	if len(args) < 2 {
		return value.NewNone(), fmt.Errorf("Forms: SetItems requires a handle and a List")
	}
	h, err := handleFromValue(args[0])
	if err != nil {
		return value.NewNone(), err
	}
	items, err := stringList(args[1], "items")
	if err != nil {
		return value.NewNone(), err
	}
	_, app, err := currentFormsSession()
	if err != nil {
		return value.NewNone(), err
	}
	if err := app.SetItems(h, items); err != nil {
		return value.NewNone(), err
	}
	return value.NewNone(), nil
}

func formsOn(args []value.Value) (value.Value, error) {
	if len(args) < 3 {
		return value.NewNone(), fmt.Errorf("Forms: On requires handle, event, and callback")
	}
	h, err := handleFromValue(args[0])
	if err != nil {
		return value.NewNone(), err
	}
	event := strings.ToLower(args[1].String())
	cb, err := callbackArg(args, 2)
	if err != nil {
		return value.NewNone(), err
	}
	session, app, err := currentFormsSession()
	if err != nil {
		return value.NewNone(), err
	}
	switch event {
	case "click", "action":
		return value.NewNone(), wireAction(session, app, h, cb, true)
	case "change", "valuechanged":
		return value.NewNone(), app.On(h, "VALUECHANGED", func(e forms.Event) forms.Action {
			_, err := session.invoke(app, cb, handleValue(e.Source), value.NewString(e.Value))
			if err != nil {
				return forms.Veto
			}
			return forms.Continue
		})
	case "close":
		return value.NewNone(), app.On(h, "CLOSE", func(e forms.Event) forms.Action {
			res, err := session.invoke(app, cb, handleValue(e.Source))
			if err != nil || (res.Type == value.ValBoolean && !res.Bool) {
				return forms.Veto
			}
			return forms.Continue
		})
	case "postmessage":
		return value.NewNone(), app.On(h, "POSTMESSAGE", func(e forms.Event) forms.Action {
			_, err := session.invoke(app, cb, handleValue(e.Source), value.NewString(e.Value))
			if err != nil {
				return forms.Veto
			}
			return forms.Continue
		})
	default:
		return value.NewNone(), fmt.Errorf("Forms: unknown event %q", args[1].String())
	}
}

func resultStruct(accepted bool, key, text string) value.Value {
	return value.Value{
		Type: value.ValStruct,
		Obj: map[string]value.Value{
			"Accepted": value.NewBoolean(accepted),
			key:        value.NewString(text),
		},
	}
}

func formsOpenFile(args []value.Value) (value.Value, error) {
	_, app, err := currentFormsSession()
	if err != nil {
		return value.NewNone(), err
	}
	title := optionalString(args, 0, "")
	filter := optionalString(args, 1, "")
	res, err := app.OpenFile(title, filter)
	if err != nil {
		return value.NewNone(), err
	}
	return resultStruct(res.Accepted, "Path", res.Path), nil
}

func formsSaveFile(args []value.Value) (value.Value, error) {
	_, app, err := currentFormsSession()
	if err != nil {
		return value.NewNone(), err
	}
	def := optionalString(args, 0, "")
	title := optionalString(args, 1, "")
	filter := optionalString(args, 2, "")
	res, err := app.SaveFile(def, title, filter)
	if err != nil {
		return value.NewNone(), err
	}
	return resultStruct(res.Accepted, "Path", res.Path), nil
}

func formsPrint(args []value.Value) (value.Value, error) {
	_, app, err := currentFormsSession()
	if err != nil {
		return value.NewNone(), err
	}
	if err := app.Print(optionalString(args, 0, "")); err != nil {
		return value.NewNone(), err
	}
	return value.NewNone(), nil
}

func formsMessage(args []value.Value) (value.Value, error) {
	title, err := argString(args, 0, "title")
	if err != nil {
		return value.NewNone(), err
	}
	text, err := argString(args, 1, "text")
	if err != nil {
		return value.NewNone(), err
	}
	_, app, err := currentFormsSession()
	if err != nil {
		return value.NewNone(), err
	}
	app.Message(title, text)
	return value.NewNone(), nil
}

func normalizeButtons(s string) (forms.MessageBoxButtons, error) {
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), "_", "")) {
	case "ok":
		return forms.OK, nil
	case "okcancel":
		return forms.OKCancel, nil
	case "yesno":
		return forms.YesNo, nil
	case "yesnocancel":
		return forms.YesNoCancel, nil
	default:
		return "", fmt.Errorf("Forms: unknown MessageBox buttons %q", s)
	}
}

func normalizeIcon(s string) (forms.MessageBoxIcon, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "message":
		return forms.IconMessage, nil
	case "error":
		return forms.IconError, nil
	case "warning":
		return forms.IconWarning, nil
	case "question":
		return forms.IconQuestion, nil
	case "info", "information":
		return forms.IconInfo, nil
	default:
		return "", fmt.Errorf("Forms: unknown MessageBox icon %q", s)
	}
}

func formsMessageBox(args []value.Value) (value.Value, error) {
	title, err := argString(args, 0, "title")
	if err != nil {
		return value.NewNone(), err
	}
	text, err := argString(args, 1, "text")
	if err != nil {
		return value.NewNone(), err
	}
	buttons, err := normalizeButtons(optionalString(args, 2, "OK"))
	if err != nil {
		return value.NewNone(), err
	}
	icon, err := normalizeIcon(optionalString(args, 3, "Message"))
	if err != nil {
		return value.NewNone(), err
	}
	_, app, err := currentFormsSession()
	if err != nil {
		return value.NewNone(), err
	}
	response, err := app.MessageBox(title, text, buttons, icon)
	if err != nil {
		return value.NewNone(), err
	}
	return value.NewString(string(response)), nil
}

func formsInputBox(args []value.Value) (value.Value, error) {
	title, err := argString(args, 0, "title")
	if err != nil {
		return value.NewNone(), err
	}
	prompt, err := argString(args, 1, "prompt")
	if err != nil {
		return value.NewNone(), err
	}
	initial := optionalString(args, 2, "")
	maxLength := 256
	if len(args) > 3 && args[3].Type == value.ValNumeric && args[3].Num > 0 {
		maxLength = int(args[3].Num)
	}
	_, app, err := currentFormsSession()
	if err != nil {
		return value.NewNone(), err
	}
	res, err := app.InputBox(title, prompt, initial, maxLength)
	if err != nil {
		return value.NewNone(), err
	}
	return resultStruct(res.Accepted, "Text", res.Text), nil
}
