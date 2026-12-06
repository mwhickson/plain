package modules

import (
	"fmt"
	"math"
	"math/big"
	"plain/pkg/value"
	"strings"
)

func GetDecimalModule() value.Value {
	decimalModule := map[string]value.Value{
		"Round":  value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(decimalRound)},
		"Format": value.Value{Type: value.ValBuiltin, Obj: value.BuiltinFunction(decimalFormat)},
	}
	return value.Value{
		Type: value.ValStruct,
		Obj:  decimalModule,
	}
}

func decimalRound(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValNumeric || args[1].Type != value.ValNumeric {
		return value.NewNone(), fmt.Errorf("Decimal.Round() requires (Numeric value, Numeric places)")
	}
	val := args[0].Num
	placesValue := args[1].Num
	if math.IsNaN(placesValue) || math.IsInf(placesValue, 0) || math.Trunc(placesValue) != placesValue || placesValue < -308 || placesValue > 308 {
		return value.NewNone(), fmt.Errorf("Decimal.Round() places must be a whole number from -308 to 308")
	}
	places := int(placesValue)
	return value.NewNumeric(decimalRoundValue(val, places)), nil
}

func decimalFormat(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValNumeric || args[1].Type != value.ValNumeric {
		return value.NewNone(), fmt.Errorf("Decimal.Format() requires (Numeric value, Numeric places)")
	}
	val := args[0].Num
	placesValue := args[1].Num
	if math.IsNaN(placesValue) || math.IsInf(placesValue, 0) || math.Trunc(placesValue) != placesValue || placesValue < 0 || placesValue > 1000 {
		return value.NewNone(), fmt.Errorf("Decimal.Format() places must be a whole number from 0 to 1000")
	}
	places := int(placesValue)
	if !math.IsNaN(val) && !math.IsInf(val, 0) {
		if places <= 308 {
			val = decimalRoundValue(val, places)
		} else {
			return value.NewString(decimalFormatLargePlaces(val, places)), nil
		}
	}
	return value.NewString(fmt.Sprintf("%.*f", places, val)), nil
}

func decimalRoundValue(val float64, places int) float64 {
	shift := math.Pow10(places)
	if places > 0 && math.Abs(val) > math.MaxFloat64/shift {
		return val
	}
	return math.Round(val*shift) / shift
}

func decimalFormatLargePlaces(val float64, places int) string {
	number := new(big.Rat).SetFloat64(val)
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)
	scaledNumerator := new(big.Int).Mul(number.Num(), scale)
	quotient, remainder := new(big.Int), new(big.Int)
	quotient.QuoRem(scaledNumerator, number.Denom(), remainder)
	twiceRemainder := new(big.Int).Lsh(new(big.Int).Abs(remainder), 1)
	if twiceRemainder.Cmp(number.Denom()) >= 0 {
		if scaledNumerator.Sign() < 0 {
			quotient.Sub(quotient, big.NewInt(1))
		} else {
			quotient.Add(quotient, big.NewInt(1))
		}
	}

	digits := new(big.Int).Abs(quotient).String()
	if len(digits) <= places {
		digits = strings.Repeat("0", places+1-len(digits)) + digits
	}
	splitAt := len(digits) - places
	formatted := digits[:splitAt] + "." + digits[splitAt:]
	if math.Signbit(val) {
		return "-" + formatted
	}
	return formatted
}
