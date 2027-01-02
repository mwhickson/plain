package forms

import (
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gen2brain/iup-go/iup"
)

// radioKey scopes a named radio group to one parent container, so two forms or
// two layout boxes can use the same group name independently.
type radioKey struct {
	owner Handle
	group string
}

// iupBackend implements Backend using native OS controls via iup-go.
type iupBackend struct {
	next   Handle
	ih     map[Handle]iup.Ihandle
	kind   map[Handle]Kind
	events map[Handle]map[string]EventFunc
	// container is the IUP layout box to which child controls are appended.
	container map[Handle]iup.Ihandle
	// radios maps a scoped RadioButton group to its inner Vbox container.
	radios map[radioKey]iup.Ihandle
	// radioGroups tracks which group each radio handle belongs to.
	radioGroups map[Handle]radioKey
	// parent tracks ownership so destroying a form cleans up its descendants.
	parent map[Handle]Handle
	// names maps a Form handle to its IUP handle name for PARENTDIALOG links.
	names map[Handle]string
	// shown tracks the order in which forms were shown so a Popup can be made
	// transient for the window that opened it.
	shown []Handle
	// menuActions stores leaf menu actions by title for harness invocation.
	menuActions map[string]func()
	// stopRequested records Forms.Stop() calls made from any goroutine.
	stopRequested atomic.Bool
}

func NewIUPBackend() Backend {
	return &iupBackend{
		next:        1,
		ih:          make(map[Handle]iup.Ihandle),
		kind:        make(map[Handle]Kind),
		events:      make(map[Handle]map[string]EventFunc),
		container:   make(map[Handle]iup.Ihandle),
		radios:      make(map[radioKey]iup.Ihandle),
		radioGroups: make(map[Handle]radioKey),
		parent:      make(map[Handle]Handle),
		names:       make(map[Handle]string),
		menuActions: make(map[string]func()),
	}
}

func (b *iupBackend) alloc(h iup.Ihandle, kind Kind, parent Handle, container iup.Ihandle) Handle {
	id := b.next
	b.next++
	b.ih[id] = h
	b.kind[id] = kind
	b.container[id] = container
	b.events[id] = make(map[string]EventFunc)
	b.parent[id] = parent
	return id
}

func (b *iupBackend) lookup(h Handle) (iup.Ihandle, error) {
	ih, ok := b.ih[h]
	if !ok || ih == 0 {
		return 0, fmt.Errorf("forms/iup: unknown handle %d", h)
	}
	return ih, nil
}

func (b *iupBackend) Init() error {
	if iup.IsOpened() {
		return nil
	}
	if iup.Open() == iup.ERROR {
		return fmt.Errorf("forms/iup: IupOpen failed (no display?)")
	}
	return nil
}

func (b *iupBackend) Close() {
	if iup.IsOpened() {
		iup.Close()
	}
	b.ih = make(map[Handle]iup.Ihandle)
	b.events = make(map[Handle]map[string]EventFunc)
	b.container = make(map[Handle]iup.Ihandle)
	b.radios = make(map[radioKey]iup.Ihandle)
	b.radioGroups = make(map[Handle]radioKey)
	b.parent = make(map[Handle]Handle)
	b.names = make(map[Handle]string)
	b.shown = nil
	b.menuActions = make(map[string]func())
}

// toggleStateValue maps the IUP Toggle ACTION state argument to the YES/NO
// string exposed by Forms callbacks. VALUE is still the previous state during
// the callback, so the argument is the only reliable source of the new state.
func toggleStateValue(state int) string {
	if state == 1 {
		return "YES"
	}
	return "NO"
}

func mapAction(a Action) int {
	switch a {
	case Veto:
		return iup.IGNORE
	case Close:
		return iup.CLOSE
	default:
		return iup.DEFAULT
	}
}

func (b *iupBackend) CreateForm(title string, menu []MenuItem) (Handle, error) {
	box := iup.Vbox()
	iup.SetAttribute(box, "MARGIN", "10x10")
	iup.SetAttribute(box, "GAP", "6")
	// Keep form children aligned to the top/left instead of stretched oddly.
	iup.SetAttribute(box, "ALIGNMENT", "ALEFT")
	// Prevent IUP from normalizing all children to the same height/width,
	// which creates the "equal bands" effect.
	iup.SetAttribute(box, "NORMALIZESIZE", "NO")
	dlg := iup.Dialog(box)
	iup.SetAttribute(dlg, "TITLE", title)
	iup.SetAttribute(dlg, "SIZE", "480x320")
	// Prevent clipping when the user shrinks below natural layout size.
	iup.SetAttribute(dlg, "SHRINK", "NO")
	if len(menu) > 0 {
		iup.SetAttributeHandle(dlg, "MENU", b.buildMenu(menu))
	}
	h := b.alloc(dlg, Form, Zero, box)
	name := fmt.Sprintf("plain-forms-dialog-%d", h)
	iup.SetHandle(name, dlg)
	b.names[h] = name
	// Every Form gets a CLOSE_CB so native X-close, Forms.On("Close"), and the
	// harness Fire hook share the same close lifecycle (including last-window
	// loop exit). Forms.On("Close") can replace events[h]["CLOSE"] later.
	b.events[h]["CLOSE"] = func(Event) Action {
		b.stopIfLastVisibleForm(h)
		return Continue
	}
	iup.SetCallback(dlg, "CLOSE_CB", iup.CloseFunc(func(_ iup.Ihandle) int {
		return mapAction(b.handleCloseEvent(h, false))
	}))
	b.installPostMessage(dlg, h)
	return h, nil
}

