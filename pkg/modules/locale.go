package modules

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/goodsign/monday"
	"golang.org/x/text/currency"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/number"
	"plain/pkg/value"
)

func GetLocaleModule() value.Value {
	return value.Value{
		Type: value.ValStruct,
		Obj: map[string]value.Value{
			"Current":         {Type: value.ValBuiltin, Obj: value.BuiltinFunction(localeGetSystemLocale)},
			"FormatCurrency":  {Type: value.ValBuiltin, Obj: value.BuiltinFunction(localeFormatCurrency)},
			"FormatDate":      {Type: value.ValBuiltin, Obj: value.BuiltinFunction(localeFormatDate)},
			"FormatNumber":    {Type: value.ValBuiltin, Obj: value.BuiltinFunction(localeFormatNumber)},
			"GetSystemLocale": {Type: value.ValBuiltin, Obj: value.BuiltinFunction(localeGetSystemLocale)},
		},
	}
}

func localeGetSystemLocale(args []value.Value) (value.Value, error) {
	if len(args) != 0 {
		return value.NewNone(), fmt.Errorf("Locale.GetSystemLocale() takes no arguments")
	}
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		candidate := strings.TrimSpace(os.Getenv(name))
		if candidate == "" {
			continue
		}
		if at := strings.IndexByte(candidate, '@'); at >= 0 {
			candidate = candidate[:at]
		}
		if dot := strings.IndexByte(candidate, '.'); dot >= 0 {
			candidate = candidate[:dot]
		}
		if strings.EqualFold(candidate, "C") || strings.EqualFold(candidate, "POSIX") {
			continue
		}
		candidate = strings.ReplaceAll(candidate, "_", "-")
		tag, err := language.Parse(candidate)
		if err == nil && tag != language.Und {
			return value.NewString(tag.String()), nil
		}
	}
	return value.NewString("en-US"), nil
}

func localeFormatNumber(args []value.Value) (value.Value, error) {
	if len(args) < 2 || len(args) > 3 || args[0].Type != value.ValNumeric || args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("Locale.FormatNumber() requires (Numeric value, String localeCode [, Map options])")
	}
	if math.IsNaN(args[0].Num) || math.IsInf(args[0].Num, 0) {
		return value.NewNone(), fmt.Errorf("Locale.FormatNumber() value must be finite")
	}
	tag, err := parseLocaleTag(args[1].Str, "Locale.FormatNumber()")
	if err != nil {
		return value.NewNone(), err
	}
	options, err := parseLocaleNumberOptions(args[2:])
	if err != nil {
		return value.NewNone(), err
	}
	formatOptions := []number.Option{
		number.MinFractionDigits(options.minimumFractionDigits),
		number.MaxFractionDigits(options.maximumFractionDigits),
	}
	if !options.useGrouping {
		formatOptions = append(formatOptions, number.NoSeparator())
	}
	formatted := message.NewPrinter(tag).Sprintf("%v", number.Decimal(args[0].Num, formatOptions...))
	return value.NewString(formatted), nil
}

func localeFormatCurrency(args []value.Value) (value.Value, error) {
	if (len(args) != 2 && len(args) != 3) || args[0].Type != value.ValNumeric || args[1].Type != value.ValString ||
		(len(args) == 3 && args[2].Type != value.ValString) {
		return value.NewNone(), fmt.Errorf("Locale.FormatCurrency() requires (Numeric amount, String localeCode [, String currencyCode])")
	}
	if math.IsNaN(args[0].Num) || math.IsInf(args[0].Num, 0) {
		return value.NewNone(), fmt.Errorf("Locale.FormatCurrency() amount must be finite")
	}
	tag, err := parseLocaleTag(args[1].Str, "Locale.FormatCurrency()")
	if err != nil {
		return value.NewNone(), err
	}

	var unit currency.Unit
	if len(args) == 3 {
		code := strings.ToUpper(args[2].Str)
		unit, err = currency.ParseISO(code)
		if err != nil {
			return value.NewNone(), fmt.Errorf("Locale.FormatCurrency() invalid currency code %q: %w", args[2].Str, err)
		}
	} else {
		var confidence language.Confidence
		unit, confidence = currency.FromTag(tag)
		if confidence == language.No {
			return value.NewNone(), fmt.Errorf("Locale.FormatCurrency() cannot determine a currency from locale %q; supply currencyCode", tag)
		}
	}
	formatted := message.NewPrinter(tag).Sprintf("%v", currency.Symbol(unit.Amount(args[0].Num)))
	return value.NewString(formatted), nil
}

func localeFormatDate(args []value.Value) (value.Value, error) {
	if len(args) < 2 || len(args) > 3 || args[0].Type != value.ValNumeric || args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("Locale.FormatDate() requires (Numeric timestampMilliseconds, String localeCode [, Map options])")
	}
	timestamp := args[0].Num
	if math.IsNaN(timestamp) || math.IsInf(timestamp, 0) || math.Trunc(timestamp) != timestamp ||
		timestamp < -math.Ldexp(1, 63) || timestamp >= math.Ldexp(1, 63) {
		return value.NewNone(), fmt.Errorf("Locale.FormatDate() timestamp must be a finite signed 64-bit integer in milliseconds")
	}
	tag, err := parseLocaleTag(args[1].Str, "Locale.FormatDate()")
	if err != nil {
		return value.NewNone(), err
	}
	options, err := parseLocaleDateOptions(args[2:])
	if err != nil {
		return value.NewNone(), err
	}
	location, err := time.LoadLocation(options.timeZone)
	if err != nil {
		return value.NewNone(), fmt.Errorf("Locale.FormatDate() invalid TimeZone %q: %w", options.timeZone, err)
	}
	dateLocale := mondayLocale(tag)
	layout, ok := localeDateLayouts[options.style][dateLocale]
	if !ok {
		return value.NewNone(), fmt.Errorf("Locale.FormatDate() locale %q is not supported for date formatting", tag)
	}
	formatted := monday.Format(time.UnixMilli(int64(timestamp)).In(location), layout, dateLocale)
	return value.NewString(formatted), nil
}

