package modules

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"plain/pkg/value"
)

type logLevel int

const (
	logLevelDebug logLevel = iota
	logLevelInfo
	logLevelWarn
	logLevelError
)

var logState = struct {
	sync.Mutex
	level logLevel
	file  *os.File
}{
	level: logLevelInfo,
}

func GetLogModule() value.Value {
	return value.Value{
		Type: value.ValStruct,
		Obj: map[string]value.Value{
			"Debug":         {Type: value.ValBuiltin, Obj: value.BuiltinFunction(logDebug)},
			"Error":         {Type: value.ValBuiltin, Obj: value.BuiltinFunction(logError)},
			"Info":          {Type: value.ValBuiltin, Obj: value.BuiltinFunction(logInfo)},
			"SetLevel":      {Type: value.ValBuiltin, Obj: value.BuiltinFunction(logSetLevel)},
			"SetOutputFile": {Type: value.ValBuiltin, Obj: value.BuiltinFunction(logSetOutputFile)},
			"Warn":          {Type: value.ValBuiltin, Obj: value.BuiltinFunction(logWarn)},
			"Warning":       {Type: value.ValBuiltin, Obj: value.BuiltinFunction(logWarn)},
		},
	}
}

func logDebug(args []value.Value) (value.Value, error) {
	return emitLog(logLevelDebug, "Debug", args)
}

func logInfo(args []value.Value) (value.Value, error) {
	return emitLog(logLevelInfo, "Info", args)
}

func logWarn(args []value.Value) (value.Value, error) {
	return emitLog(logLevelWarn, "Warn", args)
}

func logError(args []value.Value) (value.Value, error) {
	return emitLog(logLevelError, "Error", args)
}

func logSetLevel(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("Log.SetLevel() requires (String level)")
	}
	var level logLevel
	switch strings.ToLower(args[0].Str) {
	case "debug":
		level = logLevelDebug
	case "info":
		level = logLevelInfo
	case "warn":
		level = logLevelWarn
	case "error":
		level = logLevelError
	default:
		return value.NewNone(), fmt.Errorf("Log.SetLevel() level must be Debug, Info, Warn, or Error")
	}
	logState.Lock()
	logState.level = level
	logState.Unlock()
	return value.NewNone(), nil
}

func logSetOutputFile(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("Log.SetOutputFile() requires (String path)")
	}

	var next *os.File
	if args[0].Str != "" {
		file, err := os.OpenFile(args[0].Str, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			return value.NewNone(), fmt.Errorf("Log.SetOutputFile() could not open %q: %w", args[0].Str, err)
		}
		next = file
	}

	logState.Lock()
	previous := logState.file
	logState.file = next
	logState.Unlock()

	if previous != nil {
		if err := previous.Close(); err != nil {
			return value.NewNone(), fmt.Errorf("Log.SetOutputFile() changed the output but could not close the previous file: %w", err)
		}
	}
	return value.NewNone(), nil
}

func emitLog(level logLevel, label string, args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("Log.%s() requires (String message [, Struct or Map fields])", label)
	}

	fields := map[string]any{}
	if len(args) == 2 {
		if args[1].Type != value.ValStruct && args[1].Type != value.ValMap {
			return value.NewNone(), fmt.Errorf("Log.%s() fields must be a Struct or Map", label)
		}
		converted, err := plainValueToJSON(args[1])
		if err != nil {
			return value.NewNone(), fmt.Errorf("Log.%s() fields are not JSON-serializable: %w", label, err)
		}
		fields, _ = converted.(map[string]any)
		if fields == nil {
			return value.NewNone(), fmt.Errorf("Log.%s() fields must be a well-formed Struct or Map", label)
		}
	}

	record := struct {
		Timestamp string         `json:"timestamp"`
		Level     string         `json:"level"`
		Message   string         `json:"message"`
		Fields    map[string]any `json:"fields"`
	}{
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Level:     strings.ToLower(label),
		Message:   args[0].Str,
		Fields:    fields,
	}
	line, err := json.Marshal(record)
	if err != nil {
		return value.NewNone(), fmt.Errorf("Log.%s() could not encode log event: %w", label, err)
	}
	line = append(line, '\n')

	logState.Lock()
	defer logState.Unlock()
	if level < logState.level {
		return value.NewNone(), nil
	}
	writer := io.Writer(os.Stderr)
	if logState.file != nil {
		writer = logState.file
	}
	n, err := writer.Write(line)
	if err != nil {
		return value.NewNone(), fmt.Errorf("Log.%s() could not write log event: %w", label, err)
	}
	if n != len(line) {
		return value.NewNone(), fmt.Errorf("Log.%s() could not write log event: %w", label, io.ErrShortWrite)
	}
	return value.NewNone(), nil
}
