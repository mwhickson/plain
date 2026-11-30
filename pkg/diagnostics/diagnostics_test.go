package diagnostics_test

import (
	"errors"
	"plain/pkg/diagnostics"
	"strings"
	"testing"
)

func TestSourceLine(t *testing.T) {
	source := "first\r\n  second  \r\nthird"

	tests := []struct {
		line int
		want string
	}{
		{line: 0, want: ""},
		{line: 1, want: "first"},
		{line: 2, want: "  second  "},
		{line: 3, want: "third"},
		{line: 4, want: ""},
	}

	for _, test := range tests {
		if got := diagnostics.SourceLine(source, test.line); got != test.want {
			t.Errorf("SourceLine(source, %d) = %q, want %q", test.line, got, test.want)
		}
	}
}

func TestNewPreservesMessageAndFirstLocation(t *testing.T) {
	base := errors.New("boom")
	inner := diagnostics.New(7, base)
	outer := diagnostics.New(99, inner)

	if got := outer.Error(); got != "boom" {
		t.Fatalf("Error() = %q, want %q", got, "boom")
	}
	if got := diagnostics.Line(outer); got != 7 {
		t.Fatalf("Line() = %d, want 7", got)
	}
	if !errors.Is(outer, base) {
		t.Fatal("located error no longer unwraps to the original error")
	}
}

func TestFormat(t *testing.T) {
	source := "Var x As Numeric = 1\nVar y As String = 2\n"

	located := diagnostics.New(2, errors.New("type mismatch"))
	got := diagnostics.Format(located, source)
	want := "line 2: type mismatch\n    Var y As String = 2"
	if got != want {
		t.Fatalf("Format(located) = %q, want %q", got, want)
	}

	unknown := errors.New("no location")
	if got := diagnostics.Format(unknown, source); got != "no location" {
		t.Fatalf("Format(unknown) = %q, want %q", got, "no location")
	}

	missingSource := diagnostics.New(9, errors.New("boom"))
	if got := diagnostics.Format(missingSource, source); !strings.Contains(got, "line 9: boom") {
		t.Fatalf("Format(missing source) = %q, want it to contain %q", got, "line 9: boom")
	}
}

func TestFormatForHandlerAddsTrailingNewlineWithSource(t *testing.T) {
	source := "Var x As Numeric = 1\nVar y As String = 2\n"
	located := diagnostics.New(2, errors.New("type mismatch"))

	if got, want := diagnostics.FormatForHandler(located, source), "line 2: type mismatch\n    Var y As String = 2\n"; got != want {
		t.Fatalf("FormatForHandler(located) = %q, want %q", got, want)
	}

	missingSource := diagnostics.New(9, errors.New("boom"))
	if got, want := diagnostics.FormatForHandler(missingSource, source), "line 9: boom"; got != want {
		t.Fatalf("FormatForHandler(missing source) = %q, want %q", got, want)
	}
}
