package modules

import (
	"encoding/json"
	"fmt"
	"math"
	"plain/pkg/value"
	"strconv"
	"strings"
	"unicode"
)

func GetStringModule() value.Value {
	stringModule := map[string]value.Value{
		"Len":          value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringLen)},
		"Lower":        value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringLower)},
		"Upper":        value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringUpper)},
		"Left":         value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringLeft)},
		"Right":        value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringRight)},
		"Mid":          value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringMid)},
		"Split":        value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringSplit)},
		"Join":         value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringJoin)},
		"Replace":      value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringReplace)},
		"Chr":          value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringChr)},
		"Trim":         value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringTrim)},
		"ToNumeric":    value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringToNumeric)},
		"TryToNumeric": value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringTryToNumeric)},
		"IsNumeric":    value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringIsNumeric)},
		"ParseNumeric": value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringParseNumeric)},
		"FromNumeric":  value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringFromNumeric)},
		"Code":         value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringCode)},
		"Escape":       value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringEscape)},
		"InStr":        value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringInStr)},
		"Oct":          value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringBase(8))},
		"Hex":          value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringBase(16))},
		"Bin":          value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringBase(2))},
		"Pad":          value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringPad)},
		"PadLeft":      value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringPadLeft)},
		"PadRight":     value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringPadRight)},
		"Quote":        value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringQuote)},
		"Repeat":       value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringRepeat)},
		"Reverse":      value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringReverse)},
		"TrimLeft":     value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringTrimLeft)},
		"TrimRight":    value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringTrimRight)},
		"LCase":        value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringLower)},
		"UCase":        value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringUpper)},
		"Length":       value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringLen)},
		"IndexOf":      value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringInStr)},
		"LTrim":        value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringTrimLeft)},
		"RTrim":        value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringTrimRight)},
		"Str":          value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringFromNumeric)},
		"ToNumber":     value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(stringParseNumeric)},
	}
	return value.Value{
		Type: value.ValStruct,
		Obj:  stringModule,
	}
}

