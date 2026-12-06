package calc

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// formatValue renders a result; local is the user's zone, whose abbreviation is omitted.
func formatValue(v Value, local *time.Location) string {
	switch v.Kind {
	case KindTime:
		return formatTime(v, local)
	case KindMatrix:
		return formatMatrix(v.Mat)
	}
	if v.Percent {
		return formatNum(v.Num*100) + "%"
	}
	if c, ok := colorHex(v); ok {
		return c
	}
	if v.Format == FmtDec && len(v.Unit) > 0 && v.Unit[0].U.Currency != "" && v.Unit[0].Pow == 1 {
		return unitText(v.Unit[1:], formatMoney(v.Num, v.Unit[0].U.Currency))
	}
	s := formatPlain(v.Num, v.Format)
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

func formatPlain(x float64, f NumFormat) string {
	if f == FmtSci {
		return formatSci(x)
	}
	if b, ok := intBases[f]; ok {
		if n, whole := wholeInt(x); whole {
			return formatInt(n, b.base, b.prefix)
		}
	}
	return formatNum(x)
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

// formatNum prints integers below 1e15 exactly; other numbers round to 10 significant digits
// and at most 8 decimals. Thousands get separators; very large or tiny magnitudes switch to
// scientific notation.
func formatNum(x float64) string {
	if ax := math.Abs(x); ax != 0 && !(ax < 1e15 && ax >= 1e-8) {
		return formatSci(x)
	}
	if x == math.Trunc(x) {
		return group(trimZeros(strconv.FormatFloat(x, 'f', 0, 64)))
	}
	r := round10(x)
	s := strconv.FormatFloat(r, 'f', -1, 64)
	if _, frac, ok := strings.Cut(s, "."); ok && len(frac) > 8 {
		s = strconv.FormatFloat(r, 'f', 8, 64)
	}
	return group(trimZeros(s))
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

// group inserts thousands separators into the integer part of a decimal string.
func group(s string) string {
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

// formatMoney renders $1,234.50, -$5, 20 CHF or 0.5 BTC. Fiat rounds to cents and shows no
// decimals when that is whole; crypto rounds to 8 decimals.
func formatMoney(x float64, code string) string {
	ax := math.Abs(x)
	var s string
	switch {
	case !(ax < 1e15):
		s = formatSci(ax)
	case cryptoCodes[code]:
		s = group(trimZeros(strconv.FormatFloat(ax, 'f', 8, 64)))
	default:
		s = group(strings.TrimSuffix(strconv.FormatFloat(ax, 'f', 2, 64), ".00"))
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
