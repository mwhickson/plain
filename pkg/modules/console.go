package modules

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"plain/pkg/value"
	"strings"
)

var (
	stdinReader     *bufio.Reader
	stdinReaderFile *os.File
)

// consoleInputReader keeps a single buffered reader for os.Stdin. Creating a
// new reader for every Input() call can discard lines that were buffered from
// a pipe along with the first one.
func consoleInputReader() *bufio.Reader {
	if stdinReader == nil || stdinReaderFile != os.Stdin {
		stdinReader = bufio.NewReader(os.Stdin)
		stdinReaderFile = os.Stdin
	}
	return stdinReader
}

func GetConsoleModule() value.Value {
	consoleMap := map[string]value.Value{
		"Print": value.Value{
			Type: value.ValBuiltin,
			Obj: value.BuiltinFunction(func(args []value.Value) (value.Value, error) {
				var parts []string
				for _, arg := range args {
					parts = append(parts, arg.String())
				}
				fmt.Print(strings.Join(parts, " "))
				return value.NewNone(), nil
			}),
		},
		"PrintLine": value.Value{
			Type: value.ValBuiltin,
			Obj: value.BuiltinFunction(func(args []value.Value) (value.Value, error) {
				var parts []string
				for _, arg := range args {
					parts = append(parts, arg.String())
				}
				fmt.Println(strings.Join(parts, " "))
				return value.NewNone(), nil
			}),
		},
		"Input": value.Value{
			Type: value.ValBuiltin,
			Obj: value.BuiltinFunction(func(args []value.Value) (value.Value, error) {
				if len(args) > 0 {
					fmt.Print(args[0].String())
				}
				reader := consoleInputReader()
				text, err := reader.ReadString('\n')
				if err != nil && !(err == io.EOF && len(text) > 0) {
					return value.NewString(""), err
				}
				text = strings.TrimRight(text, "\r\n")
				return value.NewString(text), nil
			}),
		},
		"Clear": value.Value{
			Type: value.ValBuiltin,
			Obj: value.BuiltinFunction(func(args []value.Value) (value.Value, error) {
				if len(args) != 0 {
					return value.NewNone(), fmt.Errorf("Console.Clear() takes 0 arguments")
				}
				// Clear screen ANSI escape sequence
				fmt.Print("\033[H\033[2J")
				return value.NewNone(), nil
			}),
		},
		"Cls": value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(func(args []value.Value) (value.Value, error) {
			return GetConsoleModule().Obj.(map[string]value.Value)["Clear"].Obj.(value.BuiltinFunction)(args)
		})},
		"WriteLine": value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(func(args []value.Value) (value.Value, error) {
			return GetConsoleModule().Obj.(map[string]value.Value)["PrintLine"].Obj.(value.BuiltinFunction)(args)
		})},
	}

	return value.Value{
		Type: value.ValStruct,
		Obj:  consoleMap,
	}
}
