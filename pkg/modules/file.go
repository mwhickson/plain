package modules

import (
	"fmt"
	"io"
	"os"
	"plain/pkg/value"
	"strings"
)

func GetFileModule() value.Value {
	fileModule := map[string]value.Value{
		"ReadText":   value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(fileReadText)},
		"WriteText":  value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(fileWriteText)},
		"AppendText": value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(fileAppendText)},
		"Exists":     value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(fileExists)},
		"ReadBytes":  value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(fileReadBytes)},
		"WriteBytes": value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(fileWriteBytes)},
		"Length":     value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(fileLength)},
		"ReadLines":  value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(fileReadLines)},
		"Copy":       value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(fileCopy)},
		"Move":       value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(fileMove)},
		"Delete":     value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(fileDelete)},
		"Size":       value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(fileLength)},
		"Remove":     value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(fileDelete)},
	}
	return value.Value{
		Type: value.ValStruct,
		Obj:  fileModule,
	}
}

func fileLength(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("File.Length() requires 1 String path argument")
	}
	info, err := os.Stat(args[0].Str)
	if err != nil {
		return value.NewNone(), err
	}
	if !info.Mode().IsRegular() {
		return value.NewNone(), fmt.Errorf("File.Length() path is not a regular file")
	}
	return value.NewNumeric(float64(info.Size())), nil
}
func fileReadLines(args []value.Value) (value.Value, error) {
	if (len(args) != 1 && len(args) != 2) || args[0].Type != value.ValString || (len(args) == 2 && args[1].Type != value.ValString) {
		return value.NewNone(), fmt.Errorf("File.ReadLines() requires (String path [, String lineSeparator])")
	}
	separator := "\n"
	if len(args) == 2 {
		separator = args[1].Str
	} else if os.PathSeparator == '\\' {
		separator = "\r\n"
	}
	if separator == "" {
		return value.NewNone(), fmt.Errorf("File.ReadLines() lineSeparator cannot be empty")
	}
	data, err := os.ReadFile(args[0].Str)
	if err != nil {
		return value.NewNone(), err
	}
	text := string(data)
	if text == "" {
		return value.Value{Type: value.ValList, Obj: []value.Value{}}, nil
	}
	lines := strings.Split(text, separator)
	if strings.HasSuffix(text, separator) {
		lines = lines[:len(lines)-1]
	}
	out := make([]value.Value, len(lines))
	for i, line := range lines {
		out[i] = value.NewString(line)
	}
	return value.Value{Type: value.ValList, Obj: out}, nil
}
func fileCopy(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValString || args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("File.Copy() requires (String path, String copyPath)")
	}
	source, err := os.Open(args[0].Str)
	if err != nil {
		return value.NewNone(), err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return value.NewNone(), err
	}
	if !info.Mode().IsRegular() {
		return value.NewNone(), fmt.Errorf("File.Copy() source is not a regular file")
	}
	dest, err := os.OpenFile(args[1].Str, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return value.NewNone(), err
	}
	_, copyErr := io.Copy(dest, source)
	closeErr := dest.Close()
	if copyErr != nil {
		return value.NewNone(), copyErr
	}
	if closeErr != nil {
		return value.NewNone(), closeErr
	}
	return value.NewNone(), nil
}
func fileMove(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValString || args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("File.Move() requires (String path, String newPath)")
	}
	if err := os.Rename(args[0].Str, args[1].Str); err != nil {
		return value.NewNone(), err
	}
	return value.NewNone(), nil
}
func fileDelete(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("File.Delete() requires 1 String path argument")
	}
	if err := os.Remove(args[0].Str); err != nil {
		return value.NewNone(), err
	}
	return value.NewNone(), nil
}

func fileReadText(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("File.ReadText() requires 1 String path argument")
	}
	data, err := os.ReadFile(args[0].Str)
	if err != nil {
		return value.NewNone(), err
	}
	return value.NewString(string(data)), nil
}

func fileWriteText(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValString || args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("File.WriteText() requires (String path, String content)")
	}
	err := os.WriteFile(args[0].Str, []byte(args[1].Str), 0644)
	if err != nil {
		return value.NewNone(), err
	}
	return value.NewNone(), nil
}

func fileAppendText(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValString || args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("File.AppendText() requires (String path, String content)")
	}
	f, err := os.OpenFile(args[0].Str, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return value.NewNone(), err
	}
	_, err = f.WriteString(args[1].Str)
	closeErr := f.Close()
	if err != nil {
		return value.NewNone(), err
	}
	if closeErr != nil {
		return value.NewNone(), closeErr
	}
	return value.NewNone(), nil
}

func fileExists(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("File.Exists() requires 1 String path argument")
	}
	_, err := os.Stat(args[0].Str)
	if err == nil {
		return value.NewBoolean(true), nil
	}
	if os.IsNotExist(err) {
		return value.NewBoolean(false), nil
	}
	return value.NewNone(), err
}

func fileReadBytes(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("File.ReadBytes() requires 1 String path argument")
	}
	data, err := os.ReadFile(args[0].Str)
	if err != nil {
		return value.NewNone(), err
	}
	list := make([]value.Value, len(data))
	for i, b := range data {
		list[i] = value.NewNumeric(float64(b))
	}
	return value.Value{Type: value.ValList, Obj: list}, nil
}

func fileWriteBytes(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValString || args[1].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("File.WriteBytes() requires (String path, List byteValues)")
	}
	list := args[1].Obj.([]value.Value)
	data := make([]byte, len(list))
	for i, item := range list {
		if item.Type != value.ValNumeric {
			return value.NewNone(), fmt.Errorf("File.WriteBytes() list elements must be Numeric bytes")
		}
		if item.Num < 0 || item.Num > 255 || item.Num != float64(byte(item.Num)) {
			return value.NewNone(), fmt.Errorf("File.WriteBytes() byte values must be whole numbers from 0 to 255")
		}
		data[i] = byte(item.Num)
	}
	err := os.WriteFile(args[0].Str, data, 0644)
	if err != nil {
		return value.NewNone(), err
	}
	return value.NewNone(), nil
}
