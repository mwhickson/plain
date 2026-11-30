// Package diagnostics provides source-location metadata for compiler and VM errors.
package diagnostics

import (
	"errors"
	"fmt"
	"strings"
)

// LocatedError attaches a 1-based source line to an error without changing
// the error's message. Existing callers that only use Error() keep seeing the
// original text; console tooling can use Line/Format to add source context.
type LocatedError struct {
	Line int
	Err  error
}

// New returns err annotated with line. If err is already located, the first
// (innermost) location is preserved.
func New(line int, err error) error {
	if err == nil || line <= 0 {
		return err
	}
	var located *LocatedError
	if errors.As(err, &located) {
		return err
	}
	return &LocatedError{Line: line, Err: err}
}

func (e *LocatedError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func (e *LocatedError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Line returns the innermost recorded source line, or 0 when unknown.
func Line(err error) int {
	var located *LocatedError
	if errors.As(err, &located) {
		return located.Line
	}
	return 0
}

// SourceLine returns the original source text for a 1-based line number.
func SourceLine(source string, line int) string {
	if line <= 0 {
		return ""
	}
	normalized := strings.ReplaceAll(source, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	if line > len(lines) {
		return ""
	}
	return strings.TrimSuffix(lines[line-1], "\r")
}

// Format renders an error with its source line when that information is known.
func Format(err error, source string) string {
	if err == nil {
		return ""
	}
	line := Line(err)
	if line <= 0 {
		return err.Error()
	}
	sourceLine := SourceLine(source, line)
	if sourceLine == "" {
		return fmt.Sprintf("line %d: %s", line, err)
	}
	return fmt.Sprintf("line %d: %s\n    %s", line, err, sourceLine)
}

// FormatForHandler renders an error for delivery to a user error handler. It
// matches Format but adds a trailing newline when a source line is included,
// so handlers using Console.Print do not run consecutive messages together.
func FormatForHandler(err error, source string) string {
	if err == nil {
		return ""
	}
	line := Line(err)
	if line <= 0 || SourceLine(source, line) == "" {
		return Format(err, source)
	}
	return Format(err, source) + "\n"
}