func (b *iupBackend) buildMenu(items []MenuItem) iup.Ihandle {
	children := make([]iup.Ihandle, 0, len(items))
	for _, item := range items {
		if len(item.Children) > 0 {
			children = append(children, iup.Submenu(item.Title, b.buildMenu(item.Children)))
			continue
		}
		if item.Title == "-" {
			children = append(children, iup.MenuSeparator())
			continue
		}
		mi := iup.MenuItem(item.Title)
		if item.Action != nil {
			action := item.Action
			b.menuActions[item.Title] = action
			iup.SetCallback(mi, "ACTION", iup.ActionFunc(func(iup.Ihandle) int {
				action()
				return iup.DEFAULT
			}))
		}
		children = append(children, mi)
	}
	return iup.Menu(children...)
}

func (b *iupBackend) SetMenu(h Handle, menu []MenuItem) error {
	ih, err := b.lookup(h)
	if err != nil {
		return err
	}
	if b.kind[h] != Form {
		return fmt.Errorf("forms/iup: SetMenu requires a Form, got %s", b.kind[h])
	}
	iup.SetAttributeHandle(ih, "MENU", b.buildMenu(menu))
	return nil
}

func (b *iupBackend) CreateContainer(parent Handle, spec ContainerSpec) (Handle, error) {
	if _, err := b.lookup(parent); err != nil {
		return 0, err
	}
	parentBox, ok := b.container[parent]
	if !ok || parentBox == 0 {
		return 0, fmt.Errorf("forms/iup: parent %d is not a container", parent)
	}
	var box iup.Ihandle
	var childContainer iup.Ihandle
	switch spec.Kind {
	case HBox:
		box = iup.Hbox()
		// Rows should take width but not steal vertical space from the main content.
		iup.SetAttribute(box, "EXPAND", "HORIZONTAL")
		iup.SetAttribute(box, "NORMALIZESIZE", "NO")
		childContainer = box
	case VBox:
		box = iup.Vbox()
		iup.SetAttribute(box, "EXPAND", "HORIZONTAL")
		iup.SetAttribute(box, "NORMALIZESIZE", "NO")
		childContainer = box
	case GridBox:
		box = iup.GridBox()
		iup.SetAttribute(box, "EXPAND", "HORIZONTAL")
		iup.SetAttribute(box, "NORMALIZESIZE", "NO")
		iup.SetAttribute(box, "FITTOCHILDREN", "YES")
		childContainer = box
	case ScrollBox:
		inner := iup.Vbox()
		iup.SetAttribute(inner, "ALIGNMENT", "ALEFT")
		iup.SetAttribute(inner, "GAP", "6")
		iup.SetAttribute(inner, "NORMALIZESIZE", "NO")
		box = iup.ScrollBox(inner)
		// Scroll area should consume available space and show scrollbars as needed.
		iup.SetAttribute(box, "EXPAND", "YES")
		iup.SetAttribute(box, "SCROLLBAR", "YES")
		childContainer = inner
	default:
		return 0, fmt.Errorf("forms/iup: unsupported container kind %q", spec.Kind)
	}
	iup.Append(parentBox, box)
	h := b.alloc(box, spec.Kind, parent, childContainer)
	if spec.Gap > 0 {
		_ = b.Set(h, "Gap", strconv.Itoa(spec.Gap))
	}
	if spec.Margin != "" {
		_ = b.Set(h, "Margin", spec.Margin)
	}
	if spec.Columns > 0 {
		_ = b.Set(h, "Columns", strconv.Itoa(spec.Columns))
	}
	if spec.Rows > 0 {
		_ = b.Set(h, "Rows", strconv.Itoa(spec.Rows))
	}
	if spec.Expand {
		_ = b.Set(h, "Expand", "YES")
	}
	return h, nil
}

