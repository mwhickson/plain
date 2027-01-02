package vm

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"plain/pkg/compiler"
	"plain/pkg/forms"
	"plain/pkg/modules"
	"plain/pkg/parser"
)

// All IUP/GTK attribute calls must happen on the OS thread that MainLoop marks
// as the UI thread. Go does not pin a test goroutine to one OS thread, so all
// display subtests run synchronously on one locked thread.
func TestFormsVM(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	testFormsVMCallbacks(t)
	testFormsVMLayout(t)
	testFormsVMLifecycle(t)
	testFormsVMNotesSample(t)
}

// newFormsHandles waits for want new live handles beyond before.
func newFormsHandles(app *forms.App, before map[forms.Handle]bool, want int) []forms.Handle {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var out []forms.Handle
		for _, h := range app.Handles() {
			if !before[h] {
				out = append(out, h)
			}
		}
		if len(out) >= want {
			return out
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

func snapshotHandles(app *forms.App) map[forms.Handle]bool {
	out := make(map[forms.Handle]bool)
	for _, h := range app.Handles() {
		out[h] = true
	}
	return out
}

// testFormsVMCallbacks compiles and runs a PLAIN program that registers native
// GUI callbacks, then fires those callbacks to prove the host->VM trampoline
// executes PLAIN functions/closures on the UI thread.
func testFormsVMCallbacks(t *testing.T) {
	source := `
Var w As Handle
Var lbl As Handle
Var clicks As Numeric = 0

Function OnClick(b As Handle)
    clicks = clicks + 1
    Forms.Set(lbl, "Text", "clicked " + String.FromNumeric(clicks))
End Function

Function OnClose(win As Handle) As Boolean
    Return clicks > 0
End Function

Function OnPost(win As Handle, payload As String)
    Forms.Set(lbl, "Text", payload)
    Forms.Stop()
End Function

Function OnAbout()
    Forms.Set(lbl, "Text", "about")
End Function

w = Forms.CreateWindow("PLAIN E2E", 400, 200)
Forms.SetMenu(w, [["Help", [["About", OnAbout]]]])
lbl = Forms.AddLabel(w, "waiting")
Var b As Handle = Forms.AddButton(w, "Go", OnClick)
Forms.On(w, "Close", OnClose)
Forms.On(w, "PostMessage", OnPost)
Forms.Show(w)
`
	// Keep the VM on the test's main OS thread: iup-go pins the UI thread at
	// init(), so all attribute/callback calls must originate here.
	l := parser.NewLexer(source)
	p := parser.NewParser(l)
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse errors: %v", p.ErrorList())
	}
	c := compiler.New()
	if err := c.Compile(program); err != nil {
		t.Fatalf("compile error: %v", err)
	}
	chunk := c.Bytecode()
	chunk.Source = source
	machine := NewVM(chunk)

	app := modules.FormsApp()
	if err := app.Init(); err != nil {
		t.Skipf("display unavailable: %v", err)
	}

	before := snapshotHandles(app)
	created := make(chan []forms.Handle, 1)
	go func() {
		hs := newFormsHandles(app, before, 3)
		created <- hs
		if len(hs) < 3 {
			return
		}
		time.Sleep(50 * time.Millisecond)
		app.Post(hs[0], "ui-ping ✓")
	}()

	if err := machine.Run(); err != nil {
		t.Fatalf("VM error: %v", err)
	}
	hs := <-created
	if len(hs) < 3 {
		t.Fatal("PLAIN script did not create its form and controls")
	}
	form := hs[0]
	defer app.Destroy(form)

	kind, err := app.Kind(form)
	if err != nil || kind != forms.Form {
		t.Fatalf("form kind = %q, %v; want Form", kind, err)
	}
	var label, button forms.Handle
	for _, h := range hs[1:] {
		k, err := app.Kind(h)
		if err != nil {
			continue
		}
		switch k {
		case forms.Label:
			label = h
		case forms.Button:
			button = h
		}
	}
	if label == 0 || button == 0 {
		t.Fatalf("missing label/button handles (live=%d)", app.LiveCount())
	}
	if got, err := app.Get(label, "Text"); err != nil || got != "ui-ping ✓" {
		t.Fatalf("label after POSTMESSAGE = %q, %v", got, err)
	}

	// Native ACTION callback -> PLAIN closure that mutates state and label.
	if act, err := app.Fire(button, "ACTION", ""); err != nil || act != forms.Continue {
		t.Fatalf("button ACTION = %v, %v", act, err)
	}
	if got, _ := app.Get(label, "Text"); got != "clicked 1" {
		t.Fatalf("label after ACTION = %q, want %q", got, "clicked 1")
	}

	// Native CLOSE callback -> PLAIN Boolean return (True = allow close).
	if act, err := app.Fire(form, "CLOSE", ""); err != nil || act != forms.Continue {
		t.Fatalf("CLOSE after click = %v, %v; want Continue", act, err)
	}

	// Menu action -> PLAIN closure.
	if !app.FireMenu("About") {
		t.Fatal("About menu action not registered")
	}
	if got, _ := app.Get(label, "Text"); got != "about" {
		t.Fatalf("label after menu action = %q, want %q", got, "about")
	}
}

// testFormsVMLayout compiles and runs a PLAIN program that composes HBox and
// GridBox containers, confirming layout handles and properties work from PLAIN.
func testFormsVMLayout(t *testing.T) {
	source := `
Var win As Handle
Var row As Handle
Var grid As Handle
Var lbl As Handle
Var btn As Handle
Var hits As Numeric = 0

Function OnHit(b As Handle)
    hits = hits + 1
    Forms.Set(lbl, "Text", "hits: " + String.FromNumeric(hits))
End Function

Function OnPost(w As Handle, payload As String)
    Forms.Set(lbl, "Text", payload)
    Forms.Stop()
End Function

win = Forms.CreateWindow("Layout E2E", 400, 220)
Forms.Set(win, "Margin", "10x10")
row = Forms.AddHBox(win, 8)
grid = Forms.AddGridBox(win, 2, 4)
lbl = Forms.AddLabel(row, "ready")
btn = Forms.AddButton(row, "Hit", OnHit)
Forms.AddLabel(grid, "Name:")
Forms.AddTextBox(grid, "Ada")
Forms.Set(btn, "Expand", True)
Forms.Set(grid, "Fill", True)
Forms.On(win, "PostMessage", OnPost)
Forms.Show(win)
`
	l := parser.NewLexer(source)
	p := parser.NewParser(l)
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse errors: %v", p.ErrorList())
	}
	c := compiler.New()
	if err := c.Compile(program); err != nil {
		t.Fatalf("compile error: %v", err)
	}
	chunk := c.Bytecode()
	chunk.Source = source
	machine := NewVM(chunk)

	app := modules.FormsApp()
	if err := app.Init(); err != nil {
		t.Skipf("display unavailable: %v", err)
	}
	before := snapshotHandles(app)

	// MainLoop must run on the same OS thread that called iup.Open (GTK's main
	// thread), so run the VM here and deliver the UI message from a worker.
	stopped := make(chan struct{})
	go func() {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case <-stopped:
				return
			default:
			}
			if hs := newFormsHandles(app, before, 7); len(hs) >= 7 {
				app.Post(hs[0], "layout ok ✓")
			}
			time.Sleep(25 * time.Millisecond)
		}
		app.Stop() // fail fast instead of hanging the test
	}()
	if err := machine.Run(); err != nil {
		close(stopped)
		t.Fatalf("VM error: %v", err)
	}
	close(stopped)

	hs := newFormsHandles(app, before, 7)
	if len(hs) < 7 {
		t.Fatal("PLAIN script did not create all layout handles")
	}
	form, row, grid, label, button := hs[0], hs[1], hs[2], hs[3], hs[4]
	defer app.Destroy(form)

	if kind, err := app.Kind(row); err != nil || kind != forms.HBox {
		t.Fatalf("HBox kind = %q, %v; want HBox", kind, err)
	}
	if kind, err := app.Kind(grid); err != nil || kind != forms.GridBox {
		t.Fatalf("GridBox kind = %q, %v; want GridBox", kind, err)
	}
	if got, err := app.Get(form, "MARGIN"); err != nil || got != "10x10" {
		t.Errorf("Form MARGIN = %q, %v", got, err)
	}
	if got, err := app.Get(row, "GAP"); err != nil || got != "8" {
		t.Errorf("HBox GAP = %q, %v", got, err)
	}
	if got, err := app.Get(grid, "COLUMNS"); err != nil || got != "2" {
		t.Errorf("GridBox COLUMNS = %q, %v", got, err)
	}
	if got, err := app.Get(label, "TITLE"); err != nil || got != "layout ok ✓" {
		t.Errorf("label TITLE = %q, %v", got, err)
	}
	if act, err := app.Fire(button, "ACTION", ""); err != nil || act != forms.Continue {
		t.Fatalf("button ACTION = %v, %v", act, err)
	}
	if got, _ := app.Get(label, "TITLE"); got != "hits: 1" {
		t.Errorf("label after ACTION = %q, want %q", got, "hits: 1")
	}
}

