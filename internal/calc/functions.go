package calc

import (
	"errors"
	"fmt"
	"maps"
	"math"
)

// function is one row of the function table. maxArgs < 0 means variadic.
type function struct {
	minArgs, maxArgs int
	call             func(e *env, args []Value) (Value, error)
	entrywise        bool
}

var functions = map[string]function{
	"sqrt":      {1, 1, func(_ *env, a []Value) (Value, error) { return nthRoot(a[0], 2) }, true},
	"cbrt":      {1, 1, func(_ *env, a []Value) (Value, error) { return nthRoot(a[0], 3) }, true},
	"root":      {2, 2, rootFn, true},
	"abs":       {1, 1, keepUnit(math.Abs), true},
	"ceil":      {1, 1, keepUnit(math.Ceil), true},
	"floor":     {1, 1, keepUnit(math.Floor), true},
	"trunc":     {1, 1, keepUnit(math.Trunc), true},
	"round":     {1, 2, roundFn, true},
	"ln":        {1, 1, plain(math.Log), true},
	"log":       {1, 2, logFn, true},
	"log2":      {1, 1, plain(math.Log2), true},
	"exp":       {1, 1, plain(math.Exp), true},
	"fact":      {1, 1, func(_ *env, a []Value) (Value, error) { return factorial(a[0]) }, true},
	"factorial": {1, 1, func(_ *env, a []Value) (Value, error) { return factorial(a[0]) }, true},
	"sin":       {1, 1, trig(func(sin, _ float64) float64 { return sin }), true},
	"cos":       {1, 1, trig(func(_, cos float64) float64 { return cos }), true},
	"tan":       {1, 1, trig(func(sin, cos float64) float64 { return sin / cos }), true},
	"asin":      {1, 1, inverseTrig(math.Asin), true},
	"acos":      {1, 1, inverseTrig(math.Acos), true},
	"atan":      {1, 1, inverseTrig(math.Atan), true},
	"arcsin":    {1, 1, inverseTrig(math.Asin), true},
	"arccos":    {1, 1, inverseTrig(math.Acos), true},
	"arctan":    {1, 1, inverseTrig(math.Atan), true},
	"atan2":     {2, 2, atan2Fn, false},
	"sinh":      {1, 1, plain(math.Sinh), true},
	"cosh":      {1, 1, plain(math.Cosh), true},
	"tanh":      {1, 1, plain(math.Tanh), true},
	"asinh":     {1, 1, plain(math.Asinh), true},
	"acosh":     {1, 1, plain(math.Acosh), true},
	"atanh":     {1, 1, plain(math.Atanh), true},
	"min":       {1, -1, extreme(-1), false},
	"max":       {1, -1, extreme(1), false},
	"gcd":       {1, -1, intFold(gcd), false},
	"lcm":       {1, -1, intFold(func(a, b int64) int64 { return a / gcd(a, b) * b }), false},
	"fromunix":  {1, 1, fromUnixFn, false},
}

// callOnlyFunctions are rows of the function table whose names read as functions only when a
// call's ( follows: det(A), while "eye" or "I have 3 ones" stays prose.
var callOnlyFunctions = map[string]function{
	"det":       {1, 1, scalarResult(det), false},
	"inv":       {1, 1, matrixResult(inverse), false},
	"rref":      {1, 1, matrixResult(func(m Matrix) (Matrix, error) { r, _ := rref(m); return r, nil }), false},
	"rank":      {1, 1, scalarResult(rankOf), false},
	"trace":     {1, 1, scalarResult(traceOf), false},
	"tr":        {1, 1, scalarResult(traceOf), false},
	"transpose": {1, 1, matrixResult(func(m Matrix) (Matrix, error) { return m.transpose(), nil }), false},
	"solve":     {2, 2, solveFn, false},
	"eye":       {1, 2, filled(setDiagonal), false},
	"identity":  {1, 2, filled(setDiagonal), false},
	"zeros":     {1, 2, filled(func(Matrix) {}), false},
	"ones":      {1, 2, filled(setOnes), false},
	"diag":      {1, 1, matrixResult(diag), false},
	"dot":       {2, 2, matrixArgs(dotFn), false},
	"cross":     {2, 2, matrixArgs(crossFn), false},
	"norm":      {1, 1, scalarResult(norm), false},
	"eig":       {1, 1, matrixResult(eig), false},
	"size":      {1, 1, matrixArgs(sizeFn), false},
	"rows":      {1, 1, scalarResult(func(m Matrix) (float64, error) { return float64(m.Rows), nil }), false},
	"cols":      {1, 1, scalarResult(func(m Matrix) (float64, error) { return float64(m.Cols), nil }), false},
	"sum":       {1, -1, reduceFn(false, false), false},
	"mean":      {1, -1, reduceFn(false, true), false},
	"avg":       {1, -1, reduceFn(false, true), false},
	"average":   {1, -1, reduceFn(false, true), false},
	"prod":      {1, -1, reduceFn(true, false), false},
	"argmax":    {1, -1, argExtreme(1), false},
	"argmin":    {1, -1, argExtreme(-1), false},
	"softmax":   {1, -1, softmaxFn, false},
	"entropy":   {1, -1, entropyFn, false},
	"gain":      {2, -1, gainFn, false},
	"ncr":       {2, 2, combinations(false), false},
	"npr":       {2, 2, combinations(true), false},
	"precision": {2, 2, metricFn, false},
	"recall":    {2, 2, metricFn, false},
	"f1":        {2, 3, f1Fn, false},
	"accuracy":  {1, 1, scalarResult(accuracy), false},
}