func stringCode(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString || len([]rune(args[0].Str)) != 1 {
		return value.NewNone(), fmt.Errorf("String.Code() requires a String containing exactly one Unicode code point")
	}
	return value.NewNumeric(float64([]rune(args[0].Str)[0])), nil
}
func stringEscape(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.Escape() requires 1 String argument")
	}
	encoded, err := json.Marshal(args[0].Str)
	if err != nil {
		return value.NewNone(), err
	}
	return value.NewString(string(encoded)), nil
}
func stringInStr(args []value.Value) (value.Value, error) {
	if (len(args) != 2 && len(args) != 3) || args[0].Type != value.ValString || args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.InStr() requires (String, String [, Numeric start])")
	}
	start := 1
	if len(args) == 3 {
		if args[2].Type != value.ValNumeric {
			return value.NewNone(), fmt.Errorf("String.InStr() start must be a positive whole number")
		}
		n := args[2].Num
		if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n || n < 1 {
			return value.NewNone(), fmt.Errorf("String.InStr() start must be a positive whole number")
		}
		runeCount := len([]rune(args[0].Str))
		if n > float64(runeCount+1) {
			return value.NewNumeric(0), nil
		}
		start = int(n)
	}
	text := []rune(args[0].Str)
	find := []rune(args[1].Str)
	if len(find) == 0 {
		return value.NewNumeric(float64(start)), nil
	}
	for i := start - 1; i+len(find) <= len(text); i++ {
		match := true
		for j := range find {
			if text[i+j] != find[j] {
				match = false
				break
			}
		}
		if match {
			return value.NewNumeric(float64(i + 1)), nil
		}
	}
	return value.NewNumeric(0), nil
}
func stringWholeNumber(v value.Value, fn string) (int64, error) {
	if v.Type != value.ValNumeric || math.IsNaN(v.Num) || math.IsInf(v.Num, 0) || math.Trunc(v.Num) != v.Num || v.Num < -math.Ldexp(1, 63) || v.Num >= math.Ldexp(1, 63) {
		return 0, fmt.Errorf("String.%s() requires a finite whole-number Numeric", fn)
	}
	return int64(v.Num), nil
}
func stringBase(base int) value.BuiltinFunction {
	return func(args []value.Value) (value.Value, error) {
		name := map[int]string{2: "Bin", 8: "Oct", 16: "Hex"}[base]
		if len(args) != 1 {
			return value.NewNone(), fmt.Errorf("String.%s() requires 1 Numeric argument", name)
		}
		n, err := stringWholeNumber(args[0], name)
		if err != nil {
			return value.NewNone(), err
		}
		return value.NewString(strconv.FormatInt(n, base)), nil
	}
}
func stringPadLeft(args []value.Value) (value.Value, error)  { return stringPadCore(args, "PadLeft") }
func stringPadRight(args []value.Value) (value.Value, error) { return stringPadCore(args, "PadRight") }
func stringPad(args []value.Value) (value.Value, error)      { return stringPadCore(args, "Pad") }
func stringPadCore(args []value.Value, name string) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.%s() requires (String, Numeric length)", name)
	}
	length, err := stringWholeNumber(args[1], name)
	if err != nil || length < 0 || length > 10000000 {
		return value.NewNone(), fmt.Errorf("String.%s() length must be a whole number from 0 to 10000000", name)
	}
	s := args[0].Str
	count := int(length) - len([]rune(s))
	if count <= 0 {
		return value.NewString(s), nil
	}
	left, right := 0, count
	if name == "PadLeft" {
		left = count
		right = 0
	} else if name == "Pad" {
		left = count / 2
		right = count - left
	}
	return value.NewString(strings.Repeat(" ", left) + s + strings.Repeat(" ", right)), nil
}
func stringQuote(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 3 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.Quote() requires (String [, String quoteChar [, String quoteChar2]])")
	}
	left, right := "\"", "\""
	if len(args) >= 2 {
		if args[1].Type != value.ValString {
			return value.NewNone(), fmt.Errorf("String.Quote() quoteChar must be String")
		}
		left = args[1].Str
		right = left
	}
	if len(args) == 3 {
		if args[2].Type != value.ValString {
			return value.NewNone(), fmt.Errorf("String.Quote() quoteChar2 must be String")
		}
		right = args[2].Str
	}
	return value.NewString(left + args[0].Str + right), nil
}
func stringRepeat(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.Repeat() requires (String, Numeric count)")
	}
	n, err := stringWholeNumber(args[1], "Repeat")
	if err != nil || n < 0 || n > 10000000 {
		return value.NewNone(), fmt.Errorf("String.Repeat() count must be a whole number from 0 to 10000000")
	}
	return value.NewString(strings.Repeat(args[0].Str, int(n))), nil
}
func stringReverse(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.Reverse() requires 1 String argument")
	}
	r := []rune(args[0].Str)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return value.NewString(string(r)), nil
}
func stringTrimLeft(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.TrimLeft() requires 1 String argument")
	}
	return value.NewString(strings.TrimLeftFunc(args[0].Str, unicode.IsSpace)), nil
}
func stringTrimRight(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.TrimRight() requires 1 String argument")
	}
	return value.NewString(strings.TrimRightFunc(args[0].Str, unicode.IsSpace)), nil
}

func stringLen(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.Len() requires 1 String argument")
	}
	runes := []rune(args[0].Str)
	return value.NewNumeric(float64(len(runes))), nil
}

func stringLower(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.Lower() requires 1 String argument")
	}
	return value.NewString(strings.ToLower(args[0].Str)), nil
}

func stringUpper(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.Upper() requires 1 String argument")
	}
	return value.NewString(strings.ToUpper(args[0].Str)), nil
}

func stringLeft(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValString || args[1].Type != value.ValNumeric {
		return value.NewNone(), fmt.Errorf("String.Left() requires (String, Numeric count)")
	}
	runes := []rune(args[0].Str)
	count, err := stringWholeNumber(args[1], "Left")
	if err != nil || count < 0 {
		return value.NewNone(), fmt.Errorf("String.Left() count must be a non-negative whole number")
	}
	if count == 0 {
		return value.NewString(""), nil
	}
	if count >= int64(len(runes)) {
		return value.NewString(string(runes)), nil
	}
	return value.NewString(string(runes[:int(count)])), nil
}

func stringRight(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValString || args[1].Type != value.ValNumeric {
		return value.NewNone(), fmt.Errorf("String.Right() requires (String, Numeric count)")
	}
	runes := []rune(args[0].Str)
	count, err := stringWholeNumber(args[1], "Right")
	if err != nil || count < 0 {
		return value.NewNone(), fmt.Errorf("String.Right() count must be a non-negative whole number")
	}
	if count == 0 {
		return value.NewString(""), nil
	}
	if count >= int64(len(runes)) {
		return value.NewString(string(runes)), nil
	}
	start := len(runes) - int(count)
	return value.NewString(string(runes[start:])), nil
}

