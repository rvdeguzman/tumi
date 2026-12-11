package calc

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// value renders a result; local is the user's zone, whose abbreviation is omitted.
func (o Options) value(v Value, local *time.Location) string {
	switch v.Kind {
	case KindTime:
		return formatTime(v, local)
	case KindMatrix:
		return formatMatrix(v.Mat, o)
	}
	if v.Percent {
		return o.num(v.Num*100) + "%"
	}
	if c, ok := colorHex(v); ok {
		return c
	}
	if v.Format == FmtDec && len(v.Unit) > 0 && v.Unit[0].U.Currency != "" && v.Unit[0].Pow == 1 {
		return unitText(v.Unit[1:], o.money(v.Num, v.Unit[0].U.Currency))
	}
	s := o.plain(v.Num, v.Format)
	if len(v.Unit) == 0 {
		return s
	}
	u := v.Unit.String()
	if u == "°" {
		return s + u
	}
	return s + " " + u
}

// intBases are the formats that show a whole number in a base; a value that is not a whole
// number in int64 range (255 in hex, then / 2) falls back to decimal. A color out of range
// (#FFFFFF + 1) shows in hex.
var intBases = map[NumFormat]struct {
	base   int
	prefix string
}{FmtHex: {16, "0x"}, FmtBin: {2, "0b"}, FmtOct: {8, "0o"}, FmtInt: {10, ""}, FmtColor: {16, "0x"}}

func (o Options) plain(x float64, f NumFormat) string {
	if f == FmtSci {
		return formatSci(x)
	}
	if b, ok := intBases[f]; ok {
		if n, whole := wholeInt(x); whole {
			return formatInt(n, b.base, b.prefix)
		}
	}
	return o.num(x)
}

// wholeInt returns x as an int64 when it is a whole number, allowing float noise, in range.
func wholeInt(x float64) (int64, bool) {
	r := math.Round(x)
	if !(math.Abs(r) < 1<<63 && math.Abs(x-r) <= 1e-9*math.Max(1, math.Abs(r))) {
		return 0, false
	}
	return int64(r), true
}

// colorHex renders v as #RRGGBB when it is a color: a unitless whole number from 0 to
// 0xFFFFFF in color format.
func colorHex(v Value) (string, bool) {
	if v.Kind != KindNumber || v.Format != FmtColor || v.Percent || len(v.Unit) > 0 {
		return "", false
	}
	n, ok := wholeInt(v.Num)
	if !ok || n < 0 || n > 0xFFFFFF {
		return "", false
	}
	return fmt.Sprintf("#%06X", n), true
}

func formatInt(n int64, base int, prefix string) string {
	u := uint64(n)
	if n < 0 {
		u = -u
	}
	s := prefix + strings.ToUpper(strconv.FormatUint(u, base))
	if n < 0 {
		return "-" + s
	}
	return s
}

// num prints a plain number. With auto decimals, integers below 1e15 print exactly and other
// numbers round to 10 significant digits and at most 8 decimals; with fixed decimals every
// number has exactly that many. Very large magnitudes, and with auto decimals very tiny ones,
// switch to scientific notation.
func (o Options) num(x float64) string {
	ax := math.Abs(x)
	if ax != 0 && !(ax < 1e15 && (ax >= 1e-8 || o.Decimals >= 0)) {
		return formatSci(x)
	}
	if o.Decimals >= 0 {
		return o.group(fixed(x, o.Decimals))
	}
	if x == math.Trunc(x) {
		return o.group(trimZeros(strconv.FormatFloat(x, 'f', 0, 64)))
	}
	r := round10(x)
	s := strconv.FormatFloat(r, 'f', -1, 64)
	if _, frac, ok := strings.Cut(s, "."); ok && len(frac) > 8 {
		s = strconv.FormatFloat(r, 'f', 8, 64)
	}
	return o.group(trimZeros(s))
}

// fixed prints x with exactly n decimals, without the sign of a value that rounds to zero.
func fixed(x float64, n int) string {
	s := strconv.FormatFloat(x, 'f', n, 64)
	if strings.Trim(s, "-0.") == "" {
		return strings.TrimPrefix(s, "-")
	}
	return s
}

func round10(x float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'g', 10, 64), 64)
	return r
}

func trimZeros(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		return "0"
	}
	return s
}

// formatSci renders 1.5e+20 and 2.55e+2 (no zero-padded exponent).
func formatSci(x float64) string {
	if math.IsInf(x, 0) || math.IsNaN(x) {
		return strconv.FormatFloat(x, 'g', -1, 64)
	}
	mant, exp, _ := strings.Cut(strconv.FormatFloat(x, 'e', 9, 64), "e")
	digits := strings.TrimLeft(exp[1:], "0")
	if digits == "" {
		digits = "0"
	}
	return trimZeros(mant) + "e" + exp[:1] + digits
}

// group inserts thousands separators into the integer part of a decimal string when
// o.Thousands is set.
func (o Options) group(s string) string {
	if !o.Thousands {
		return s
	}
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	intPart, frac, hasFrac := strings.Cut(s, ".")
	var b strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if hasFrac {
		b.WriteByte('.')
		b.WriteString(frac)
	}
	return sign + b.String()
}

// money renders $1,234.50, -$5, 20 CHF or 0.5 BTC. With auto decimals fiat rounds to cents
// and shows no decimals when that is whole, and crypto rounds to 8 decimals; fixed decimals
// apply to every currency.
func (o Options) money(x float64, code string) string {
	ax := math.Abs(x)
	var s string
	switch {
	case !(ax < 1e15):
		s = formatSci(ax)
	case o.Decimals >= 0:
		s = o.group(strconv.FormatFloat(ax, 'f', o.Decimals, 64))
	case cryptoCodes[code]:
		s = o.group(trimZeros(strconv.FormatFloat(ax, 'f', 8, 64)))
	default:
		s = o.group(strings.TrimSuffix(strconv.FormatFloat(ax, 'f', 2, 64), ".00"))
	}
	sign := ""
	if x < 0 && strings.Trim(s, "0.,") != "" {
		sign = "-"
	}
	if sym, ok := currencySymbols[code]; ok {
		return sign + sym + s
	}
	return sign + s + " " + code
}

var timeLayouts = map[TimeKind]string{
	Date:     "Mon, Jan 2, 2006",
	DateTime: "Mon, Jan 2, 2006 at 3:04 PM",
	Clock:    "3:04 PM",
}

// formatTime shows the zone abbreviation when the zone differs from the user's at that
// instant; zones compare by abbreviation and offset, since the local zone's name is "Local".
func formatTime(v Value, local *time.Location) string {
	s := v.Time.Format(timeLayouts[v.TimeKind])
	name, offset := v.Time.Zone()
	if localName, localOffset := v.Time.In(local).Zone(); name != localName || offset != localOffset {
		s += " " + name
	}
	return s
}