func (b *iupBackend) CreateControl(parent Handle, spec ControlSpec) (Handle, error) {
	if _, err := b.lookup(parent); err != nil {
		return 0, err
	}
	parentBox, ok := b.container[parent]
	if !ok || parentBox == 0 {
		return 0, fmt.Errorf("forms/iup: parent %d is not a container", parent)
	}

	var (
		h         iup.Ihandle
		kind      = spec.Kind
		groupName = spec.Group
	)

	switch spec.Kind {
	case Label:
		h = iup.Label(spec.Title)
		if spec.Value != "" {
			iup.SetAttribute(h, "TITLE", spec.Value)
		}
		iup.SetAttribute(h, "WORDWRAP", "YES")
		// Labels should not steal horizontal space from inputs in HBoxes.
		iup.SetAttribute(h, "EXPAND", "NO")

	case Button:
		h = iup.Button(spec.Title)
		if spec.Value != "" {
			iup.SetAttribute(h, "TITLE", spec.Value)
		}
		iup.SetAttribute(h, "EXPAND", "NO")

	case TextBox:
		if spec.Multiline {
			h = iup.MultiLine()
			iup.SetAttribute(h, "SCROLLBARS", "YES")
			iup.SetAttribute(h, "EXPAND", "YES")
		} else {
			h = iup.Text()
			// Single-line inputs should grow horizontally in rows.
			iup.SetAttribute(h, "EXPAND", "HORIZONTAL")
		}
		iup.SetAttribute(h, "VALUE", spec.Value)

	case Dropdown:
		h = iup.List()
		iup.SetAttribute(h, "DROPDOWN", "YES")
		// Dropdowns keep natural width by default; callers can opt into EXPAND.
		iup.SetAttribute(h, "EXPAND", "NO")
		// IUP List items use numeric attributes "1", "2", ... before mapping;
		// APPEND belongs to IupText's edit box and is ignored here.
		for i, item := range spec.Items {
			iup.SetAttributeId(h, "", i+1, item)
		}
		if spec.Value != "" {
			iup.SetAttribute(h, "VALUE", spec.Value)
		} else if len(spec.Items) > 0 {
			iup.SetAttribute(h, "VALUE", "1")
		}

	case RadioButton:
		if groupName == "" {
			groupName = "default"
		}
		rk := radioKey{owner: parent, group: groupName}
		childBox, exists := b.radios[rk]
		if !exists {
			inner := iup.Vbox()
			radioBox := iup.Radio(inner)
			iup.Append(parentBox, radioBox)
			b.radios[rk] = inner
			childBox = inner
		}
		h = iup.Toggle(spec.Title)
		iup.SetAttribute(h, "RADIO", "YES")
		// A radio group always needs one selected member; pick the first when
		// the caller did not explicitly check any button.
		if spec.Checked || !exists {
			iup.SetAttribute(h, "VALUE", "YES")
		} else {
			iup.SetAttribute(h, "VALUE", "NO")
		}
		iup.Append(childBox, h)
		id := b.alloc(h, kind, parent, childBox)
		b.radioGroups[id] = rk
		return id, nil

	case CheckBox:
		h = iup.Toggle(spec.Title)
		iup.SetAttribute(h, "RADIO", "NO")
		if spec.Checked {
			iup.SetAttribute(h, "VALUE", "YES")
		} else {
			iup.SetAttribute(h, "VALUE", "NO")
		}

	default:
		return 0, fmt.Errorf("forms/iup: unsupported control kind %q", spec.Kind)
	}

	iup.Append(parentBox, h)
	return b.alloc(h, kind, parent, 0), nil
}

// resolveProperty maps backend-neutral property names onto IUP attributes.
// Uppercase attribute names are accepted as an explicit backend escape hatch.
func resolveProperty(kind Kind, key string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "text", "caption", "title":
		switch kind {
		case TextBox:
			return "VALUE", nil
		case Dropdown:
			// VALUE is the 1-based selected index. VALUESTRING is only
			// populated once the native combo box is mapped.
			return "VALUE", nil
		case Form, Label, Button, CheckBox, RadioButton:
			return "TITLE", nil
		}
	case "value":
		return "VALUE", nil
	case "checked":
		return "VALUE", nil
	case "enabled", "active":
		return "ACTIVE", nil
	case "readonly":
		return "READONLY", nil
	case "size", "rastersize":
		if kind == Form {
			return "RASTERSIZE", nil
		}
	case "minsize":
		if kind == Form {
			return "MINSIZE", nil
		}
	case "gap":
		if kind == GridBox {
			return "GAPCOL", nil
		}
		if IsContainer(kind) {
			return "GAP", nil
		}
	case "margin":
		return "MARGIN", nil
	case "expand":
		return "EXPAND", nil
	case "fill":
		if IsContainer(kind) {
			return "EXPANDCHILDREN", nil
		}
	case "scrollbar":
		if kind == ScrollBox {
			return "SCROLLBAR", nil
		}
	case "alignment":
		if IsContainer(kind) {
			if kind == GridBox {
				return "ALIGNMENTCOL", nil
			}
			return "ALIGNMENT", nil
		}
	case "columns", "rows":
		if kind == GridBox {
			return "NUMDIV", nil
		}
	}
	if isRawAttribute(key) {
		return key, nil
	}
	return "", fmt.Errorf("forms/iup: unsupported property %q for %s", key, kind)
}

