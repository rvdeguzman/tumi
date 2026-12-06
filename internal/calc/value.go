package calc

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Base dimensions a Dim counts exponents over.
const (
	dimLength = iota
	dimMass
	dimTime
	dimTemp
	dimData
	dimMoney
	dimAngle
	numDims
)

// Dim is a unit's exponent per base dimension: speed is Length¹·Time⁻¹.
type Dim [numDims]int8

// BaseUnit is one named unit. A value v of it is v*Factor + Offset in the base unit of its
// dimension (metre, kilogram, second, kelvin, bit, US dollar, radian). Offset is nonzero only
// for °C and °F and applies only when the unit stands alone.
type BaseUnit struct {
	Sym      string // display symbol
	Dim      Dim
	Factor   float64
	Offset   float64
	Currency string // ISO code of a money unit; Factor is then USD per unit, 0 when no rate is known
	Expand   Unit   // definition of a compound unit in other units (mph is mi/h), nil otherwise
}

func (u *BaseUnit) factor() (float64, error) {
	if u.Currency != "" && u.Factor == 0 {
		return 0, fmt.Errorf("no rate for %s", u.Currency)
	}
	return u.Factor, nil
}

// Term is one unit raised to a nonzero power.
type Term struct {
	U   *BaseUnit
	Pow int
}

// Unit is a product of terms in display order; empty means unitless.
type Unit []Term

func (u Unit) dim() Dim {
	var d Dim
	for _, t := range u {
		for i, x := range t.U.Dim {
			d[i] += x * int8(t.Pow)
		}
	}
	return d
}

func (u Unit) factor() (float64, error) {
	f := 1.0
	for _, t := range u {
		x, err := t.U.factor()
		if err != nil {
			return 0, err
		}
		f *= math.Pow(x, float64(t.Pow))
	}
	return f, nil
}

// offset is the zero shift of a lone absolute temperature unit such as °C.
func (u Unit) offset() float64 {
	if len(u) == 1 && u[0].Pow == 1 {
		return u[0].U.Offset
	}
	return 0
}

func (u Unit) equal(o Unit) bool {
	if len(u) != len(o) {
		return false
	}
	for i := range u {
		if u[i] != o[i] {
			return false
		}
	}
	return true
}

func (u Unit) index(b *BaseUnit) int {
	for i, t := range u {
		if t.U == b {
			return i
		}
	}
	return -1
}

func (u Unit) pow(n int) Unit {
	out := make(Unit, len(u))
	for i, t := range u {
		out[i] = Term{t.U, t.Pow * n}
	}
	return out.compact()
}

// compact drops zero powers; an empty result is nil (unitless).
func (u Unit) compact() Unit {
	var out Unit
	for _, t := range u {
		if t.Pow != 0 {
			out = append(out, t)
		}
	}
	return out
}

// times multiplies two units symbolically, as written in a unit expression like km/h:
// identical units merge their powers, nothing is converted.
func (u Unit) times(o Unit, sign int) Unit {
	out := append(Unit(nil), u...)
	for _, t := range o {
		if i := out.index(t.U); i >= 0 {
			out[i].Pow += t.Pow * sign
			continue
		}
		out = append(out, Term{t.U, t.Pow * sign})
	}
	return out.compact()
}

// combine multiplies a by b^sign for arithmetic. A term of b whose unit has the same
// dimension as a term of a is converted into that term's unit first, so km/h · min becomes
// km and the returned scale carries the conversion. A dimensionless result folds to a plain
// number. When a compound unit keeps the result from reducing (mph·h), its definition is
// substituted and the shorter result wins: 60 mph · 2 h is 120 mi.
func combine(a, b Unit, sign int) (Unit, float64, error) {
	u, scale, err := combineTerms(a, b, sign)
	if err != nil || len(u) < 2 {
		return u, scale, err
	}
	ea, sa, okA := a.expanded()
	eb, sb, okB := b.expanded()
	if !okA && !okB {
		return u, scale, nil
	}
	if eu, escale, err := combineTerms(ea, eb, sign); err == nil && len(eu) < len(u) {
		return eu, escale * sa * math.Pow(sb, float64(sign)), nil
	}
	return u, scale, nil
}

// expanded substitutes each compound unit's definition (mph → mi/h, acre → ft²) and returns
// the scale that introduces; ok is false when u has no compound unit.
func (u Unit) expanded() (Unit, float64, bool) {
	var out Unit
	scale, ok := 1.0, false
	for _, t := range u {
		if t.U.Expand == nil {
			out = out.times(Unit{t}, 1)
			continue
		}
		f, _ := t.U.Expand.factor() // compound units are never money, so this cannot fail
		scale *= math.Pow(t.U.Factor/f, float64(t.Pow))
		out = out.times(t.U.Expand.pow(t.Pow), 1)
		ok = true
	}
	return out, scale, ok
}