func parseLocaleTag(code, functionName string) (language.Tag, error) {
	tag, err := language.Parse(code)
	if err != nil || tag == language.Und {
		return language.Und, fmt.Errorf("%s localeCode %q is not a valid BCP 47 locale", functionName, code)
	}
	return tag, nil
}

type localeNumberOptions struct {
	minimumFractionDigits int
	maximumFractionDigits int
	useGrouping           bool
}

func parseLocaleNumberOptions(args []value.Value) (localeNumberOptions, error) {
	options := localeNumberOptions{maximumFractionDigits: 3, useGrouping: true}
	if len(args) == 0 {
		return options, nil
	}
	entries, err := localeOptionsMap(args[0], "Locale.FormatNumber()")
	if err != nil {
		return options, err
	}
	for _, name := range sortedLocaleOptionNames(entries) {
		item := entries[name]
		switch name {
		case "MinimumFractionDigits":
			options.minimumFractionDigits, err = localeWholeDigits(item, name)
		case "MaximumFractionDigits":
			options.maximumFractionDigits, err = localeWholeDigits(item, name)
		case "UseGrouping":
			if item.Type != value.ValBoolean {
				err = fmt.Errorf("Locale.FormatNumber() option %q must be Boolean", name)
			} else {
				options.useGrouping = item.Bool
			}
		default:
			err = fmt.Errorf("Locale.FormatNumber() does not support option %q", name)
		}
		if err != nil {
			return options, err
		}
	}
	if options.minimumFractionDigits > options.maximumFractionDigits {
		return options, fmt.Errorf("Locale.FormatNumber() MinimumFractionDigits cannot exceed MaximumFractionDigits")
	}
	return options, nil
}

func localeWholeDigits(item value.Value, name string) (int, error) {
	if item.Type != value.ValNumeric || math.IsNaN(item.Num) || math.IsInf(item.Num, 0) ||
		math.Trunc(item.Num) != item.Num || item.Num < 0 || item.Num > 15 {
		return 0, fmt.Errorf("Locale.FormatNumber() option %q must be a whole number from 0 to 15", name)
	}
	return int(item.Num), nil
}

type localeDateOptions struct {
	style    string
	timeZone string
}

func parseLocaleDateOptions(args []value.Value) (localeDateOptions, error) {
	options := localeDateOptions{style: "Medium", timeZone: "UTC"}
	if len(args) == 0 {
		return options, nil
	}
	entries, err := localeOptionsMap(args[0], "Locale.FormatDate()")
	if err != nil {
		return options, err
	}
	for _, name := range sortedLocaleOptionNames(entries) {
		item := entries[name]
		switch name {
		case "Style":
			if item.Type != value.ValString {
				err = fmt.Errorf("Locale.FormatDate() option %q must be String", name)
			} else {
				switch strings.ToLower(item.Str) {
				case "short":
					options.style = "Short"
				case "medium":
					options.style = "Medium"
				case "long":
					options.style = "Long"
				case "full":
					options.style = "Full"
				case "datetime":
					options.style = "DateTime"
				case "time":
					options.style = "Time"
				default:
					err = fmt.Errorf("Locale.FormatDate() Style must be Short, Medium, Long, Full, DateTime, or Time")
				}
			}
		case "TimeZone":
			if item.Type != value.ValString || item.Str == "" {
				err = fmt.Errorf("Locale.FormatDate() option %q must be a non-empty String", name)
			} else {
				options.timeZone = item.Str
			}
		default:
			err = fmt.Errorf("Locale.FormatDate() does not support option %q", name)
		}
		if err != nil {
			return options, err
		}
	}
	return options, nil
}

func localeOptionsMap(v value.Value, functionName string) (map[string]value.Value, error) {
	if v.Type != value.ValMap {
		return nil, fmt.Errorf("%s options must be a Map", functionName)
	}
	m, ok := v.Obj.(*value.MapObject)
	if !ok || m == nil {
		return nil, fmt.Errorf("%s options must be a well-formed Map", functionName)
	}
	entries := make(map[string]value.Value, len(m.Entries))
	for _, entry := range m.Entries {
		if entry.Key.Type != value.ValString {
			return nil, fmt.Errorf("%s option keys must be Strings", functionName)
		}
		if _, exists := entries[entry.Key.Str]; exists {
			return nil, fmt.Errorf("%s option %q is duplicated", functionName, entry.Key.Str)
		}
		entries[entry.Key.Str] = entry.Value
	}
	return entries, nil
}

func sortedLocaleOptionNames(entries map[string]value.Value) []string {
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func mondayLocale(tag language.Tag) monday.Locale {
	base, _ := tag.Base()
	region, _ := tag.Region()
	if region.String() == "ZZ" {
		return monday.Locale(base.String())
	}
	return monday.Locale(base.String() + "_" + region.String())
}

var localeDateLayouts = map[string]map[monday.Locale]string{
	"Short":    monday.ShortFormatsByLocale,
	"Medium":   monday.MediumFormatsByLocale,
	"Long":     monday.LongFormatsByLocale,
	"Full":     monday.FullFormatsByLocale,
	"DateTime": monday.DateTimeFormatsByLocale,
	"Time":     monday.TimeFormatsByLocale,
}