// attrTarget redirects Form layout attributes to its inner Vbox, since IUP's
// Dialog itself has no GAP/MARGIN/ALIGNMENT/FILL attributes.
func (b *iupBackend) attrTarget(h Handle, attr string) iup.Ihandle {
	switch b.kind[h] {
	case Form:
		switch attr {
		case "GAP", "MARGIN", "ALIGNMENT", "EXPANDCHILDREN":
			if box := b.container[h]; box != 0 {
				return box
			}
		}
	case ScrollBox:
		// Layout attributes apply to the inner VBox; scroll attributes apply to the ScrollBox itself.
		switch attr {
		case "GAP", "MARGIN", "ALIGNMENT", "EXPANDCHILDREN", "NORMALIZESIZE":
			if box := b.container[h]; box != 0 {
				return box
			}
		}
	}
	return b.ih[h]
}

func isRawAttribute(key string) bool {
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

// setCompound handles properties that map to multiple IUP attributes on a
// GridBox. It returns true when the property has been fully applied.
func (b *iupBackend) setCompound(h Handle, key, value string) bool {
	if b.kind[h] != GridBox || isRawAttribute(key) {
		return false
	}
	ih := b.ih[h]
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "gap":
		iup.SetAttribute(ih, "GAPCOL", value)
		iup.SetAttribute(ih, "GAPLIN", value)
		return true
	case "columns":
		iup.SetAttribute(ih, "ORIENTATION", "HORIZONTAL")
		iup.SetAttribute(ih, "NUMDIV", value)
		return true
	case "rows":
		iup.SetAttribute(ih, "ORIENTATION", "VERTICAL")
		iup.SetAttribute(ih, "NUMDIV", value)
		return true
	case "alignment":
		col, lin := "ALEFT", "ATOP"
		parts := strings.Split(strings.TrimSpace(value), ":")
		switch len(parts) {
		case 1:
			if parts[0] != "" {
				if parts[0] == "ATOP" || parts[0] == "ACENTER" || parts[0] == "ABOTTOM" {
					lin = parts[0]
				} else {
					col = parts[0]
				}
			}
		case 2:
			if strings.TrimSpace(parts[0]) != "" {
				col = strings.TrimSpace(parts[0])
			}
			if strings.TrimSpace(parts[1]) != "" {
				lin = strings.TrimSpace(parts[1])
			}
		}
		iup.SetAttribute(ih, "ALIGNMENTCOL", col)
		iup.SetAttribute(ih, "ALIGNMENTLIN", lin)
		return true
	}
	return false
}

func (b *iupBackend) Set(h Handle, key, value string) error {
	if _, err := b.lookup(h); err != nil {
		return err
	}
	attr, err := resolveProperty(b.kind[h], key)
	if err != nil {
		return err
	}
	if b.setCompound(h, key, value) {
		return nil
	}
	iup.SetAttribute(b.attrTarget(h, attr), attr, value)
	return nil
}

func (b *iupBackend) Get(h Handle, key string) (string, error) {
	if _, err := b.lookup(h); err != nil {
		return "", err
	}
	attr, err := resolveProperty(b.kind[h], key)
	if err != nil {
		return "", err
	}
	ih := b.attrTarget(h, attr)
	if b.kind[h] == GridBox && !isRawAttribute(key) {
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "alignment":
			return iup.GetAttribute(ih, "ALIGNMENTCOL") + ":" + iup.GetAttribute(ih, "ALIGNMENTLIN"), nil
		case "columns":
			if iup.GetAttribute(ih, "ORIENTATION") == "VERTICAL" {
				return "0", nil
			}
		case "rows":
			if iup.GetAttribute(ih, "ORIENTATION") != "VERTICAL" {
				return "0", nil
			}
		}
	}
	return iup.GetAttribute(ih, attr), nil
}

func (b *iupBackend) SetItems(h Handle, items []string) error {
	ih, err := b.lookup(h)
	if err != nil {
		return err
	}
	if b.kind[h] != Dropdown {
		return fmt.Errorf("forms/iup: SetItems requires a Dropdown, got %s", b.kind[h])
	}
	// Remove existing items before repopulating (setting "1" to "" clears the list).
	iup.SetAttributeId(ih, "", 1, "")
	for i, item := range items {
		iup.SetAttributeId(ih, "", i+1, item)
	}
	if len(items) > 0 {
		iup.SetAttribute(ih, "VALUE", "1")
	}
	return nil
}

