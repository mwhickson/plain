// Package forms defines the small, backend-neutral windowing API that the
// iup-go spike validates. No IUP types cross this boundary.
package forms

import (
	"fmt"
	"sort"
	"sync"
)

// Handle is an opaque reference to a form or control. It is intentionally a
// plain value so a future PLAIN implementation can pass it by value.
type Handle uint64

const Zero Handle = 0

// Kind identifies a control to create.
type Kind string

const (
	Form        Kind = "Form"
	HBox        Kind = "HBox"
	VBox        Kind = "VBox"
	GridBox     Kind = "GridBox"
	ScrollBox   Kind = "ScrollBox"
	Label       Kind = "Label"
	Button      Kind = "Button"
	TextBox     Kind = "TextBox"
	Dropdown    Kind = "Dropdown"
	RadioButton Kind = "RadioButton"
	CheckBox    Kind = "CheckBox"
)

// IsContainer reports whether a kind can hold child controls or containers.
func IsContainer(kind Kind) bool {
	switch kind {
	case Form, HBox, VBox, GridBox, ScrollBox:
		return true
	}
	return false
}

// ContainerSpec describes a layout container.
type ContainerSpec struct {
	Kind    Kind   // HBox, VBox, or GridBox
	Gap     int    // spacing between children, in pixels
	Margin  string // optional "WxH" margin
	Columns int    // GridBox column count (0 = let IUP infer)
	Rows    int    // GridBox row count (0 = let IUP infer)
	Expand  bool   // expand to fill the parent container
}

// ControlSpec describes one control; unused fields are ignored per kind.
type ControlSpec struct {
	Kind      Kind
	Title     string
	Value     string
	Items     []string // Dropdown
	Multiline bool     // TextBox
	Checked   bool     // CheckBox / RadioButton
	Group     string   // RadioButton: exclusive group name
}

// MenuItem is a leaf action or a submenu when Children is non-empty.
type MenuItem struct {
	Title    string
	Action   func()
	Children []MenuItem
}

// Event carries a callback invocation from the UI thread.
type Event struct {
	Source Handle
	Name   string
	Value  string
}

// Action is the callback's decision, mapped to the backend's return code.
type Action int

const (
	Continue Action = iota // let the backend apply its default behavior
	Veto                   // cancel/veto the action (e.g. window close)
	Close                  // explicitly close/quit
)

// EventFunc handles a widget event. Callbacks always run on the UI thread.
type EventFunc func(Event) Action

// DialogResult is the outcome of a native file or print dialog.
type DialogResult struct {
	Path     string
	Accepted bool
}

// MessageBoxButtons selects the button set for a native message box.
type MessageBoxButtons string

const (
	OK          MessageBoxButtons = "OK"
	OKCancel    MessageBoxButtons = "OKCANCEL"
	YesNo       MessageBoxButtons = "YESNO"
	YesNoCancel MessageBoxButtons = "YESNOCANCEL"
)

// MessageBoxIcon selects the icon for a native message box.
type MessageBoxIcon string

const (
	IconMessage  MessageBoxIcon = "MESSAGE"
	IconError    MessageBoxIcon = "ERROR"
	IconWarning  MessageBoxIcon = "WARNING"
	IconQuestion MessageBoxIcon = "QUESTION"
	IconInfo     MessageBoxIcon = "INFORMATION"
)

// MessageBoxResponse names the button the user pressed.
type MessageBoxResponse string

const (
	ResponseOK     MessageBoxResponse = "OK"
	ResponseCancel MessageBoxResponse = "Cancel"
	ResponseYes    MessageBoxResponse = "Yes"
	ResponseNo     MessageBoxResponse = "No"
)

// InputResult is the outcome of a simple single-line input dialog.
type InputResult struct {
	Text     string
	Accepted bool
}

