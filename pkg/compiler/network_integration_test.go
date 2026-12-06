package compiler_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"plain/pkg/compiler"
	"plain/pkg/parser"
	"plain/pkg/vm"
)

func TestNetworkModuleFromPlainAgainstLocalServer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("X-Fixture", "first")
		w.Header().Add("X-Fixture", "second")
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = fmt.Fprintf(w, "%s|%s|%s|%s",
			r.Method, r.URL.Query().Get("existing"), r.URL.Query().Get("q"),
			r.Header.Get("X-Token")+"|"+string(body))
	}))
	defer server.Close()

	source := fmt.Sprintf(`
Struct NetworkResponse
    Status As Numeric
    StatusText As String
    Headers As Map
    Body As String
    URL As String
End Struct

Function Check(condition As Boolean, label As String)
    If condition == False Then
        Console.PrintLine("FAIL: " + label)
        System.Exit(1)
    End If
End Function

Var options As Map = Map.Set(Map.Empty(), "Headers", Map.Set(Map.Empty(), "X-Token", "token-value"))
options = Map.Set(options, "Query", Map.Set(Map.Empty(), "q", "hello world"))
Var response As NetworkResponse = Network.Get(%q, options)
Check(response.Status == 202, "status code")
Check(response.StatusText == "Accepted", "status text")
Check(response.Body == "GET|yes|hello world|token-value|", "response body")
Check(String.InStr(response.URL, "existing=yes") > 0, "existing URL query")
Check(String.InStr(response.URL, "q=hello+world") > 0, "encoded query option")
Var fixtureHeaders As List = Map.Get(response.Headers, "X-Fixture")
Check(List.Len(fixtureHeaders) == 2, "multiple response header values")
Check(fixtureHeaders[1] == "first" And fixtureHeaders[2] == "second", "response header contents")

Var posted As NetworkResponse = Network.Post(%q, "posted body")
Check(posted.Body == "POST||||posted body", "POST body")
System.Exit(0)
`, server.URL+"/inspect?existing=yes", server.URL+"/inspect")

	p := parser.NewParser(parser.NewLexer(source))
	program := p.ParseProgram()
	if errors := p.Errors(); len(errors) != 0 {
		t.Fatalf("PLAIN parse errors: %v", errors)
	}
	compiled := compiler.New()
	if err := compiled.Compile(program); err != nil {
		t.Fatalf("PLAIN compile error: %v", err)
	}
	machine := vm.NewVM(compiled.Bytecode())
	if err := machine.Run(); err != nil {
		t.Fatalf("PLAIN runtime error: %v", err)
	}
	code, exited := machine.ExitCode()
	if !exited || code != 0 {
		t.Fatalf("PLAIN Network integration exited=%t code=%d; source output may have failed an assertion: %s",
			exited, code, strings.TrimSpace(source))
	}
}
