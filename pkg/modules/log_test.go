package modules

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plain/pkg/value"
)

func TestLogLevelsAndStructuredOutput(t *testing.T) {
	resetLogState(t)
	module := GetLogModule()
	fields := value.Value{Type: value.ValStruct, Obj: map[string]value.Value{
		"user":    value.NewString("Ada"),
		"attempt": value.NewNumeric(3),
	}}
	mapFields := value.Value{Type: value.ValMap, Obj: &value.MapObject{Entries: []value.MapEntry{
		{Key: value.NewString("source"), Value: value.NewString("test")},
	}}}

	output := captureLogStderr(t, func() {
		callModule(t, module, "Debug", value.NewString("hidden"))
		if got := callModule(t, module, "Info", value.NewString("started"), fields); got.Type != value.ValNone {
			t.Errorf("Info() returned %s, want None", got.Type)
		}
		callModule(t, module, "SetLevel", value.NewString("wArN"))
		callModule(t, module, "Info", value.NewString("also hidden"))
		callModule(t, module, "Warn", value.NewString("slow"), mapFields)
		callModule(t, module, "Warning", value.NewString("alias"))
		callModule(t, module, "Error", value.NewString("failed"))
	})
	lines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("got %d log lines, want 4: %q", len(lines), output)
	}
	records := make([]map[string]any, len(lines))
	for i, line := range lines {
		if err := json.Unmarshal([]byte(line), &records[i]); err != nil {
			t.Fatalf("log line %d is not JSON: %v", i+1, err)
		}
		timestamp, ok := records[i]["timestamp"].(string)
		if !ok {
			t.Fatalf("log line %d timestamp = %v, want String", i+1, records[i]["timestamp"])
		}
		if _, err := time.Parse(time.RFC3339Nano, timestamp); err != nil {
			t.Errorf("log line %d timestamp %q is invalid: %v", i+1, timestamp, err)
		}
	}

	if records[0]["level"] != "info" || records[0]["message"] != "started" {
		t.Errorf("default-level record = %v", records[0])
	}
	firstFields, ok := records[0]["fields"].(map[string]any)
	if !ok || firstFields["user"] != "Ada" || firstFields["attempt"] != float64(3) {
		t.Errorf("structured fields = %v", records[0]["fields"])
	}
	if records[1]["level"] != "warn" || records[1]["message"] != "slow" {
		t.Errorf("Warn record = %v", records[1])
	}
	secondFields, ok := records[1]["fields"].(map[string]any)
	if !ok || secondFields["source"] != "test" {
		t.Errorf("Map fields = %v", records[1]["fields"])
	}
	if records[2]["level"] != "warn" || records[2]["message"] != "alias" {
		t.Errorf("Warning alias record = %v", records[2])
	}
	if records[3]["level"] != "error" || records[3]["message"] != "failed" {
		t.Errorf("Error record = %v", records[3])
	}
}

func TestLogOutputFileAppendsAndCanBeReset(t *testing.T) {
	resetLogState(t)
	module := GetLogModule()
	path := filepath.Join(t.TempDir(), "application.jsonl")
	if err := os.WriteFile(path, []byte("existing\n"), 0600); err != nil {
		t.Fatal(err)
	}
	callModule(t, module, "SetOutputFile", value.NewString(path))
	callModule(t, module, "Info", value.NewString("file event"))
	if _, err := logSetOutputFile([]value.Value{value.NewString(t.TempDir())}); err == nil {
		t.Fatal("SetOutputFile accepted a directory")
	}
	callModule(t, module, "Error", value.NewString("after failed reconfigure"))
	callModule(t, module, "SetOutputFile", value.NewString(""))
	output, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
	if len(lines) != 3 || lines[0] != "existing" {
		t.Fatalf("file output = %q, want existing line plus two appended records", output)
	}
	for _, line := range lines[1:] {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("file record is not JSON: %v", err)
		}
	}

	stderr := captureLogStderr(t, func() {
		callModule(t, module, "Warn", value.NewString("stderr restored"))
	})
	if !strings.Contains(stderr, `"message":"stderr restored"`) {
		t.Fatalf("empty output path did not restore stderr: %q", stderr)
	}
}

func TestLogRejectsInvalidArguments(t *testing.T) {
	module := GetLogModule()
	exports := module.Obj.(map[string]value.Value)
	tests := []struct {
		name   string
		method string
		args   []value.Value
	}{
		{"missing message", "Info", nil},
		{"non-string message", "Info", []value.Value{value.NewNumeric(1)}},
		{"invalid fields type", "Warn", []value.Value{value.NewString("message"), value.NewNumeric(1)}},
		{"non-string Map key", "Error", []value.Value{
			value.NewString("message"),
			{Type: value.ValMap, Obj: &value.MapObject{Entries: []value.MapEntry{
				{Key: value.NewNumeric(1), Value: value.NewString("value")},
			}}},
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fn := exports[test.method].Obj.(value.BuiltinFunction)
			if _, err := fn(test.args); err == nil {
				t.Fatal("accepted invalid arguments")
			}
		})
	}

	if _, err := logSetLevel([]value.Value{value.NewString("verbose")}); err == nil {
		t.Fatal("SetLevel accepted an unknown severity")
	}
	if _, err := logSetLevel([]value.Value{value.NewBoolean(true)}); err == nil {
		t.Fatal("SetLevel accepted a non-String severity")
	}
	if _, err := logSetOutputFile([]value.Value{value.NewBoolean(true)}); err == nil {
		t.Fatal("SetOutputFile accepted a non-String path")
	}
}

func resetLogState(t *testing.T) {
	t.Helper()
	if _, err := logSetOutputFile([]value.Value{value.NewString("")}); err != nil {
		t.Fatal(err)
	}
	if _, err := logSetLevel([]value.Value{value.NewString("Info")}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := logSetOutputFile([]value.Value{value.NewString("")}); err != nil {
			t.Errorf("reset Log output: %v", err)
		}
		if _, err := logSetLevel([]value.Value{value.NewString("Info")}); err != nil {
			t.Errorf("reset Log level: %v", err)
		}
	})
}

func captureLogStderr(t *testing.T, fn func()) string {
	t.Helper()
	oldStderr := os.Stderr
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = writer
	defer func() {
		os.Stderr = oldStderr
		reader.Close()
		writer.Close()
	}()

	fn()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stderr = oldStderr
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