func (b *iupBackend) SetSize(h Handle, width, height int) error {
	ih, err := b.lookup(h)
	if err != nil {
		return err
	}
	if b.kind[h] != Form {
		return fmt.Errorf("forms/iup: SetSize requires a Form, got %s", b.kind[h])
	}
	if width <= 0 || height <= 0 {
		return fmt.Errorf("forms/iup: invalid size %dx%d", width, height)
	}
	// RASTERSIZE uses pixels; SIZE uses IUP character units and makes windows
	// unexpectedly huge when callers pass pixel values.
	iup.SetAttribute(ih, "RASTERSIZE", strconv.Itoa(width)+"x"+strconv.Itoa(height))
	return nil
}

// On attaches an event handler. Supported events:
//   - "ACTION" on Button, MenuItem, TextBox, Dropdown, CheckBox, RadioButton
//   - "VALUECHANGED" on TextBox
//   - "CLOSE" on Form (may veto)
//   - "POSTMESSAGE" on any handle (UI-thread delivery from other goroutines)
func (b *iupBackend) On(h Handle, event string, fn EventFunc) error {
	ih, err := b.lookup(h)
	if err != nil {
		return err
	}
	kind := b.kind[h]
	dispatch := func(name, value string) Action {
		if f := b.events[h][name]; f != nil {
			return f(Event{Source: h, Name: name, Value: value})
		}
		return Continue
	}

	switch event {
	case "POSTMESSAGE":
		b.installPostMessage(ih, h)

	case "VALUECHANGED":
		iup.SetCallback(ih, "VALUECHANGED_CB", iup.ValueChangedFunc(func(_ iup.Ihandle) int {
			return mapAction(dispatch("VALUECHANGED", iup.GetAttribute(ih, "VALUE")))
		}))

	case "ACTION":
		switch kind {
		case Button:
			iup.SetCallback(ih, "ACTION", iup.ActionFunc(func(_ iup.Ihandle) int {
				return mapAction(dispatch("ACTION", ""))
			}))
		case TextBox:
			iup.SetCallback(ih, "ACTION", iup.TextActionFunc(func(_ iup.Ihandle, _ int, value string) int {
				return mapAction(dispatch("ACTION", value))
			}))
		case Dropdown:
			iup.SetCallback(ih, "ACTION", iup.ListActionFunc(func(_ iup.Ihandle, text string, _ int, _ int) int {
				return mapAction(dispatch("ACTION", text))
			}))
		case CheckBox, RadioButton:
			// IUP sets VALUE only after the ACTION callback returns, so the
			// new checked state must come from the callback's state argument.
			iup.SetCallback(ih, "ACTION", iup.ToggleActionFunc(func(_ iup.Ihandle, state int) int {
				return mapAction(dispatch("ACTION", toggleStateValue(state)))
			}))
		default:
			return fmt.Errorf("forms/iup: ACTION not supported on %s", kind)
		}

	case "CLOSE":
		if kind != Form {
			return fmt.Errorf("forms/iup: CLOSE only supported on Form")
		}
		// CLOSE_CB is installed when the Form is created and reads events[h]
		// dynamically so Forms.On("Close") can replace the callback.

	default:
		return fmt.Errorf("forms/iup: unknown event %q", event)
	}
	b.events[h][event] = fn
	return nil
}

// installPostMessage delivers IupPostMessage payloads on the UI thread. Posting
// "CLOSE" to a Form simulates a native X-close for deterministic harness tests.
func (b *iupBackend) installPostMessage(ih iup.Ihandle, h Handle) {
	isForm := b.kind[h] == Form
	iup.SetCallback(ih, "POSTMESSAGE_CB", iup.PostMessageFunc(func(_ iup.Ihandle, name string, _ int, _ any) int {
		if name == "CLOSE" && isForm {
			return mapAction(b.handleCloseEvent(h, true))
		}
		if fn := b.events[h]["POSTMESSAGE"]; fn != nil {
			return mapAction(fn(Event{Source: h, Name: "POSTMESSAGE", Value: name}))
		}
		return iup.DEFAULT
	}))
}

// handleCloseEvent dispatches the Form's CLOSE handler and, unless vetoed,
// hides the form (when hide is true) and ends the main loop if it was the last
// visible Form. Native CLOSE_CB already hides the dialog on IUP_DEFAULT.
func (b *iupBackend) handleCloseEvent(h Handle, hide bool) Action {
	if fn := b.events[h]["CLOSE"]; fn != nil {
		if fn(Event{Source: h, Name: "CLOSE"}) == Veto {
			return Veto
		}
	}
	if hide {
		if ih, ok := b.ih[h]; ok && ih != 0 {
			iup.Hide(ih)
		}
	}
	b.stopIfLastVisibleForm(h)
	return Continue
}

// stopIfLastVisibleForm ends the main loop when no other live Form is visible.
// IUP hides the dialog after CLOSE_CB returns DEFAULT, but GTK's main loop does
// not exit just because no windows are left, so Forms.Show needs an explicit
// IupExitLoop in that case.
func (b *iupBackend) stopIfLastVisibleForm(h Handle) {
	if !b.hasVisibleFormExcept(h) {
		b.Stop()
	}
}

