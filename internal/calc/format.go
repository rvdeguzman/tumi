package calc

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// formatValue renders a result; local is the user's zone, whose abbreviation is omitted.
func formatValue(v Value, local *time.Location) string {
	if v.Kind == KindTime {
		return formatTime(v, local)
	}
	if v.Percent {
		return formatNum(v.Num*100) + "%"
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

func formatPlain(x float64, f NumFormat) string {
	switch f {
	case FmtHex:
		return formatInt(x, 16, "0x")
	case FmtBin:
		return formatInt(x, 2, "0b")
	case FmtOct:
		return formatInt(x, 8, "0o")
	case FmtSci:
		return formatSci(x)
	case FmtInt:
		return formatInt(x, 10, "")
	}
	return formatNum(x)
}

func formatInt(x float64, base int, prefix string) string {
	r := math.Round(x)
	s := prefix + strings.ToUpper(strconv.FormatUint(uint64(math.Abs(r)), base))
	if r < 0 {
		return "-" + s
	}
	return s
}

// formatNum rounds to 10 significant digits and at most 8 decimals, with thousands
// separators; very large or tiny magnitudes switch to scientific notation.
func formatNum(x float64) string {
	if ax := math.Abs(x); ax != 0 && (ax >= 1e15 || ax < 1e-8) {
		return formatSci(x)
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

// formatMoney renders $1,234.50, -$5, 20 CHF or 0.5 BTC. Fiat shows no decimals when
// integral and exactly two otherwise; crypto keeps up to 8.
func formatMoney(x float64, code string) string {
	ax := math.Abs(x)
	r := round10(ax)
	s := formatNum(ax)
	if !cryptoCodes[code] && ax < 1e15 && r != math.Trunc(r) {
		s = group(strconv.FormatFloat(r, 'f', 2, 64))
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

func formatTime(v Value, local *time.Location) string {
	s := v.Time.Format(timeLayouts[v.TimeKind])
	if v.Time.Location().String() != local.String() {
		s += " " + v.Time.Format("MST")
	}
	return s
}
