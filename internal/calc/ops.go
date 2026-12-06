package calc

import (
	"errors"
	"fmt"
	"math"
)

var (
	errDivZero  = errors.New("division by zero")
	errTimeOp   = errors.New("can't do that with a time")
	errInt      = errors.New("bitwise operations need whole numbers")
	errTooLarge = errors.New("number too large")
	errRange    = errors.New("result out of range")
)

// maxUnitPow bounds the power a unit can be raised to (m^100).
const maxUnitPow = 100

// add computes a + sign·b. The result keeps a's unit: a unitless side adopts the other's,
// and b converts into a's unit as a difference (20 °C + 5 K is 25 °C). A percent b scales a:
// X + 20% = X·1.2.
func add(a, b Value, sign float64) (Value, error) {
	if a.Kind == KindMatrix || b.Kind == KindMatrix {
		return matAdd(a, b, sign)
	}
	if a.Kind == KindTime || b.Kind == KindTime {
		return addTime(a, b, sign)
	}
	switch {
	case b.Percent && !a.Percent:
		a.Num *= 1 + sign*b.Num
		return a, nil
	case a.Percent && !b.Percent && len(b.Unit) == 0:
		a.Num += sign * b.Num / 100 // percentage points
		return a, nil
	}
	f := mixFormat(a, b)
	a, bn, err := align(a, b, true)
	if err != nil {
		return Value{}, err
	}
	a.Num += sign * bn
	a.Percent = a.Percent && b.Percent
	a.Format = f
	return a, nil
}

// mixFormat is the display format of the result of an operation on a and b: the left
// operand's, unless that is plain decimal, so hex stays hex (0xFF + 1 is 0x100). A plain
// number's format does not recast a quantity: $5 * 0x10 is $80.
func mixFormat(a, b Value) NumFormat {
	switch {
	case len(a.Unit) == 0 && len(b.Unit) > 0:
		return b.Format
	case len(a.Unit) > 0 && len(b.Unit) == 0, a.Format != FmtDec:
		return a.Format
	}
	return b.Format
}

// align gives a and b a common unit (a's, or b's when a has none) and returns b's
// magnitude in it; delta converts b as a difference, without a temperature's zero shift.
func align(a, b Value, delta bool) (Value, float64, error) {
	switch {
	case len(b.Unit) == 0:
		return a, b.Num, nil
	case len(a.Unit) == 0:
		a.Unit = b.Unit
		return a, b.Num, nil
	}
	if delta {
		x, err := convertDelta(b.Num, b.Unit, a.Unit)
		return a, x, err
	}
	x, err := convertNum(b.Num, b.Unit, a.Unit)
	return a, x, err
}

func mul(a, b Value) (Value, error) {
	if a.Kind == KindMatrix || b.Kind == KindMatrix {
		return matMulValues(a, b)
	}
	if a.Kind == KindTime || b.Kind == KindTime {
		return Value{}, errTimeOp
	}
	switch {
	case b.Percent && !a.Percent:
		a.Num *= b.Num
		return a, nil
	case a.Percent && !b.Percent:
		b.Num *= a.Num
		return b, nil
	}
	u, scale, err := combine(a.Unit, b.Unit, 1)
	if err != nil {
		return Value{}, err
	}
	return Value{Num: a.Num * b.Num * scale, Unit: u, Percent: a.Percent, Format: mixFormat(a, b)}, nil
}

func div(a, b Value) (Value, error) {
	if a.Kind == KindMatrix || b.Kind == KindMatrix {
		return matDiv(a, b)
	}
	if a.Kind == KindTime || b.Kind == KindTime {
		return Value{}, errTimeOp
	}
	if b.Num == 0 {
		return Value{}, errDivZero
	}
	switch {
	case b.Percent && !a.Percent:
		a.Num /= b.Num
		return a, nil
	case a.Percent && !b.Percent && len(b.Unit) == 0:
		a.Num /= b.Num
		return a, nil
	}
	u, scale, err := combine(a.Unit, b.Unit, -1)
	if err != nil {
		return Value{}, err
	}
	return Value{Num: a.Num / b.Num * scale, Unit: u, Format: mixFormat(a, b)}, nil
}

func mod(a, b Value) (Value, error) {
	if a.Kind == KindMatrix || b.Kind == KindMatrix {
		return Value{}, errMatrixOp
	}
	if a.Kind == KindTime || b.Kind == KindTime {
		return Value{}, errTimeOp
	}
	f := mixFormat(a, b)
	a, bn, err := align(a, b, false)
	if err != nil {
		return Value{}, err
	}
	if bn == 0 {
		return Value{}, errDivZero
	}
	a.Num = math.Mod(a.Num, bn)
	a.Format = f
	return a, nil
}