// pushShown records h as the most recently shown form, used as the owner of a
// subsequent modal Popup so the window manager keeps the modal in front.
func (b *iupBackend) pushShown(h Handle) {
	if b.kind[h] != Form {
		return
	}
	for _, id := range b.shown {
		if id == h {
			return
		}
	}
	b.shown = append(b.shown, h)
}

func (b *iupBackend) popShown(h Handle) {
	for i, id := range b.shown {
		if id == h {
			b.shown = append(b.shown[:i], b.shown[i+1:]...)
			return
		}
	}
}

// hasVisibleFormExcept reports whether any live Form other than skip is visible.
func (b *iupBackend) hasVisibleFormExcept(skip Handle) bool {
	for id, ih := range b.ih {
		if id == skip || b.kind[id] != Form || ih == 0 {
			continue
		}
		if iup.GetAttribute(ih, "VISIBLE") == "YES" {
			return true
		}
	}
	return false
}

func (b *iupBackend) ownerFor(h Handle) Handle {
	for i := len(b.shown) - 1; i >= 0; i-- {
		id := b.shown[i]
		if id == h {
			continue
		}
		if ih, ok := b.ih[id]; ok && iup.GetAttribute(ih, "VISIBLE") == "YES" {
			return id
		}
	}
	return Zero
}

func (b *iupBackend) Show(h Handle) error {
	ih, err := b.lookup(h)
	if err != nil {
		return err
	}
	if b.kind[h] == Form {
		// Compute natural layout size before mapping/showing.
		iup.Refresh(ih)
	}
	if iup.Show(ih) == iup.ERROR {
		return fmt.Errorf("forms/iup: Show failed")
	}
	b.pushShown(h)
	return nil
}

type activeRestore struct {
	h    Handle
	prev string
}

// Popup shows a form modally and blocks until it is hidden or destroyed.
// IupPopup uses a nested gtk_main, and GTK's gtk_main_quit tears down every
// enclosing gtk_main level; hiding such a popup from a callback would also
// terminate the outer Forms.Show loop. Instead we inhibit the other windows,
// keep this one on top, and pump events with LoopStep until it disappears.
func (b *iupBackend) Popup(h Handle) (int, error) {
	ih, err := b.lookup(h)
	if err != nil {
		return 0, err
	}
	// PARENTDIALOG makes the dialog transient for its owner so the window
	// manager keeps it above the window that opened it.
	if owner := b.ownerFor(h); owner != Zero {
		if name := b.names[owner]; name != "" {
			iup.SetAttribute(ih, "PARENTDIALOG", name)
		}
	}
	iup.SetAttribute(ih, "TOPMOST", "YES")
	// Compute natural layout size before mapping/showing.
	iup.Refresh(ih)

	var disabled []activeRestore
	for _, id := range b.shown {
		if id == h {
			continue
		}
		other, ok := b.ih[id]
		if !ok || iup.GetAttribute(other, "VISIBLE") != "YES" {
			continue
		}
		prev := iup.GetAttribute(other, "ACTIVE")
		if prev == "NO" {
			continue
		}
		iup.SetAttribute(other, "ACTIVE", "NO")
		disabled = append(disabled, activeRestore{h: id, prev: prev})
	}

	defer func() {
		for _, d := range disabled {
			if other, ok := b.ih[d.h]; ok {
				iup.SetAttribute(other, "ACTIVE", d.prev)
			}
		}
		if b.ih[h] == ih {
			iup.SetAttribute(ih, "TOPMOST", "NO")
			iup.Hide(ih)
		}
	}()

	if iup.Show(ih) == iup.ERROR {
		return iup.ERROR, fmt.Errorf("forms/iup: Popup failed")
	}
	b.pushShown(h)
	defer b.popShown(h)

	// When an outer MainLoop is active, LoopStepWait blocks efficiently until
	// an event arrives. With no MainLoop (e.g. a top-level ShowModal call),
	// LoopStepWait's gtk_main_iteration_do(TRUE) returns CLOSE immediately, so
	// pump non-blocking steps with a short pause instead.
	nested := b.LoopLevel() > 0
	b.stopRequested.Store(false)
	for {
		if b.ih[h] != ih || iup.GetAttribute(ih, "VISIBLE") != "YES" {
			return iup.DEFAULT, nil
		}
		if !nested && b.stopRequested.Load() {
			return iup.CLOSE, nil
		}
		var rc int
		if nested {
			rc = iup.LoopStepWait()
		} else {
			rc = iup.LoopStep()
			time.Sleep(time.Millisecond)
		}
		if rc == iup.CLOSE {
			// The modal ended or an app-level exit was requested. If the modal is
			// gone, consume the close so it doesn't tear down the outer main loop.
			if b.ih[h] != ih || iup.GetAttribute(ih, "VISIBLE") != "YES" {
				return iup.DEFAULT, nil
			}
			if nested {
				return iup.CLOSE, nil
			}
			// With no gtk_main running, gtk_main_iteration_do reports CLOSE as
			// soon as the shared GMainLoop's quit flag is set; keep pumping.
		}
	}
}

