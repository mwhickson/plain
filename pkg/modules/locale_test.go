package modules

import (
	"math"
	"strings"
	"testing"

	"plain/pkg/value"
)

func TestLocaleCurrentUsesEnvironmentPrecedenceAndAliases(t *testing.T) {
	module := GetLocaleModule()
	t.Setenv("LC_ALL", "fr_FR.UTF-8")
	t.Setenv("LC_MESSAGES", "de_DE")
	t.Setenv("LANG", "en_GB")
	if got := callModule(t, module, "Current"); got.Str != "fr-FR" {
		t.Fatalf("Current() = %q, want LC_ALL locale fr-FR", got.Str)
	}
	if got := callModule(t, module, "GetSystemLocale"); got.Str != "fr-FR" {
		t.Fatalf("GetSystemLocale() = %q, want fr-FR", got.Str)
	}

	t.Setenv("LC_ALL", "C.UTF-8")
	if got := callModule(t, module, "Current"); got.Str != "de-DE" {
		t.Fatalf("Current() with C locale = %q, want LC_MESSAGES locale de-DE", got.Str)
	}
	t.Setenv("LC_MESSAGES", "POSIX")
	if got := callModule(t, module, "Current"); got.Str != "en-GB" {
		t.Fatalf("Current() with C and POSIX locales = %q, want LANG locale en-GB", got.Str)
	}
	t.Setenv("LANG", "C")
	if got := callModule(t, module, "Current"); got.Str != "en-US" {
		t.Fatalf("Current() with generic locales = %q, want fallback en-US", got.Str)
	}
}

func TestLocaleFormatsNumbersAndCurrency(t *testing.T) {
	module := GetLocaleModule()
	if got := callModule(t, module, "FormatNumber", value.NewNumeric(12345.6), value.NewString("en-US")); got.Str != "12,345.6" {
		t.Fatalf("FormatNumber en-US = %q", got.Str)
	}
	if got := callModule(t, module, "FormatNumber", value.NewNumeric(12345.6), value.NewString("fr-FR")); got.Str != "12\u00a0345,6" {
		t.Fatalf("FormatNumber fr-FR = %q", got.Str)
	}

	options := localeTestMap(
		localeTestEntry("MinimumFractionDigits", value.NewNumeric(2)),
		localeTestEntry("MaximumFractionDigits", value.NewNumeric(2)),
		localeTestEntry("UseGrouping", value.NewBoolean(false)),
	)
	if got := callModule(t, module, "FormatNumber", value.NewNumeric(12345.6), value.NewString("fr-FR"), options); got.Str != "12345,60" {
		t.Fatalf("FormatNumber with options = %q, want 12345,60", got.Str)
	}
	currencyUS := callModule(t, module, "FormatCurrency", value.NewNumeric(1234.5), value.NewString("en-US")).Str
	if !containsAll(currencyUS, "$", "1,234.50") {
		t.Fatalf("FormatCurrency en-US = %q, want localized amount and symbol", currencyUS)
	}
	currency := callModule(t, module, "FormatCurrency", value.NewNumeric(1234.5), value.NewString("de-DE"), value.NewString("USD")).Str
	if !containsAll(currency, "1.234,50", "$") {
		t.Fatalf("FormatCurrency de-DE USD = %q, want localized amount and symbol", currency)
	}
}

func TestLocaleFormatsDatesWithExplicitStyleAndTimeZone(t *testing.T) {
	module := GetLocaleModule()
	if got := callModule(t, module, "FormatDate", value.NewNumeric(0), value.NewString("en-US")); got.Str != "Jan 01, 1970" {
		t.Fatalf("FormatDate default = %q, want Jan 01, 1970", got.Str)
	}
	longOptions := localeTestMap(localeTestEntry("Style", value.NewString("Long")))
	if got := callModule(t, module, "FormatDate", value.NewNumeric(0), value.NewString("fr-FR"), longOptions); got.Str != "1 janvier 1970" {
		t.Fatalf("FormatDate fr-FR long = %q", got.Str)
	}
	zoneOptions := localeTestMap(
		localeTestEntry("Style", value.NewString("Short")),
		localeTestEntry("TimeZone", value.NewString("America/Los_Angeles")),
	)
	if got := callModule(t, module, "FormatDate", value.NewNumeric(0), value.NewString("en-US"), zoneOptions); got.Str != "12/31/69" {
		t.Fatalf("FormatDate with time zone = %q, want 12/31/69", got.Str)
	}
}

func TestLocaleRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name string
		call func() (value.Value, error)
	}{
		{"number non-finite", func() (value.Value, error) {
			return localeFormatNumber([]value.Value{value.NewNumeric(math.Inf(1)), value.NewString("en-US")})
		}},
		{"number invalid options", func() (value.Value, error) {
			return localeFormatNumber([]value.Value{value.NewNumeric(1), value.NewString("en-US"), localeTestMap(localeTestEntry("Unknown", value.NewBoolean(true)))})
		}},
		{"number invalid precision", func() (value.Value, error) {
			return localeFormatNumber([]value.Value{value.NewNumeric(1), value.NewString("en-US"), localeTestMap(localeTestEntry("MaximumFractionDigits", value.NewNumeric(1.5)))})
		}},
		{"currency invalid code", func() (value.Value, error) {
			return localeFormatCurrency([]value.Value{value.NewNumeric(1), value.NewString("en-US"), value.NewString("ZZZ")})
		}},
		{"date fractional timestamp", func() (value.Value, error) {
			return localeFormatDate([]value.Value{value.NewNumeric(1.5), value.NewString("en-US")})
		}},
		{"date unsupported locale", func() (value.Value, error) {
			return localeFormatDate([]value.Value{value.NewNumeric(0), value.NewString("eo-XX")})
		}},
		{"date invalid time zone", func() (value.Value, error) {
			return localeFormatDate([]value.Value{value.NewNumeric(0), value.NewString("en-US"), localeTestMap(localeTestEntry("TimeZone", value.NewString("Not/AZone")))})
		}},
		{"system locale unexpected argument", func() (value.Value, error) {
			return localeGetSystemLocale([]value.Value{value.NewString("en-US")})
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := test.call(); err == nil {
				t.Fatal("accepted invalid input")
			}
		})
	}
}

func localeTestEntry(key string, item value.Value) value.MapEntry {
	return value.MapEntry{Key: value.NewString(key), Value: item}
}

func localeTestMap(entries ...value.MapEntry) value.Value {
	return value.Value{Type: value.ValMap, Obj: &value.MapObject{Entries: entries}}
}

func containsAll(value string, fragments ...string) bool {
	for _, fragment := range fragments {
		if !strings.Contains(value, fragment) {
			return false
		}
	}
	return true
}