func init() { maps.Copy(functions, callOnlyFunctions) }

// derivatives are ddx and d2dx by derivative order. The parser reads their first argument as
// an expression to differentiate rather than a value, so they are not rows of the table.
var derivatives = map[string]int{"ddx": 1, "d2dx": 2}

// builtin returns the built-in function t names at its position.
func builtin(t *token) (function, bool) {
	f, ok := functions[t.low]
	_, callOnly := callOnlyFunctions[t.low]
	return f, ok && t.kind == tWord && (t.call || !callOnly)
}

func (f function) apply(e *env, name string, args []Value) (Value, error) {
	if len(args) < f.minArgs || f.maxArgs >= 0 && len(args) > f.maxArgs {
		return Value{}, fmt.Errorf("wrong number of arguments to %s", name)
	}
	if f.entrywise && args[0].Kind == KindMatrix {
		first := args[0]
		defer func() { args[0] = first }()
		m := newMatrix(first.Mat.Rows, first.Mat.Cols)
		for i, x := range first.Mat.Data {
			args[0] = number(x)
			v, err := f.call(e, args)
			if err != nil {
				return Value{}, err
			}
			if v.Kind != KindNumber || len(v.Unit) != 0 {
				return Value{}, errors.New("a matrix entry can't hold a unit")
			}
			m.Data[i] = v.Num
		}
		return matrixValue(m), nil
	}
	return f.call(e, args)
}

var errPlain = errors.New("expected a plain number")

// plainArg is a unitless number; a percent counts as its fraction.
func plainArg(v Value) (float64, error) {
	if v.Kind != KindNumber || len(v.Unit) > 0 {
		return 0, errPlain
	}
	return v.Num, nil
}

func plain(f func(float64) float64) func(*env, []Value) (Value, error) {
	return func(_ *env, a []Value) (Value, error) {
		x, err := plainArg(a[0])
		if err != nil {
			return Value{}, err
		}
		return number(f(x)), nil
	}
}

func keepUnit(f func(float64) float64) func(*env, []Value) (Value, error) {
	return func(_ *env, a []Value) (Value, error) {
		v := a[0]
		if v.Kind != KindNumber {
			return Value{}, errPlain
		}
		v.Num = f(v.Num)
		return v, nil
	}
}

var errUndefined = errors.New("undefined")

// trig evaluates f on the sine and cosine of its argument. A sine or cosine within rounding
// error of zero is zero, so sin(180) is 0 and tan(90) is undefined rather than 1.6e+16.
func trig(f func(sin, cos float64) float64) func(*env, []Value) (Value, error) {
	return func(e *env, a []Value) (Value, error) {
		x, err := e.radians(a[0])
		if err != nil {
			return Value{}, err
		}
		sin, cos := math.Sincos(x)
		tol := 4 * 0x1p-52 * math.Abs(x)
		if math.Abs(sin) < tol {
			sin = 0
		}
		if math.Abs(cos) < tol {
			cos = 0
		}
		r := f(sin, cos)
		if math.IsInf(r, 0) || math.IsNaN(r) {
			return Value{}, errUndefined
		}
		return number(r), nil
	}
}

// radians reads a trig argument: an angle unit converts, a plain number is in the angle mode.
func (e *env) radians(v Value) (float64, error) {
	if v.Kind != KindNumber {
		return 0, errPlain
	}
	u := v.Unit
	if len(u) == 0 {
		if e.calculus > 0 {
			return v.Num, nil // calculus reads radians whatever the angle mode
		}
		u = Unit{{e.angle, 1}}
	}
	return convertNum(v.Num, u, Unit{{units.sym["rad"], 1}})
}

