package forms

import "testing"

func TestToggleStateValue(t *testing.T) {
	if got := toggleStateValue(1); got != "YES" {
		t.Errorf("toggleStateValue(1) = %q, want YES", got)
	}
	if got := toggleStateValue(0); got != "NO" {
		t.Errorf("toggleStateValue(0) = %q, want NO", got)
	}
}
