package modules

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf8"

	"plain/pkg/value"
)

type csvOptions struct {
	delimiter rune
	header    bool
}

func GetCSVModule() value.Value {
	return value.Value{
		Type: value.ValStruct,
		Obj: map[string]value.Value{
			"Parse":     value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(csvParse)},
			"Read":      value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(csvParse)},
			"Stringify": value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(csvStringify)},
			"Write":     value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(csvStringify)},
		},
	}
}

func csvParse(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("CSV.Parse() requires (String text [, Map options])")
	}
	options, err := parseCSVOptions(args[1:], "CSV.Parse()")
	if err != nil {
		return value.NewNone(), err
	}

	reader := csv.NewReader(strings.NewReader(args[0].Str))
	reader.Comma = options.delimiter
	if !options.header {
		reader.FieldsPerRecord = -1
		records, err := reader.ReadAll()
		if err != nil {
			return value.NewNone(), fmt.Errorf("CSV.Parse() failed: %w", err)
		}
		return csvListRows(records), nil
	}

	headers, err := reader.Read()
	if err == io.EOF {
		return value.Value{Type: value.ValList, Obj: []value.Value{}}, nil
	}
	if err != nil {
		return value.NewNone(), fmt.Errorf("CSV.Parse() failed: %w", err)
	}
	if err := validateCSVHeaders(headers, "CSV.Parse()"); err != nil {
		return value.NewNone(), err
	}

	records, err := reader.ReadAll()
	if err != nil {
		return value.NewNone(), fmt.Errorf("CSV.Parse() failed: %w", err)
	}
	rows := make([]value.Value, len(records))
	for rowIndex, record := range records {
		fields := make(map[string]value.Value, len(headers))
		for columnIndex, header := range headers {
			fields[header] = value.NewString(record[columnIndex])
		}
		rows[rowIndex] = value.Value{Type: value.ValStruct, Obj: fields}
	}
	return value.Value{Type: value.ValList, Obj: rows}, nil
}

