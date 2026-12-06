package modules

import (
	"fmt"
	"math"
	"plain/pkg/value"
	"sort"
)

func GetMathModule() value.Value {
	m := map[string]value.Value{}
	add := func(name string, fn value.BuiltinFunction) { m[name] = value.Value{Type: value.ValBuiltin, Obj: fn} }
	add("Abs", mathUnary("Abs", math.Abs))
	add("ACos", mathInverse("ACos", math.Acos, -1, 1))
	add("Annuity", mathAnnuity)
	add("ASin", mathInverse("ASin", math.Asin, -1, 1))
	add("ATan", mathUnary("ATan", math.Atan))
	add("Average", mathAlias("Mean"))
	add("Ceil", mathUnary("Ceil", math.Ceil))
	add("Cos", mathUnary("Cos", math.Cos))
	add("Deg", mathUnary("Deg", func(x float64) float64 { return x * 180 / math.Pi }))
	add("E", mathConstant("E", math.E))
	add("Floor", mathUnary("Floor", math.Floor))
	add("HCos", mathUnary("HCos", math.Cosh))
	add("HSin", mathUnary("HSin", math.Sinh))
	add("HTan", mathUnary("HTan", math.Tanh))
	add("Ln", mathAlias("LogN"))
	add("Log", mathUnary("Log", math.Log10))
	add("LogN", mathUnary("LogN", math.Log))
	add("Max", mathExtremum("Max", true))
	add("Mean", mathMean)
	add("Median", mathMedian)
	add("Min", mathExtremum("Min", false))
	add("Mod", mathMod)
	add("Mode", mathMode)
	add("Pi", mathConstant("Pi", math.Pi))
	add("Pow", mathBinary("Pow", math.Pow))
	add("Power", mathAlias("Pow"))
	add("PVal", mathPresentValue)
	add("Rad", mathUnary("Rad", func(x float64) float64 { return x * math.Pi / 180 }))
	add("Range", mathRange)
	add("Rem", mathRemainder)
	add("Round", mathRound)
	add("Sign", mathSign)
	add("Sin", mathUnary("Sin", math.Sin))
	add("Sqrt", mathSqrt)
	add("SquareRoot", mathAlias("Sqrt"))
	add("StandardDeviation", mathAlias("StdDev"))
	add("StdDev", mathStdDev)
	add("Sum", mathSum)
	add("Tan", mathUnary("Tan", math.Tan))
	add("ToDegrees", mathAlias("Deg"))
	add("ToRadians", mathAlias("Rad"))
	add("Var", mathVariance)
	add("Variance", mathAlias("Var"))
	return value.Value{Type: value.ValStruct, Obj: m}
}

func mathAlias(target string) value.BuiltinFunction {
	return func(args []value.Value) (value.Value, error) {
		module := GetMathModule().Obj.(map[string]value.Value)
		return module[target].Obj.(value.BuiltinFunction)(args)
	}
}

func mathUnary(name string, op func(float64) float64) value.BuiltinFunction {
	return func(args []value.Value) (value.Value, error) {
		if len(args) != 1 || args[0].Type != value.ValNumeric {
			return value.NewNone(), fmt.Errorf("Math.%s() requires 1 Numeric argument", name)
		}
		return value.NewNumeric(op(args[0].Num)), nil
	}
}

func mathInverse(name string, op func(float64) float64, min, max float64) value.BuiltinFunction {
	return func(args []value.Value) (value.Value, error) {
		if len(args) != 1 || args[0].Type != value.ValNumeric {
			return value.NewNone(), fmt.Errorf("Math.%s() requires 1 Numeric argument", name)
		}
		if args[0].Num < min || args[0].Num > max {
			return value.NewNone(), fmt.Errorf("Math.%s() argument must be between %g and %g", name, min, max)
		}
		return value.NewNumeric(op(args[0].Num)), nil
	}
}

func mathConstant(name string, n float64) value.BuiltinFunction {
	return func(args []value.Value) (value.Value, error) {
		if len(args) != 0 {
			return value.NewNone(), fmt.Errorf("Math.%s() takes 0 arguments", name)
		}
		return value.NewNumeric(n), nil
	}
}