func power(a, b Value) (Value, error) {
	if a.Kind == KindMatrix {
		return matPower(a, b)
	}
	if b.Kind == KindMatrix {
		return Value{}, errMatrixOp
	}
	if a.Kind == KindTime || b.Kind == KindTime {
		return Value{}, errTimeOp
	}
	if len(b.Unit) > 0 {
		return Value{}, errors.New("an exponent can't have a unit")
	}
	if len(a.Unit) > 0 {
		if b.Num != math.Trunc(b.Num) {
			return Value{}, errors.New("a unit can only be raised to a whole power")
		}
		if math.Abs(b.Num) > maxUnitPow {
			return Value{}, errRange
		}
		a.Unit = a.Unit.pow(int(b.Num))
	}
	a.Num = math.Pow(a.Num, b.Num)
	return a, nil
}

func negate(a Value) (Value, error) {
	if a.Kind == KindMatrix {
		return matrixValue(a.Mat.apply(func(x float64) float64 { return -x })), nil
	}
	if a.Kind == KindTime {
		return Value{}, errTimeOp
	}
	a.Num = -a.Num
	return a, nil
}

func factorial(v Value) (Value, error) {
	x, err := plainArg(v)
	if err != nil || x < 0 || x > 170 || x != math.Trunc(x) {
		return Value{}, errors.New("factorial needs a whole number from 0 to 170")
	}
	r := 1.0
	for i := 2.0; i <= x; i++ {
		r *= i
	}
	return number(r), nil
}

func toInt(v Value) (int64, error) {
	if v.Kind != KindNumber || len(v.Unit) > 0 || v.Percent || v.Num != math.Trunc(v.Num) || math.Abs(v.Num) > 1<<62 {
		return 0, errInt
	}
	return int64(v.Num), nil
}

var bitOps = map[string]func(a, b int64) int64{
	"|":   func(a, b int64) int64 { return a | b },
	"xor": func(a, b int64) int64 { return a ^ b },
	"&":   func(a, b int64) int64 { return a & b },
	"<<":  func(a, b int64) int64 { return a << b },
	">>":  func(a, b int64) int64 { return a >> b },
}

func bitwise(op string, a, b Value) (Value, error) {
	x, err := toInt(a)
	if err != nil {
		return Value{}, err
	}
	y, err := toInt(b)
	if err != nil {
		return Value{}, err
	}
	if (op == "<<" || op == ">>") && (y < 0 || y > 63) {
		return Value{}, errors.New("shift must be between 0 and 63")
	}
	r := bitOps[op](x, y)
	if op == "<<" && r>>y != x {
		return Value{}, errRange
	}
	return Value{Num: float64(r), Format: mixFormat(a, b)}, nil
}

func bitNot(a Value) (Value, error) {
	x, err := toInt(a)
	if err != nil {
		return Value{}, err
	}
	return Value{Num: float64(^x), Format: a.Format}, nil
}

// convertTo converts v into unit u; a unitless v simply takes u.
func convertTo(v Value, u Unit) (Value, error) {
	if v.Kind == KindTime {
		return Value{}, fmt.Errorf("can't convert a time to %s", u)
	}
	if len(v.Unit) == 0 {
		v.Unit, v.Percent = u, false
		return v, nil
	}
	x, err := convertNum(v.Num, v.Unit, u)
	if err != nil {
		return Value{}, err
	}
	v.Num, v.Unit = x, u
	return v, nil
}

func withFormat(v Value, f NumFormat) (Value, error) {
	if v.Kind == KindTime {
		return Value{}, errTimeOp
	}
	switch n, whole := wholeInt(v.Num); {
	case (f == FmtHex || f == FmtBin || f == FmtOct) && !whole:
		return Value{}, errors.New("only whole numbers have hex, binary or octal forms")
	case f == FmtColor && (!whole || n < 0 || n > 0xFFFFFF || len(v.Unit) > 0):
		return Value{}, errors.New("a color is a whole number from #000000 to #FFFFFF")
	}
	v.Format, v.Percent = f, false
	return v, nil
}

// percentOf applies p% of/on/off x, or solves p% of/on/off what is x.
func percentOf(word string, p Value, x Value, what bool) (Value, error) {
	if x.Kind == KindMatrix {
		return Value{}, errMatrixOp
	}
	if x.Kind == KindTime {
		return Value{}, errTimeOp
	}
	f := percentWords[word](p.Num)
	if !what {
		x.Num *= f
		return x, nil
	}
	if f == 0 {
		return Value{}, errDivZero
	}
	x.Num /= f
	return x, nil
}

// asPercent expresses x relative to y: x as a % of y = x/y, on y = (x−y)/y, off y = (y−x)/y.
func asPercent(word string, x, y Value) (Value, error) {
	if x.Kind == KindMatrix || y.Kind == KindMatrix {
		return Value{}, errMatrixOp
	}
	if x.Kind == KindTime || y.Kind == KindTime {
		return Value{}, errTimeOp
	}
	_, yn, err := align(x, y, false)
	if err != nil {
		return Value{}, err
	}
	if yn == 0 {
		return Value{}, errDivZero
	}
	r := map[string]float64{"of": x.Num / yn, "on": (x.Num - yn) / yn, "off": (yn - x.Num) / yn}[word]
	return Value{Num: r, Percent: true}, nil
}