func (b *iupBackend) Hide(h Handle) error {
	ih, err := b.lookup(h)
	if err != nil {
		return err
	}
	if iup.Hide(ih) == iup.ERROR {
		return fmt.Errorf("forms/iup: Hide failed")
	}
	return nil
}

func (b *iupBackend) Run() (int, error) {
	b.stopRequested.Store(false)
	return iup.MainLoop(), nil
}

func (b *iupBackend) LoopLevel() int { return iup.MainLoopLevel() }

func (b *iupBackend) Step() { iup.LoopStep() }

func (b *iupBackend) Stop() {
	b.stopRequested.Store(true)
	iup.ExitLoop()
}

// drop removes a handle and its descendants from adapter bookkeeping.
// IUP's Destroy recursively destroys child elements, so no per-child IUP call
// is needed here.
func (b *iupBackend) drop(h Handle) {
	if _, ok := b.ih[h]; !ok {
		return
	}
	for id, p := range b.parent {
		if p == h {
			b.drop(id)
		}
	}
	delete(b.ih, h)
	delete(b.events, h)
	delete(b.container, h)
	delete(b.kind, h)
	delete(b.parent, h)
	delete(b.names, h)
	b.popShown(h)
	if rk, ok := b.radioGroups[h]; ok {
		delete(b.radioGroups, h)
		stillUsed := false
		for _, other := range b.radioGroups {
			if other == rk {
				stillUsed = true
				break
			}
		}
		if !stillUsed {
			delete(b.radios, rk)
		}
	}
}

func (b *iupBackend) Destroy(h Handle) {
	ih, ok := b.ih[h]
	if !ok || ih == 0 {
		return
	}
	iup.Destroy(ih)
	b.drop(h)
}

func (b *iupBackend) Post(h Handle, payload string) {
	ih, ok := b.ih[h]
	if !ok || ih == 0 {
		return
	}
	iup.PostMessage(ih, payload, 0, nil)
}

func (b *iupBackend) Kind(h Handle) (Kind, error) {
	if _, err := b.lookup(h); err != nil {
		return "", err
	}
	return b.kind[h], nil
}

// ActiveCallbacks reports the number of event handlers registered on live handles.
func (b *iupBackend) ActiveCallbacks() int {
	n := 0
	for _, ev := range b.events {
		n += len(ev)
	}
	return n
}

func (b *iupBackend) Handler(h Handle, event string) (EventFunc, error) {
	if _, err := b.lookup(h); err != nil {
		return nil, err
	}
	return b.events[h][event], nil
}

func (b *iupBackend) FireMenu(title string) bool {
	fn := b.menuActions[title]
	if fn == nil {
		return false
	}
	fn()
	return true
}

// ProbeDialogs constructs every native dialog and checks key attributes
// without popping them (no user interaction required).
func (b *iupBackend) ProbeDialogs() ([]string, error) {
	var checked []string

	open := iup.FileDlg()
	iup.SetAttribute(open, "DIALOGTYPE", "OPEN")
	iup.SetAttribute(open, "TITLE", "Open File")
	iup.SetAttribute(open, "FILTER", "*.txt;*.plain")
	iup.SetAttribute(open, "FILTERINFO", "Text and PLAIN files")
	iup.SetAttribute(open, "MULTIPLEFILES", "NO")
	if got := iup.GetAttribute(open, "DIALOGTYPE"); got != "OPEN" {
		iup.Destroy(open)
		return checked, fmt.Errorf("FileDlg DIALOGTYPE = %q", got)
	}
	if got := iup.GetAttribute(open, "FILTER"); got != "*.txt;*.plain" {
		iup.Destroy(open)
		return checked, fmt.Errorf("FileDlg FILTER = %q", got)
	}
	iup.Destroy(open)
	checked = append(checked, "FileDlg(OPEN)")

	save := iup.FileDlg()
	iup.SetAttribute(save, "DIALOGTYPE", "SAVE")
	iup.SetAttribute(save, "TITLE", "Save File")
	iup.SetAttribute(save, "FILE", "untitled.txt")
	if got := iup.GetAttribute(save, "DIALOGTYPE"); got != "SAVE" {
		iup.Destroy(save)
		return checked, fmt.Errorf("FileDlg SAVE DIALOGTYPE = %q", got)
	}
	iup.Destroy(save)
	checked = append(checked, "FileDlg(SAVE)")

	printDlg := iup.PrintDlg()
	iup.SetAttribute(printDlg, "TITLE", "Print")
	iup.Destroy(printDlg)
	checked = append(checked, "PrintDlg")

	msg := iup.MessageDlg()
	iup.SetAttribute(msg, "TITLE", "Question")
	iup.SetAttribute(msg, "VALUE", "Continue?")
	iup.SetAttribute(msg, "BUTTONS", "OKCANCEL")
	iup.SetAttribute(msg, "DIALOGTYPE", "QUESTION")
	if got := iup.GetAttribute(msg, "BUTTONS"); got != "OKCANCEL" {
		iup.Destroy(msg)
		return checked, fmt.Errorf("MessageDlg BUTTONS = %q", got)
	}
	iup.Destroy(msg)
	checked = append(checked, "MessageDlg(OKCANCEL)")

	return checked, nil
}

