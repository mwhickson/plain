package main

import (
	"reflect"
	"testing"
)

func TestCommandAndArgs(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantCmd string
		wantArg string
	}{
		{name: "lowercase exit", input: "exit", wantCmd: "exit", wantArg: ""},
		{name: "uppercase exit", input: "  EXIT  ", wantCmd: "exit", wantArg: ""},
		{name: "mixed case quit", input: "\tQuit\t", wantCmd: "quit", wantArg: ""},
		{name: "command with no operand", input: "HELP", wantCmd: "help", wantArg: ""},
		{name: "filename with spaces", input: "SAVE  my session  file.plain", wantCmd: "save", wantArg: "my session  file.plain"},
		{name: "load filename with spaces", input: "  load C:\\My Files\\script.plain", wantCmd: "load", wantArg: "C:\\My Files\\script.plain"},
		{name: "edit operand", input: "Edit 12", wantCmd: "edit", wantArg: "12"},
		{name: "direct line", input: "  !10 + 20", wantCmd: "!10", wantArg: "+ 20"},
		{name: "blank input", input: "   ", wantCmd: "", wantArg: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, operand := commandAndArgs(tt.input)
			if cmd != tt.wantCmd || operand != tt.wantArg {
				t.Errorf("commandAndArgs(%q) = (%q, %q), want (%q, %q)", tt.input, cmd, operand, tt.wantCmd, tt.wantArg)
			}
		})
	}
}

func TestDirectSource(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantSource string
		wantDirect bool
	}{
		{name: "leading whitespace", input: "  !10 + 20", wantSource: "10 + 20", wantDirect: true},
		{name: "trimmed expression", input: "!  Console.Cls()  ", wantSource: "Console.Cls()", wantDirect: true},
		{name: "preserves operand case", input: "\t!Var x As Numeric = 1", wantSource: "Var x As Numeric = 1", wantDirect: true},
		{name: "bare bang", input: " ! ", wantSource: "", wantDirect: true},
		{name: "program mode", input: "  Var x As Numeric = 1", wantSource: "", wantDirect: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source, direct := directSource(tt.input)
			if source != tt.wantSource || direct != tt.wantDirect {
				t.Errorf("directSource(%q) = (%q, %v), want (%q, %v)", tt.input, source, direct, tt.wantSource, tt.wantDirect)
			}
		})
	}
}

func TestLoadLines(t *testing.T) {
	tests := []struct {
		name string
		data string
		want []string
	}{
		{
			name: "preserves indentation and skips blank lines",
			data: "    Var x As Numeric = 1\n\n   \t\n\tConsole.PrintLine(\"ok\")\nlast\n",
			want: []string{"    Var x As Numeric = 1", "\tConsole.PrintLine(\"ok\")", "last"},
		},
		{
			name: "strips trailing carriage returns",
			data: "  Indented\r\n\r\n\tSecond\r\n",
			want: []string{"  Indented", "\tSecond"},
		},
		{
			name: "empty file",
			data: "\n\r\n  \t",
			want: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := loadLines(tt.data)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("loadLines(%q) = %#v, want %#v", tt.data, got, tt.want)
			}
		})
	}
}

func TestUsageRequest(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantShow bool
		wantHelp bool
	}{
		{name: "repl mode", args: []string{"plain"}, wantShow: false, wantHelp: false},
		{name: "file mode", args: []string{"plain", "script.plain"}, wantShow: false, wantHelp: false},
		{name: "long help", args: []string{"plain", "--help"}, wantShow: true, wantHelp: true},
		{name: "short help", args: []string{"plain", "-h"}, wantShow: true, wantHelp: true},
		{name: "extra arguments", args: []string{"plain", "a.plain", "b.plain"}, wantShow: true, wantHelp: false},
		{name: "help with extra arguments", args: []string{"plain", "--help", "extra"}, wantShow: true, wantHelp: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			show, help := usageRequest(tt.args)
			if show != tt.wantShow || help != tt.wantHelp {
				t.Errorf("usageRequest(%q) = (%v, %v), want (%v, %v)", tt.args, show, help, tt.wantShow, tt.wantHelp)
			}
		})
	}
}
