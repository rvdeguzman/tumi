package calc

import (
	"errors"
	"fmt"
	"math"
)

// function is one row of the function table. maxArgs < 0 means variadic.
type function struct {
	minArgs, maxArgs int
	call             func(e *env, args []Value) (Value, error)
}

var functions = map[string]function{
	"sqrt":      {1, 1, func(_ *env, a []Value) (Value, error) { return nthRoot(a[0], 2) }},
	"cbrt":      {1, 1, func(_ *env, a []Value) (Value, error) { return nthRoot(a[0], 3) }},
	"root":      {2, 2, rootFn},
	"abs":       {1, 1, keepUnit(math.Abs)},
	"ceil":      {1, 1, keepUnit(math.Ceil)},
	"floor":     {1, 1, keepUnit(math.Floor)},
	"trunc":     {1, 1, keepUnit(math.Trunc)},
	"round":     {1, 2, roundFn},
	"ln":        {1, 1, plain(math.Log)},
	"log":       {1, 2, logFn},
	"log2":      {1, 1, plain(math.Log2)},
	"exp":       {1, 1, plain(math.Exp)},
	"fact":      {1, 1, func(_ *env, a []Value) (Value, error) { return factorial(a[0]) }},
	"factorial": {1, 1, func(_ *env, a []Value) (Value, error) { return factorial(a[0]) }},
	"sin":       {1, 1, trig(math.Sin)},
	"cos":       {1, 1, trig(math.Cos)},
	"tan":       {1, 1, trig(math.Tan)},
	"asin":      {1, 1, inverseTrig(math.Asin)},
	"acos":      {1, 1, inverseTrig(math.Acos)},
	"atan":      {1, 1, inverseTrig(math.Atan)},
	"arcsin":    {1, 1, inverseTrig(math.Asin)},
	"arccos":    {1, 1, inverseTrig(math.Acos)},
	"arctan":    {1, 1, inverseTrig(math.Atan)},
	"sinh":      {1, 1, plain(math.Sinh)},
	"cosh":      {1, 1, plain(math.Cosh)},
	"tanh":      {1, 1, plain(math.Tanh)},
	"min":       {1, -1, extreme(-1)},
	"max":       {1, -1, extreme(1)},
	"gcd":       {1, -1, intFold(gcd)},
	"lcm":       {1, -1, intFold(func(a, b int64) int64 { return a / gcd(a, b) * b })},
	"fromunix":  {1, 1, fromUnixFn},
}

func (f function) apply(e *env, name string, args []Value) (Value, error) {
	if len(args) < f.minArgs || f.maxArgs >= 0 && len(args) > f.maxArgs {
		return Value{}, fmt.Errorf("wrong number of arguments to %s", name)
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

// trig takes radians: an angle unit converts to radians, a plain number already is.
func trig(f func(float64) float64) func(*env, []Value) (Value, error) {
	return func(_ *env, a []Value) (Value, error) {
		v := a[0]
		if v.Kind != KindNumber {
			return Value{}, errPlain
		}
		x := v.Num
		if len(v.Unit) > 0 {
			var err error
			if x, err = convertNum(v.Num, v.Unit, Unit{{units.sym["rad"], 1}}); err != nil {
				return Value{}, err
			}
		}
		return number(f(x)), nil
	}
}

// inverseTrig returns radians as a unit, so asin(1) in deg is 90°.
func inverseTrig(f func(float64) float64) func(*env, []Value) (Value, error) {
	return func(_ *env, a []Value) (Value, error) {
		x, err := plainArg(a[0])
		if err != nil {
			return Value{}, err
		}
		return quantity(f(x), Unit{{units.sym["rad"], 1}}), nil
	}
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
		best := a[0]
		if best.Kind != KindNumber {
			return Value{}, errPlain
		}
		for _, v := range a[1:] {
			if v.Kind != KindNumber {
				return Value{}, errPlain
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