func (b *iupBackend) fileDialog(dialogType, title, initial, filter string) (DialogResult, error) {
	dlg := iup.FileDlg()
	defer iup.Destroy(dlg)
	iup.SetAttribute(dlg, "DIALOGTYPE", dialogType)
	iup.SetAttribute(dlg, "TITLE", title)
	if initial != "" {
		iup.SetAttribute(dlg, "FILE", initial)
	}
	if filter != "" {
		iup.SetAttribute(dlg, "FILTER", filter)
	}
	iup.Popup(dlg, iup.CURRENT, iup.CURRENT)
	if iup.GetInt(dlg, "STATUS") == -1 {
		return DialogResult{Accepted: false}, nil
	}
	return DialogResult{Path: iup.GetAttribute(dlg, "VALUE"), Accepted: true}, nil
}

func (b *iupBackend) OpenFile(title, filter string) (DialogResult, error) {
	if title == "" {
		title = "Open File"
	}
	if filter == "" {
		filter = "*.txt;*.plain;*.*"
	}
	return b.fileDialog("OPEN", title, "", filter)
}

func (b *iupBackend) SaveFile(defaultPath, title, filter string) (DialogResult, error) {
	if title == "" {
		title = "Save File"
	}
	if filter == "" {
		filter = "*.txt;*.plain;*.*"
	}
	return b.fileDialog("SAVE", title, defaultPath, filter)
}

func (b *iupBackend) Print(text string) error {
	dlg := iup.PrintDlg()
	defer iup.Destroy(dlg)
	iup.SetAttribute(dlg, "TITLE", "Print")
	iup.Popup(dlg, iup.CURRENT, iup.CURRENT)
	// IUP's PrintDlg configures a native print dialog; it does not itself send
	// text to a printer. Documented as a known limitation in SPEC.md §7.
	return nil
}

func (b *iupBackend) Message(title, text string) {
	iup.Message(title, text)
}

func (b *iupBackend) MessageBox(title, text string, buttons MessageBoxButtons, icon MessageBoxIcon) (MessageBoxResponse, error) {
	dlg := iup.MessageDlg()
	defer iup.Destroy(dlg)
	iup.SetAttribute(dlg, "TITLE", title)
	iup.SetAttribute(dlg, "VALUE", text)
	iup.SetAttribute(dlg, "BUTTONS", string(buttons))
	if icon != "" {
		iup.SetAttribute(dlg, "DIALOGTYPE", string(icon))
	}
	iup.Popup(dlg, iup.CURRENT, iup.CURRENT)
	response := iup.GetInt(dlg, "BUTTONRESPONSE")
	return mapButtonResponse(buttons, response)
}

func mapButtonResponse(buttons MessageBoxButtons, response int) (MessageBoxResponse, error) {
	switch buttons {
	case OK:
		if response == 1 {
			return ResponseOK, nil
		}
	case OKCancel:
		if response == 1 {
			return ResponseOK, nil
		}
		if response == 2 {
			return ResponseCancel, nil
		}
	case YesNo:
		if response == 1 {
			return ResponseYes, nil
		}
		if response == 2 {
			return ResponseNo, nil
		}
	case YesNoCancel:
		if response == 1 {
			return ResponseYes, nil
		}
		if response == 2 {
			return ResponseNo, nil
		}
		if response == 3 {
			return ResponseCancel, nil
		}
	default:
		return "", fmt.Errorf("forms/iup: unsupported button set %q", buttons)
	}
	return "", fmt.Errorf("forms/iup: unexpected BUTTONRESPONSE %d for %s", response, buttons)
}

func (b *iupBackend) InputBox(title, prompt, initial string, maxLength int) (InputResult, error) {
	if maxLength <= 0 {
		maxLength = 256
	}
	promptTitle := title
	if prompt != "" && prompt != title {
		promptTitle = title + " — " + prompt
	}
	text, ret := iup.GetText(promptTitle, initial, maxLength)
	if ret == -1 {
		return InputResult{}, fmt.Errorf("forms/iup: input dialog failed")
	}
	if ret == 0 {
		return InputResult{Accepted: false}, nil
	}
	return InputResult{Text: text, Accepted: true}, nil
}
