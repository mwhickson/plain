package modules

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"

	"plain/pkg/value"
)

const debuggingMaxInspectDepth = 64

var debuggingState struct {
	sync.RWMutex
	enabled bool
}

var debuggingOutputMu sync.Mutex

func GetDebuggingModule() value.Value {
	return value.Value{
		Type: value.ValStruct,
		Obj: map[string]value.Value{
			"Dump":       {Type: value.ValBuiltin, Obj: value.BuiltinFunction(debuggingInspect)},
			"Inspect":    {Type: value.ValBuiltin, Obj: value.BuiltinFunction(debuggingInspect)},
			"SetEnabled": {Type: value.ValBuiltin, Obj: value.BuiltinFunction(debuggingSetEnabled)},
			"Trace":      {Type: value.ValBuiltin, Obj: value.BuiltinFunction(debuggingTrace)},
		},
	}
}

func debuggingSetEnabled(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValBoolean {
		return value.NewNone(), fmt.Errorf("Debugging.SetEnabled() requires (Boolean enabled)")
	}
	debuggingState.Lock()
	debuggingState.enabled = args[0].Bool
	debuggingState.Unlock()
	return value.NewNone(), nil
}

func debuggingInspect(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 {
		return value.NewNone(), fmt.Errorf("Debugging.Inspect() requires (value [, String label])")
	}
	if len(args) == 2 && args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("Debugging.Inspect() optional label must be String")
	}
	formatted, err := formatDebugValue(args[0], 0)
	if err != nil {
		return value.NewNone(), fmt.Errorf("Debugging.Inspect() failed: %w", err)
	}
	if len(args) == 2 && args[1].Str != "" {
		formatted = args[1].Str + ": " + formatted
	}
	if err := writeDebuggingOutput(formatted); err != nil {
		return value.NewNone(), fmt.Errorf("Debugging.Inspect() failed: %w", err)
	}
	return value.NewNone(), nil
}

func debuggingTrace(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("Debugging.Trace() requires (String message)")
	}
	if err := writeDebuggingOutput("TRACE: " + args[0].Str); err != nil {
		return value.NewNone(), fmt.Errorf("Debugging.Trace() failed: %w", err)
	}
	return value.NewNone(), nil
}

func writeDebuggingOutput(message string) error {
	debuggingState.RLock()
	enabled := debuggingState.enabled
	debuggingState.RUnlock()
	if !enabled {
		return nil
	}
	debuggingOutputMu.Lock()
	_, err := fmt.Fprintln(os.Stderr, message)
	debuggingOutputMu.Unlock()
	if err != nil {
		return fmt.Errorf("could not write diagnostic output: %w", err)
	}
	return nil
}

func formatDebugValue(v value.Value, depth int) (string, error) {
	if depth > debuggingMaxInspectDepth {
		return "<depth-limit>", nil
	}
	switch v.Type {
	case value.ValNone:
		return "None", nil
	case value.ValBoolean:
		return v.String(), nil
	case value.ValNumeric:
		return v.String(), nil
	case value.ValString:
		return strconv.Quote(v.Str), nil
	case value.ValList:
		items, ok := v.Obj.([]value.Value)
		if !ok {
			return "", fmt.Errorf("malformed List")
		}
		formatted := make([]string, len(items))
		for i, item := range items {
			child, err := formatDebugValue(item, depth+1)
			if err != nil {
				return "", fmt.Errorf("List item %d: %w", i+1, err)
			}
			formatted[i] = child
		}
		return "[" + strings.Join(formatted, ", ") + "]", nil
	case value.ValStruct:
		fields, ok := v.Obj.(map[string]value.Value)
		if !ok {
			return "", fmt.Errorf("malformed Struct")
		}
		names := make([]string, 0, len(fields))
		for name := range fields {
			names = append(names, name)
		}
		sort.Strings(names)
		formatted := make([]string, len(names))
		for i, name := range names {
			child, err := formatDebugValue(fields[name], depth+1)
			if err != nil {
				return "", fmt.Errorf("Struct field %q: %w", name, err)
			}
			formatted[i] = strconv.Quote(name) + ": " + child
		}
		return "{" + strings.Join(formatted, ", ") + "}", nil
	case value.ValMap:
		m, ok := v.Obj.(*value.MapObject)
		if !ok || m == nil {
			return "", fmt.Errorf("malformed Map")
		}
		formatted := make([]string, len(m.Entries))
		for i, entry := range m.Entries {
			key, err := formatDebugValue(entry.Key, depth+1)
			if err != nil {
				return "", fmt.Errorf("Map entry %d key: %w", i+1, err)
			}
			item, err := formatDebugValue(entry.Value, depth+1)
			if err != nil {
				return "", fmt.Errorf("Map entry %d value: %w", i+1, err)
			}
			formatted[i] = key + ": " + item
		}
		return "Map{" + strings.Join(formatted, ", ") + "}", nil
	default:
		return v.String(), nil
	}
}