// Backend is the only extension point; iupBackend implements it.
type Backend interface {
	Init() error
	CreateForm(title string, menu []MenuItem) (Handle, error)
	SetMenu(h Handle, menu []MenuItem) error
	CreateContainer(parent Handle, spec ContainerSpec) (Handle, error)
	CreateControl(parent Handle, spec ControlSpec) (Handle, error)
	Set(h Handle, key, value string) error
	Get(h Handle, key string) (string, error)
	On(h Handle, event string, fn EventFunc) error
	Show(h Handle) error
	Run() (int, error)
	Step()
	Stop()
	Destroy(h Handle)
	Close()
	Post(h Handle, payload string)
	// ProbeDialogs constructs and configures native dialogs without blocking.
	ProbeDialogs() ([]string, error)
	OpenFile(title, filter string) (DialogResult, error)
	SaveFile(defaultPath, title, filter string) (DialogResult, error)
	Print(text string) error
	Message(title, text string)
	MessageBox(title, text string, buttons MessageBoxButtons, icon MessageBoxIcon) (MessageBoxResponse, error)
	InputBox(title, prompt, initial string, maxLength int) (InputResult, error)
	// SetItems replaces the selectable items of a Dropdown.
	SetItems(h Handle, items []string) error
	// SetSize sets the width and height of a Form.
	SetSize(h Handle, width, height int) error
	// Kind reports the control kind for a live handle.
	Kind(h Handle) (Kind, error)
	// ActiveCallbacks reports callbacks registered with the adapter (leak check).
	ActiveCallbacks() int
	// Handler returns a registered event handler, or nil.
	Handler(h Handle, event string) (EventFunc, error)
	// FireMenu invokes a menu item's action by title (harness hook).
	FireMenu(title string) bool
	// Popup shows a Form modally and blocks until it is hidden/closed.
	Popup(h Handle) (int, error)
	// Hide hides a window without destroying it.
	Hide(h Handle) error
	// LoopLevel reports the current IUP main-loop nesting level.
	LoopLevel() int
}

// App owns a backend and the handle table for one UI session.
type App struct {
	backend Backend
	mu      sync.Mutex
	next    Handle
	live    map[Handle]bool
	parent  map[Handle]Handle
}

// New creates an App with the given backend (defaults to the IUP backend).
func New(backend Backend) *App {
	if backend == nil {
		backend = NewIUPBackend()
	}
	return &App{
		backend: backend,
		next:    1,
		live:    make(map[Handle]bool),
		parent:  make(map[Handle]Handle),
	}
}

func (a *App) Backend() Backend { return a.backend }

// LiveCount returns the number of live handles in this app.
func (a *App) LiveCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.live)
}