// testFormsVMLifecycle runs a PLAIN program that opens a modal window from a
// UI callback, closes it from a second callback, and continues executing after
// ShowModal returns. This exercises the re-entrant VM frame across nested loops.
func testFormsVMLifecycle(t *testing.T) {
	source := `
Var mainWin As Handle
Var status As Handle
Var modalWin As Handle
Var allowClose As Boolean = False

Function OnModalPost(w As Handle, payload As String)
    If payload == "hide" Then
        Forms.Hide(modalWin)
    ElseIf payload == "allow" Then
        allowClose = True
    ElseIf payload == "stop" Then
        Forms.Stop()
    End If
End Function

Function OnModalClose(w As Handle) As Boolean
    Return allowClose
End Function

Function OnMainPost(w As Handle, payload As String)
    If payload == "open" Then
        allowClose = False
        modalWin = Forms.CreateWindow("Modal E2E", 260, 160)
        Forms.On(modalWin, "PostMessage", OnModalPost)
        Forms.On(modalWin, "Close", OnModalClose)
        Forms.AddLabel(modalWin, "Modal via POSTMESSAGE")
        Forms.ShowModal(modalWin)
        Forms.Set(status, "Text", "modal done")
        Forms.Close(modalWin)
    ElseIf payload == "stop" Then
        Forms.Stop()
    End If
End Function

mainWin = Forms.CreateWindow("Main E2E", 320, 180)
status = Forms.AddLabel(mainWin, "ready")
Forms.On(mainWin, "PostMessage", OnMainPost)
Forms.Show(mainWin)
`
	l := parser.NewLexer(source)
	p := parser.NewParser(l)
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse errors: %v", p.ErrorList())
	}
	c := compiler.New()
	if err := c.Compile(program); err != nil {
		t.Fatalf("compile error: %v", err)
	}
	chunk := c.Bytecode()
	chunk.Source = source
	machine := NewVM(chunk)

	app := modules.FormsApp()
	if err := app.Init(); err != nil {
		t.Skipf("display unavailable: %v", err)
	}
	before := snapshotHandles(app)

	stopped := make(chan struct{})
	driverDone := make(chan error, 1)
	go func() {
		defer close(driverDone)
		deadline := time.Now().Add(6 * time.Second)
		newCount := func() int {
			n := 0
			for _, h := range app.Handles() {
				if !before[h] {
					n++
				}
			}
			return n
		}
		waitHandles := func(n int) []forms.Handle {
			for time.Now().Before(deadline) {
				if hs := newFormsHandles(app, before, n); len(hs) >= n {
					return hs
				}
				time.Sleep(10 * time.Millisecond)
			}
			return nil
		}
		hs := waitHandles(2)
		if len(hs) < 2 {
			app.Stop()
			driverDone <- fmt.Errorf("main window and label were not created")
			return
		}
		mainWin := hs[0]
		for time.Now().Before(deadline) && app.LoopLevel() == 0 {
			time.Sleep(10 * time.Millisecond)
		}
		app.Post(mainWin, "open")

		hs = waitHandles(3)
		if len(hs) < 3 {
			app.Stop()
			driverDone <- fmt.Errorf("modal window was not created")
			return
		}
		var modal forms.Handle
		for _, h := range hs[2:] {
			if k, err := app.Kind(h); err == nil && k == forms.Form {
				modal = h
				break
			}
		}
		if modal == forms.Zero {
			app.Stop()
			driverDone <- fmt.Errorf("no modal Form handle found")
			return
		}
		time.Sleep(100 * time.Millisecond)
		app.Post(modal, "hide")

		// The PLAIN script continues after ShowModal, sets status, and closes
		// the modal handle, returning to the original two live handles.
		for time.Now().Before(deadline) {
			select {
			case <-stopped:
				return
			default:
			}
			if newCount() == 2 {
				app.Stop()
				driverDone <- nil
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		app.Stop()
		driverDone <- fmt.Errorf("script did not continue after ShowModal")
	}()

	if err := machine.Run(); err != nil {
		close(stopped)
		t.Fatalf("VM error: %v", err)
	}
	close(stopped)
	if err := <-driverDone; err != nil {
		t.Fatal(err)
	}
	if got := app.LoopLevel(); got != 0 {
		t.Errorf("LoopLevel after lifecycle = %d, want 0", got)
	}
	hs := newFormsHandles(app, before, 2)
	if len(hs) < 2 {
		t.Fatal("main window/label missing after lifecycle")
	}
	status := hs[1]
	if got, err := app.Get(status, "TITLE"); err != nil || got != "modal done" {
		t.Errorf("status after ShowModal = %q, %v; want %q", got, err, "modal done")
	}
	if kind, err := app.Kind(hs[0]); err != nil || kind != forms.Form {
		t.Errorf("main window after lifecycle = %q, %v; want Form", kind, err)
	}
	defer app.Destroy(hs[0])
}

// testFormsVMNotesSample compiles and runs the flagship examples/notes.plain
// notebook, then delivers a native-style close to the main window and checks
// that the script exits cleanly after initializing its JSON notebook file.
func testFormsVMNotesSample(t *testing.T) {
	sourceBytes, err := os.ReadFile("../../examples/notes.plain")
	if err != nil {
		t.Fatalf("read examples/notes.plain: %v", err)
	}
	source := string(sourceBytes)
	notesFile := filepath.Join(t.TempDir(), "notes.json")
	seed := `{"version":1,"notes":[{"title":"E2E Note","body":"hello","category":"Work","pinned":true}]}`
	if err := os.WriteFile(notesFile, []byte(seed), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PLAIN_NOTES_FILE", notesFile)

	l := parser.NewLexer(source)
	p := parser.NewParser(l)
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse errors: %v", p.ErrorList())
	}
	c := compiler.New()
	if err := c.Compile(program); err != nil {
		t.Fatalf("compile error: %v", err)
	}
	chunk := c.Bytecode()
	chunk.Source = source
	machine := NewVM(chunk)

	app := modules.FormsApp()
	if err := app.Init(); err != nil {
		t.Skipf("display unavailable: %v", err)
	}
	before := snapshotHandles(app)
	stopped := make(chan struct{})
	driverDone := make(chan error, 1)
	go func() {
		defer close(driverDone)
		deadline := time.Now().Add(8 * time.Second)
		var mainWin forms.Handle
		for time.Now().Before(deadline) {
			for _, h := range app.Handles() {
				if before[h] {
					continue
				}
				if k, err := app.Kind(h); err == nil && k == forms.Form {
					mainWin = h
					break
				}
			}
			if mainWin != forms.Zero && app.LoopLevel() > 0 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if mainWin == forms.Zero || app.LoopLevel() == 0 {
			app.Stop()
			driverDone <- fmt.Errorf("notes.plain did not show its main Form")
			return
		}
		time.Sleep(100 * time.Millisecond)
		app.Post(mainWin, "CLOSE")
		select {
		case <-stopped:
			driverDone <- nil
		case <-time.After(6 * time.Second):
			app.Stop()
			driverDone <- fmt.Errorf("notes.plain did not exit after CLOSE")
		}
	}()

	if err := machine.Run(); err != nil {
		close(stopped)
		t.Fatalf("VM error: %v", err)
	}
	close(stopped)
	if err := <-driverDone; err != nil {
		t.Fatal(err)
	}
	if got := app.LoopLevel(); got != 0 {
		t.Errorf("LoopLevel after notes close = %d, want 0", got)
	}
	// On the UI thread again: confirm the seeded notebook was loaded.
	var loaded bool
	for _, h := range app.Handles() {
		if before[h] {
			continue
		}
		if k, err := app.Kind(h); err == nil && k == forms.Label {
			if got, err := app.Get(h, "TITLE"); err == nil && strings.Contains(got, "Note 1 of 1") && strings.Contains(got, "5 chars") {
				loaded = true
				break
			}
		}
	}
	if !loaded {
		t.Error("notes.plain did not load seeded notebook")
	}
	for _, h := range app.Handles() {
		if !before[h] {
			app.Destroy(h)
		}
	}
	if _, err := os.Stat(notesFile); err != nil {
		t.Fatalf("seeded notebook disappeared: %v", err)
	}
}