func csvStringify(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 || args[0].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("CSV.Stringify() requires (List rows [, Map options])")
	}
	options, err := parseCSVOptions(args[1:], "CSV.Stringify()")
	if err != nil {
		return value.NewNone(), err
	}

	rows, ok := args[0].Obj.([]value.Value)
	if !ok {
		return value.NewNone(), fmt.Errorf("CSV.Stringify() requires a well-formed List")
	}
	if len(rows) == 0 {
		return value.NewString(""), nil
	}

	rowType := rows[0].Type
	if rowType != value.ValList && rowType != value.ValStruct {
		return value.NewNone(), fmt.Errorf("CSV.Stringify() row 1 must be a List or Struct, got %s", rowType)
	}
	if options.header && rowType != value.ValStruct {
		return value.NewNone(), fmt.Errorf("CSV.Stringify() Header requires Struct rows")
	}

	var headers []string
	if rowType == value.ValStruct {
		fields, ok := rows[0].Obj.(map[string]value.Value)
		if !ok {
			return value.NewNone(), fmt.Errorf("CSV.Stringify() row 1 is a malformed Struct")
		}
		headers = make([]string, 0, len(fields))
		for name := range fields {
			headers = append(headers, name)
		}
		sort.Strings(headers)
		if len(headers) == 0 {
			return value.NewNone(), fmt.Errorf("CSV.Stringify() Struct rows must contain at least one field")
		}
		if options.header {
			if err := validateCSVHeaders(headers, "CSV.Stringify()"); err != nil {
				return value.NewNone(), err
			}
		}
	}

	var output bytes.Buffer
	writer := csv.NewWriter(&output)
	writer.Comma = options.delimiter
	if rowType == value.ValStruct && options.header {
		if err := writer.Write(headers); err != nil {
			return value.NewNone(), fmt.Errorf("CSV.Stringify() failed: %w", err)
		}
	}

	for rowIndex, row := range rows {
		if row.Type != rowType {
			return value.NewNone(), fmt.Errorf("CSV.Stringify() row %d has type %s; all rows must use the same type", rowIndex+1, row.Type)
		}

		var record []string
		if rowType == value.ValList {
			items, ok := row.Obj.([]value.Value)
			if !ok {
				return value.NewNone(), fmt.Errorf("CSV.Stringify() row %d is a malformed List", rowIndex+1)
			}
			if len(items) == 0 {
				return value.NewNone(), fmt.Errorf("CSV.Stringify() row %d has no fields", rowIndex+1)
			}
			record = make([]string, len(items))
			for columnIndex, item := range items {
				record[columnIndex], err = csvCell(item)
				if err != nil {
					return value.NewNone(), fmt.Errorf("CSV.Stringify() row %d column %d: %w", rowIndex+1, columnIndex+1, err)
				}
			}
		} else {
			fields, ok := row.Obj.(map[string]value.Value)
			if !ok {
				return value.NewNone(), fmt.Errorf("CSV.Stringify() row %d is a malformed Struct", rowIndex+1)
			}
			if len(fields) != len(headers) {
				return value.NewNone(), fmt.Errorf("CSV.Stringify() row %d has a different set of Struct fields", rowIndex+1)
			}
			record = make([]string, len(headers))
			for columnIndex, header := range headers {
				item, exists := fields[header]
				if !exists {
					return value.NewNone(), fmt.Errorf("CSV.Stringify() row %d has a different set of Struct fields", rowIndex+1)
				}
				record[columnIndex], err = csvCell(item)
				if err != nil {
					return value.NewNone(), fmt.Errorf("CSV.Stringify() row %d field %q: %w", rowIndex+1, header, err)
				}
			}
		}

		if err := writer.Write(record); err != nil {
			return value.NewNone(), fmt.Errorf("CSV.Stringify() failed: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return value.NewNone(), fmt.Errorf("CSV.Stringify() failed: %w", err)
	}
	return value.NewString(output.String()), nil
}

func parseCSVOptions(args []value.Value, functionName string) (csvOptions, error) {
	options := csvOptions{delimiter: ','}
	if len(args) == 0 {
		return options, nil
	}
	if len(args) != 1 || args[0].Type != value.ValMap {
		return options, fmt.Errorf("%s options must be a Map", functionName)
	}

	mapObject, ok := args[0].Obj.(*value.MapObject)
	if !ok || mapObject == nil {
		return options, fmt.Errorf("%s options must be a well-formed Map", functionName)
	}
	seen := make(map[string]bool, len(mapObject.Entries))
	for _, entry := range mapObject.Entries {
		if entry.Key.Type != value.ValString {
			return options, fmt.Errorf("%s option keys must be Strings", functionName)
		}
		name := entry.Key.Str
		if seen[name] {
			return options, fmt.Errorf("%s option %q is duplicated", functionName, name)
		}
		seen[name] = true
		switch name {
		case "Delimiter":
			delimiter, err := csvDelimiter(entry.Value)
			if err != nil {
				return options, fmt.Errorf("%s option %q: %w", functionName, name, err)
			}
			options.delimiter = delimiter
		case "Header":
			if entry.Value.Type != value.ValBoolean {
				return options, fmt.Errorf("%s option %q must be Boolean", functionName, name)
			}
			options.header = entry.Value.Bool
		default:
			return options, fmt.Errorf("%s does not support option %q", functionName, name)
		}
	}
	return options, nil
}

func csvDelimiter(v value.Value) (rune, error) {
	if v.Type != value.ValString || !utf8.ValidString(v.Str) || utf8.RuneCountInString(v.Str) != 1 {
		return 0, fmt.Errorf("must be a one-character String")
	}
	delimiter, _ := utf8.DecodeRuneInString(v.Str)
	if delimiter == utf8.RuneError || delimiter == 0 || delimiter == '\r' || delimiter == '\n' || delimiter == '"' {
		return 0, fmt.Errorf("must not be a quote, line break, or invalid rune")
	}
	return delimiter, nil
}

func validateCSVHeaders(headers []string, functionName string) error {
	seen := make(map[string]bool, len(headers))
	for index, header := range headers {
		if header == "" {
			return fmt.Errorf("%s header column %d is empty", functionName, index+1)
		}
		if seen[header] {
			return fmt.Errorf("%s header %q is duplicated", functionName, header)
		}
		seen[header] = true
	}
	return nil
}

func csvListRows(records [][]string) value.Value {
	rows := make([]value.Value, len(records))
	for rowIndex, record := range records {
		items := make([]value.Value, len(record))
		for columnIndex, field := range record {
			items[columnIndex] = value.NewString(field)
		}
		rows[rowIndex] = value.Value{Type: value.ValList, Obj: items}
	}
	return value.Value{Type: value.ValList, Obj: rows}
}

func csvCell(v value.Value) (string, error) {
	switch v.Type {
	case value.ValNone:
		return "", nil
	case value.ValBoolean, value.ValNumeric, value.ValString:
		return v.String(), nil
	default:
		return "", fmt.Errorf("cannot write a %s value as a CSV field", v.Type)
	}
}