func combineTerms(a, b Unit, sign int) (Unit, float64, error) {
	out := append(Unit(nil), a...)
	scale := 1.0
	for _, t := range b {
		p := t.Pow * sign
		i := out.index(t.U)
		if i < 0 {
			for j, o := range out {
				if o.U.Dim == t.U.Dim {
					from, err := t.U.factor()
					if err != nil {
						return nil, 0, err
					}
					to, err := o.U.factor()
					if err != nil {
						return nil, 0, err
					}
					scale *= math.Pow(from/to, float64(p))
					i = j
					break
				}
			}
		}
		if i < 0 {
			out = append(out, Term{t.U, p})
			continue
		}
		out[i].Pow += p
	}
	out = out.compact()
	if len(out) > 0 && out.dim() == (Dim{}) {
		f, err := out.factor()
		if err != nil {
			return nil, 0, err
		}
		return nil, scale * f, nil
	}
	return out, scale, nil
}

// convertNum converts x from one unit to another of the same dimension.
func convertNum(x float64, from, to Unit) (float64, error) {
	if from.equal(to) {
		return x, nil
	}
	ff, tf, err := factors(from, to)
	if err != nil {
		return 0, err
	}
	return (x*ff + from.offset() - to.offset()) / tf, nil
}

// convertDelta converts a difference, which has no zero shift: a rise of 9 °F is 5 °C.
func convertDelta(x float64, from, to Unit) (float64, error) {
	if from.equal(to) {
		return x, nil
	}
	ff, tf, err := factors(from, to)
	if err != nil {
		return 0, err
	}
	return x * ff / tf, nil
}

// factors returns the base-unit factors of two units of the same dimension.
func factors(from, to Unit) (float64, float64, error) {
	if from.dim() != to.dim() {
		return 0, 0, fmt.Errorf("can't convert %s to %s", from, to)
	}
	ff, err := from.factor()
	if err != nil {
		return 0, 0, err
	}
	tf, err := to.factor()
	if err != nil {
		return 0, 0, err
	}
	return ff, tf, nil
}

func (u Unit) String() string { return unitText(u, "") }

// unitText renders u as km/h, m/s², N·m or kg/(m·s²). A non-empty lead (such as "$5") stands
// in front as the first factor, so a money rate renders as $5/h.
func unitText(u Unit, lead string) string {
	var num, den []string
	if lead != "" {
		num = append(num, lead)
	}
	for _, t := range u {
		if t.Pow > 0 {
			num = append(num, t.U.Sym+superscript(t.Pow))
		} else {
			den = append(den, t.U.Sym+superscript(-t.Pow))
		}
	}
	s := strings.Join(num, "·")
	switch {
	case len(den) == 0:
		return s
	case len(num) == 0:
		parts := make([]string, 0, len(u))
		for _, t := range u {
			parts = append(parts, t.U.Sym+superscript(t.Pow))
		}
		return strings.Join(parts, "·")
	case len(den) == 1:
		return s + "/" + den[0]
	default:
		return s + "/(" + strings.Join(den, "·") + ")"
	}
}

func superscript(n int) string {
	if n == 1 {
		return ""
	}
	const digits = "⁰¹²³⁴⁵⁶⁷⁸⁹"
	var b strings.Builder
	for _, c := range fmt.Sprint(n) {
		if c == '-' {
			b.WriteString("⁻")
			continue
		}
		b.WriteString(string([]rune(digits)[c-'0']))
	}
	return b.String()
}

// ValueKind tags which part of a Value is meaningful.
type ValueKind uint8

const (
	KindNumber ValueKind = iota
	KindTime
	KindMatrix
)

// NumFormat is how a number is displayed.
type NumFormat uint8

const (
	FmtDec NumFormat = iota
	FmtHex
	FmtBin
	FmtOct
	FmtSci
	FmtInt   // whole number without separators, e.g. a unix timestamp
	FmtColor // a whole number from 0 to 0xFFFFFF shown as #RRGGBB
)

// TimeKind is which parts of a time are shown.
type TimeKind uint8

const (
	Date TimeKind = iota
	DateTime
	Clock
)

// Value is the result of an expression: a number with unit, an instant, or a matrix.
type Value struct {
	Kind ValueKind

	// KindNumber
	Num     float64 // a percent holds its fraction: 20% is 0.2
	Unit    Unit
	Percent bool
	Format  NumFormat

	// KindTime
	Time     time.Time
	TimeKind TimeKind

	// KindMatrix
	Mat Matrix
}

func number(x float64) Value { return Value{Num: x} }

func quantity(x float64, u Unit) Value { return Value{Num: x, Unit: u} }

func timeValue(t time.Time, k TimeKind) Value {
	return Value{Kind: KindTime, Time: t, TimeKind: k}
}