func mathBinary(name string, op func(float64, float64) float64) value.BuiltinFunction {
	return func(args []value.Value) (value.Value, error) {
		if len(args) != 2 || args[0].Type != value.ValNumeric || args[1].Type != value.ValNumeric {
			return value.NewNone(), fmt.Errorf("Math.%s() requires (Numeric, Numeric)", name)
		}
		return value.NewNumeric(op(args[0].Num, args[1].Num)), nil
	}
}

func numericList(args []value.Value, name string) ([]float64, error) {
	if len(args) != 1 || args[0].Type != value.ValList {
		return nil, fmt.Errorf("Math.%s() requires 1 List argument", name)
	}
	items := args[0].Obj.([]value.Value)
	if len(items) == 0 {
		return nil, fmt.Errorf("Math.%s() requires a non-empty List", name)
	}
	out := make([]float64, len(items))
	for i, item := range items {
		if item.Type != value.ValNumeric {
			return nil, fmt.Errorf("Math.%s() List item %d must be Numeric", name, i+1)
		}
		if math.IsNaN(item.Num) || math.IsInf(item.Num, 0) {
			return nil, fmt.Errorf("Math.%s() List item %d must be finite", name, i+1)
		}
		out[i] = item.Num
	}
	return out, nil
}

func mathExtremum(name string, maximum bool) value.BuiltinFunction {
	return func(args []value.Value) (value.Value, error) {
		ns, err := numericList(args, name)
		if err != nil {
			return value.NewNone(), err
		}
		result := ns[0]
		for _, n := range ns[1:] {
			if (maximum && n > result) || (!maximum && n < result) {
				result = n
			}
		}
		return value.NewNumeric(result), nil
	}
}
func mathSum(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("Math.Sum() requires 1 List argument")
	}
	var total float64
	for i, item := range args[0].Obj.([]value.Value) {
		if item.Type != value.ValNumeric {
			return value.NewNone(), fmt.Errorf("Math.Sum() List item %d must be Numeric", i+1)
		}
		total += item.Num
	}
	return value.NewNumeric(total), nil
}
func mathMean(args []value.Value) (value.Value, error) {
	ns, err := numericList(args, "Mean")
	if err != nil {
		return value.NewNone(), err
	}
	var sum float64
	for _, n := range ns {
		sum += n
	}
	return value.NewNumeric(sum / float64(len(ns))), nil
}
func mathMedian(args []value.Value) (value.Value, error) {
	ns, err := numericList(args, "Median")
	if err != nil {
		return value.NewNone(), err
	}
	sort.Float64s(ns)
	mid := len(ns) / 2
	if len(ns)%2 == 1 {
		return value.NewNumeric(ns[mid]), nil
	}
	return value.NewNumeric(ns[mid-1]/2 + ns[mid]/2), nil
}
func mathMode(args []value.Value) (value.Value, error) {
	ns, err := numericList(args, "Mode")
	if err != nil {
		return value.NewNone(), err
	}
	counts := map[float64]int{}
	best, maxCount := ns[0], 0
	for _, n := range ns {
		counts[n]++
	}
	for n, count := range counts {
		if count > maxCount || (count == maxCount && count > 1 && n < best) {
			best, maxCount = n, count
		}
	}
	if maxCount < 2 {
		return value.NewNone(), nil
	}
	return value.NewNumeric(best), nil
}
func mathVariance(args []value.Value) (value.Value, error) {
	ns, err := numericList(args, "Var")
	if err != nil {
		return value.NewNone(), err
	}
	var mean float64
	for _, n := range ns {
		mean += n / float64(len(ns))
	}
	var sum float64
	for _, n := range ns {
		d := n - mean
		sum += d * d
	}
	return value.NewNumeric(sum / float64(len(ns))), nil
}
func mathStdDev(args []value.Value) (value.Value, error) {
	result, err := mathVariance(args)
	if err != nil {
		return value.NewNone(), err
	}
	return value.NewNumeric(math.Sqrt(result.Num)), nil
}
func mathRange(args []value.Value) (value.Value, error) {
	lo, err := mathExtremum("Min", false)(args)
	if err != nil {
		return value.NewNone(), err
	}
	hi, err := mathExtremum("Max", true)(args)
	if err != nil {
		return value.NewNone(), err
	}
	return value.NewNumeric(hi.Num - lo.Num), nil
}
func mathSign(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValNumeric {
		return value.NewNone(), fmt.Errorf("Math.Sign() requires 1 Numeric argument")
	}
	if args[0].Num < 0 {
		return value.NewNumeric(-1), nil
	}
	if args[0].Num > 0 {
		return value.NewNumeric(1), nil
	}
	return value.NewNumeric(0), nil
}
func mathRound(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 || args[0].Type != value.ValNumeric {
		return value.NewNone(), fmt.Errorf("Math.Round() requires (Numeric [, decimals])")
	}
	places := 0
	if len(args) == 2 {
		if args[1].Type != value.ValNumeric || math.IsNaN(args[1].Num) || math.IsInf(args[1].Num, 0) || math.Trunc(args[1].Num) != args[1].Num || args[1].Num < -308 || args[1].Num > 308 {
			return value.NewNone(), fmt.Errorf("Math.Round() decimals must be a whole number from -308 to 308")
		}
		places = int(args[1].Num)
	}
	shift := math.Pow10(places)
	return value.NewNumeric(math.Round(args[0].Num*shift) / shift), nil
}
func mathSqrt(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValNumeric {
		return value.NewNone(), fmt.Errorf("Math.Sqrt() requires 1 Numeric argument")
	}
	if args[0].Num < 0 {
		return value.NewNone(), fmt.Errorf("Math.Sqrt() cannot calculate square root of a negative number")
	}
	return value.NewNumeric(math.Sqrt(args[0].Num)), nil
}
func mathMod(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValNumeric || args[1].Type != value.ValNumeric {
		return value.NewNone(), fmt.Errorf("Math.Mod() requires (Numeric, Numeric)")
	}
	a, b := args[0].Num, args[1].Num
	if b == 0 {
		return value.NewNone(), fmt.Errorf("Math.Mod() divisor cannot be zero")
	}
	return value.NewNumeric(a - math.Floor(a/b)*b), nil
}
func mathRemainder(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValNumeric || args[1].Type != value.ValNumeric {
		return value.NewNone(), fmt.Errorf("Math.Rem() requires (Numeric, Numeric)")
	}
	if args[1].Num == 0 {
		return value.NewNone(), fmt.Errorf("Math.Rem() divisor cannot be zero")
	}
	return value.NewNumeric(math.Mod(args[0].Num, args[1].Num)), nil
}
func mathAnnuity(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValNumeric || args[1].Type != value.ValNumeric {
		return value.NewNone(), fmt.Errorf("Math.Annuity() requires (Numeric rate, Numeric periods)")
	}
	r, n := args[0].Num, args[1].Num
	if r <= -1 || math.IsNaN(r) || math.IsInf(r, 0) || math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 || math.Trunc(n) != n {
		return value.NewNone(), fmt.Errorf("Math.Annuity() requires rate > -1 and positive whole periods")
	}
	if r == 0 {
		return value.NewNumeric(n), nil
	}
	return value.NewNumeric((1 - math.Pow(1+r, -n)) / r), nil
}
func mathPresentValue(args []value.Value) (value.Value, error) {
	if len(args) != 2 || args[0].Type != value.ValNumeric || args[1].Type != value.ValList {
		return value.NewNone(), fmt.Errorf("Math.PVal() requires (Numeric rate, List cashFlows)")
	}
	r := args[0].Num
	if r <= -1 || math.IsNaN(r) || math.IsInf(r, 0) {
		return value.NewNone(), fmt.Errorf("Math.PVal() rate must be greater than -1")
	}
	var total float64
	for i, item := range args[1].Obj.([]value.Value) {
		if item.Type != value.ValNumeric || math.IsNaN(item.Num) || math.IsInf(item.Num, 0) {
			return value.NewNone(), fmt.Errorf("Math.PVal() cash flow %d must be Numeric", i+1)
		}
		total += item.Num / math.Pow(1+r, float64(i+1))
	}
	return value.NewNumeric(total), nil
}
