package vm

import (
	"testing"
	"time"

	"plain/pkg/compiler"
	"plain/pkg/forms"
	"plain/pkg/modules"
	"plain/pkg/parser"
)

// TestFormsVMCallbacks compiles and runs a PLAIN program that registers native
// GUI callbacks, then fires those callbacks to prove the host->VM trampoline
// executes PLAIN functions/closures on the UI thread.
func TestFormsVMCallbacks(t *testing.T) {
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

	// A worker goroutine delivers a UI-thread message via PostMessage once the
	// PLAIN script has created its form (first handle, ID 1).
	posted := make(chan struct{})
	go func() {
		deadline := time.Now().Add(5 * time.Second)
		for app.LiveCount() < 3 && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if app.LiveCount() < 3 {
			close(posted)
			return
		}
		time.Sleep(50 * time.Millisecond)
		app.Post(forms.Handle(1), "ui-ping ✓")
		close(posted)
	}()

	if err := machine.Run(); err != nil {
		t.Fatalf("VM error: %v", err)
	}
	<-posted

	form := forms.Handle(1)
	kind, err := app.Kind(form)
	if err != nil || kind != forms.Form {
		t.Fatalf("handle 1 kind = %q, %v; want Form", kind, err)
	}
	var label, button forms.Handle
	for h := forms.Handle(2); h <= forms.Handle(app.LiveCount()); h++ {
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