func stringMid(args []value.Value) (value.Value, error) {
	if len(args) < 2 || len(args) > 3 || args[0].Type != value.ValString || args[1].Type != value.ValNumeric {
		return value.NewNone(), fmt.Errorf("String.Mid() requires (String, 1-based start [, length])")
	}
	runes := []rune(args[0].Str)
	startValue, err := stringWholeNumber(args[1], "Mid")
	if err != nil || startValue < 1 {
		return value.NewNone(), fmt.Errorf("String.Mid() start must be a positive whole number")
	}
	if startValue > int64(len(runes)+1) {
		return value.NewString(""), nil
	}
	start := int(startValue) - 1
	if start >= len(runes) {
		return value.NewString(""), nil
	}

	if len(args) == 3 {
		if args[2].Type != value.ValNumeric {
			return value.NewNone(), fmt.Errorf("String.Mid() length must be Numeric")
		}
		lengthValue, err := stringWholeNumber(args[2], "Mid")
		if err != nil || lengthValue < 0 {
			return value.NewNone(), fmt.Errorf("String.Mid() length must be a non-negative whole number")
		}
		if lengthValue == 0 {
			return value.NewString(""), nil
		}
		remaining := len(runes) - start
		if lengthValue >= int64(remaining) {
			return value.NewString(string(runes[start:])), nil
		}
		end := start + int(lengthValue)
		return value.NewString(string(runes[start:end])), nil
	}

	return value.NewString(string(runes[start:])), nil
}

func stringSplit(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValString || args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.Split() requires (String, delimiter String)")
	}
	parts := strings.Split(args[0].Str, args[1].Str)
	listVal := make([]value.Value, len(parts))
	for i, p := range parts {
		listVal[i] = value.NewString(p)
	}
	return value.Value{Type: value.ValList, Obj: listVal}, nil
}

func stringJoin(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValList || args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.Join() requires (List, delimiter String)")
	}
	list := args[0].Obj.([]value.Value)
	parts := make([]string, len(list))
	for i, item := range list {
		parts[i] = item.String()
	}
	return value.NewString(strings.Join(parts, args[1].Str)), nil
}

func stringReplace(args []value.Value) (value.Value, error) {
	if len(args) != 3 || args[0].Type != value.ValString || args[1].Type != value.ValString || args[2].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.Replace() requires (String, target, replacement)")
	}
	res := strings.ReplaceAll(args[0].Str, args[1].Str, args[2].Str)
	return value.NewString(res), nil
}

func stringChr(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValNumeric {
		return value.NewNone(), fmt.Errorf("String.Chr() requires 1 Numeric code argument")
	}
	codeValue := args[0].Num
	if math.IsNaN(codeValue) || math.IsInf(codeValue, 0) || math.Trunc(codeValue) != codeValue || codeValue < 0 || codeValue > 0x10FFFF {
		return value.NewNone(), fmt.Errorf("String.Chr() code out of Unicode range: %v", codeValue)
	}
	code := int(codeValue)
	if code >= 0xD800 && code <= 0xDFFF {
		return value.NewNone(), fmt.Errorf("String.Chr() code is not a valid Unicode scalar value")
	}
	return value.NewString(string(rune(code))), nil
}

func stringTrim(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.Trim() requires 1 String argument")
	}
	return value.NewString(strings.TrimSpace(args[0].Str)), nil
}

func parseNumericString(s string) (float64, bool) {
	n, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false
	}
	return n, true
}

func stringToNumeric(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.ToNumeric() requires 1 String argument")
	}
	n, ok := parseNumericString(args[0].Str)
	if !ok {
		return value.NewNumeric(0), nil
	}
	return value.NewNumeric(n), nil
}

func stringTryToNumeric(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.TryToNumeric() requires 1 String argument")
	}
	n, ok := parseNumericString(args[0].Str)
	return value.Value{Type: value.ValStruct, Obj: map[string]value.Value{
		"Ok":    value.NewBoolean(ok),
		"Value": value.NewNumeric(n),
	}}, nil
}

func stringIsNumeric(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.IsNumeric() requires 1 String argument")
	}
	_, ok := parseNumericString(args[0].Str)
	return value.NewBoolean(ok), nil
}

func stringParseNumeric(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("String.ParseNumeric() requires 1 String argument")
	}
	n, ok := parseNumericString(args[0].Str)
	if !ok {
		return value.NewNone(), fmt.Errorf("String.ParseNumeric(): %q is not a valid Numeric", args[0].Str)
	}
	return value.NewNumeric(n), nil
}

func stringFromNumeric(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValNumeric {
		return value.NewNone(), fmt.Errorf("String.FromNumeric() requires 1 Numeric argument")
	}
	s := strconv.FormatFloat(args[0].Num, 'f', -1, 64)
	return value.NewString(s), nil
}