// angleValue returns rad radians in the angle mode's unit, so asin(1) is 90° by default.
func (e *env) angleValue(rad float64) (Value, error) {
	if e.calculus > 0 {
		return number(rad), nil
	}
	return convertTo(quantity(rad, Unit{{units.sym["rad"], 1}}), Unit{{e.angle, 1}})
}

func inverseTrig(f func(float64) float64) func(*env, []Value) (Value, error) {
	return func(e *env, a []Value) (Value, error) {
		x, err := plainArg(a[0])
		if err != nil {
			return Value{}, err
		}
		return e.angleValue(f(x))
	}
}

func atan2Fn(e *env, a []Value) (Value, error) {
	y, err := plainArg(a[0])
	if err != nil {
		return Value{}, err
	}
	x, err := plainArg(a[1])
	if err != nil {
		return Value{}, err
	}
	return e.angleValue(math.Atan2(y, x))
}

// nthRoot takes the n-th root; every unit power must divide by n (sqrt of m² is m).
func nthRoot(v Value, n int) (Value, error) {
	if v.Kind != KindNumber {
		return Value{}, errPlain
	}
	for _, t := range v.Unit {
		if t.Pow%n != 0 {
			return Value{}, fmt.Errorf("can't take that root of %s", v.Unit)
		}
	}
	u := make(Unit, len(v.Unit))
	for i, t := range v.Unit {
		u[i] = Term{t.U, t.Pow / n}
	}
	switch n {
	case 2:
		v.Num = math.Sqrt(v.Num)
	case 3:
		v.Num = math.Cbrt(v.Num)
	default:
		if v.Num < 0 && n%2 == 1 {
			v.Num = -math.Pow(-v.Num, 1/float64(n))
		} else {
			v.Num = math.Pow(v.Num, 1/float64(n))
		}
	}
	v.Unit = u.compact()
	return v, nil
}

func rootFn(_ *env, a []Value) (Value, error) {
	k, err := plainArg(a[0])
	if err != nil {
		return Value{}, err
	}
	if k == math.Trunc(k) && k >= 1 && k <= maxUnitPow {
		return nthRoot(a[1], int(k))
	}
	x, err := plainArg(a[1])
	if err != nil {
		return Value{}, err
	}
	return number(math.Pow(x, 1/k)), nil
}

func roundFn(_ *env, a []Value) (Value, error) {
	v := a[0]
	if v.Kind != KindNumber {
		return Value{}, errPlain
	}
	digits := 0.0
	if len(a) == 2 {
		d, err := plainArg(a[1])
		if err != nil || d != math.Trunc(d) {
			return Value{}, errors.New("round's digits must be a whole number")
		}
		digits = d
	}
	p := math.Pow(10, digits)
	v.Num = math.Round(v.Num*p) / p
	return v, nil
}

func logFn(_ *env, a []Value) (Value, error) {
	x, err := plainArg(a[len(a)-1])
	if err != nil {
		return Value{}, err
	}
	if len(a) == 1 {
		return number(math.Log10(x)), nil
	}
	b, err := plainArg(a[0])
	if err != nil {
		return Value{}, err
	}
	return number(math.Log(x) / math.Log(b)), nil
}

// extreme returns min (sign −1) or max (sign 1), comparing in the first argument's unit.
func extreme(sign float64) func(*env, []Value) (Value, error) {
	return func(_ *env, a []Value) (Value, error) {
		var best Value
		first := true
		for v := range entries(a) {
			if v.Kind != KindNumber {
				return Value{}, errPlain
			}
			if first {
				best, first = v, false
				continue
			}
			_, x, err := align(best, v, false)
			if err != nil {
				return Value{}, err
			}
			if sign*(x-best.Num) > 0 {
				if len(best.Unit) == 0 {
					best = v
				} else {
					best.Num = x
				}
			}
		}
		return best, nil
	}
}

func gcd(a, b int64) int64 {
	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func intFold(f func(a, b int64) int64) func(*env, []Value) (Value, error) {
	return func(_ *env, a []Value) (Value, error) {
		acc, err := toInt(a[0])
		if err != nil {
			return Value{}, err
		}
		for _, v := range a[1:] {
			x, err := toInt(v)
			if err != nil {
				return Value{}, err
			}
			if acc == 0 && x == 0 {
				continue
			}
			acc = f(acc, x)
		}
		return number(float64(acc)), nil
	}
}

func fromUnixFn(e *env, a []Value) (Value, error) {
	x, err := plainArg(a[0])
	if err != nil {
		return Value{}, err
	}
	return fromUnix(x, e.now.Location())
}