// Handles returns the sorted IDs of all live handles in this app.
func (a *App) Handles() []Handle {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]Handle, 0, len(a.live))
	for h := range a.live {
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Kind returns the kind of a live handle.
func (a *App) Kind(h Handle) (Kind, error) {
	if err := a.check(h); err != nil {
		return "", err
	}
	return a.backend.Kind(h)
}

func (a *App) Init() error { return a.backend.Init() }

func (a *App) register(h, parent Handle) Handle {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.live[h] = true
	a.parent[h] = parent
	return h
}

func (a *App) check(h Handle) error {
	if h == Zero {
		return fmt.Errorf("forms: zero handle")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.live[h] {
		return fmt.Errorf("forms: invalid or destroyed handle %d", h)
	}
	return nil
}

func (a *App) CreateForm(title string, menu []MenuItem) (Handle, error) {
	h, err := a.backend.CreateForm(title, menu)
	if err != nil {
		return Zero, err
	}
	return a.register(h, Zero), nil
}

func (a *App) SetMenu(h Handle, menu []MenuItem) error {
	if err := a.check(h); err != nil {
		return err
	}
	return a.backend.SetMenu(h, menu)
}

func (a *App) CreateContainer(parent Handle, spec ContainerSpec) (Handle, error) {
	if err := a.check(parent); err != nil {
		return Zero, err
	}
	h, err := a.backend.CreateContainer(parent, spec)
	if err != nil {
		return Zero, err
	}
	return a.register(h, parent), nil
}

func (a *App) CreateControl(parent Handle, spec ControlSpec) (Handle, error) {
	if err := a.check(parent); err != nil {
		return Zero, err
	}
	h, err := a.backend.CreateControl(parent, spec)
	if err != nil {
		return Zero, err
	}
	return a.register(h, parent), nil
}

func (a *App) Set(h Handle, key, value string) error {
	if err := a.check(h); err != nil {
		return err
	}
	return a.backend.Set(h, key, value)
}

func (a *App) SetItems(h Handle, items []string) error {
	if err := a.check(h); err != nil {
		return err
	}
	return a.backend.SetItems(h, items)
}

func (a *App) SetSize(h Handle, width, height int) error {
	if err := a.check(h); err != nil {
		return err
	}
	return a.backend.SetSize(h, width, height)
}

func (a *App) Get(h Handle, key string) (string, error) {
	if err := a.check(h); err != nil {
		return "", err
	}
	return a.backend.Get(h, key)
}

func (a *App) On(h Handle, event string, fn EventFunc) error {
	if err := a.check(h); err != nil {
		return err
	}
	return a.backend.On(h, event, fn)
}

func (a *App) Show(h Handle) error {
	if err := a.check(h); err != nil {
		return err
	}
	return a.backend.Show(h)
}

func (a *App) Popup(h Handle) (int, error) {
	if err := a.check(h); err != nil {
		return 0, err
	}
	return a.backend.Popup(h)
}

func (a *App) Hide(h Handle) error {
	if err := a.check(h); err != nil {
		return err
	}
	return a.backend.Hide(h)
}

func (a *App) Run() (int, error) { return a.backend.Run() }
func (a *App) LoopLevel() int    { return a.backend.LoopLevel() }
func (a *App) Step()             { a.backend.Step() }
func (a *App) Stop()             { a.backend.Stop() }

func (a *App) drop(h Handle) {
	for id, p := range a.parent {
		if p == h {
			a.drop(id)
		}
	}
	delete(a.live, h)
	delete(a.parent, h)
}

func (a *App) Destroy(h Handle) {
	if err := a.check(h); err != nil {
		return
	}
	a.backend.Destroy(h)
	a.mu.Lock()
	a.drop(h)
	a.mu.Unlock()
}

func (a *App) Close() {
	a.backend.Close()
	a.mu.Lock()
	a.live = make(map[Handle]bool)
	a.parent = make(map[Handle]Handle)
	a.mu.Unlock()
}

func (a *App) Post(h Handle, payload string) {
	if err := a.check(h); err != nil {
		return
	}
	a.backend.Post(h, payload)
}

func (a *App) ProbeDialogs() ([]string, error) { return a.backend.ProbeDialogs() }
func (a *App) OpenFile(title, filter string) (DialogResult, error) {
	return a.backend.OpenFile(title, filter)
}
func (a *App) SaveFile(defaultPath, title, filter string) (DialogResult, error) {
	return a.backend.SaveFile(defaultPath, title, filter)
}
func (a *App) Print(text string) error    { return a.backend.Print(text) }
func (a *App) Message(title, text string) { a.backend.Message(title, text) }
func (a *App) MessageBox(title, text string, buttons MessageBoxButtons, icon MessageBoxIcon) (MessageBoxResponse, error) {
	return a.backend.MessageBox(title, text, buttons, icon)
}
func (a *App) InputBox(title, prompt, initial string, maxLength int) (InputResult, error) {
	return a.backend.InputBox(title, prompt, initial, maxLength)
}

// Fire invokes a registered event handler directly. It exists for deterministic
// harness tests; real user-triggered native events are exercised by cmd/showcase.
func (a *App) Fire(h Handle, event, value string) (Action, error) {
	if err := a.check(h); err != nil {
		return Continue, err
	}
	fn, err := a.backend.Handler(h, event)
	if err != nil {
		return Continue, err
	}
	if fn == nil {
		return Continue, nil
	}
	return fn(Event{Source: h, Name: event, Value: value}), nil
}

// FireMenu invokes a menu item's action by title (deterministic harness hook).
func (a *App) FireMenu(title string) bool { return a.backend.FireMenu(title) }
