package calc

import (
	"errors"
	"math"
	"time"
)

func clockToday(now time.Time, h, m, s int) Value {
	y, mo, d := now.Date()
	return timeValue(time.Date(y, mo, d, h, m, s, 0, now.Location()), Clock)
}

func dayOf(t time.Time, offset int) Value {
	y, m, d := t.Date()
	return timeValue(time.Date(y, m, d+offset, 0, 0, 0, 0, t.Location()), Date)
}

var errDateRange = errors.New("date out of range")

// maxYears bounds how far date arithmetic may move a time.
const maxYears = 10000

// addTime handles + and − when a time is involved: time ± duration, duration + time,
// and time − time.
func addTime(a, b Value, sign float64) (Value, error) {
	if a.Kind == KindTime && b.Kind == KindTime {
		if sign > 0 {
			return Value{}, errors.New("can't add two times")
		}
		return timeDiff(a, b), nil
	}
	if a.Kind != KindTime {
		if sign < 0 {
			return Value{}, errors.New("can't subtract a time from a number")
		}
		a, b = b, a
	}
	if b.Unit.dim() != dTime {
		return Value{}, errors.New("add a duration such as 3 days to a time")
	}
	t := a.Time
	x := sign * b.Num
	if len(b.Unit) == 1 && b.Unit[0].Pow == 1 {
		if months, ok := calendarMonths[b.Unit[0].U.Sym]; ok {
			if m := x * float64(months); m == math.Trunc(m) {
				if !(math.Abs(m) <= 12*maxYears) {
					return Value{}, errDateRange
				}
				a.Time = addMonths(t, int(m))
				return a, nil
			}
		}
	}
	f, _ := b.Unit.factor()
	secs := x * f
	if days := secs / day; days == math.Trunc(days) {
		if !(math.Abs(days) <= 366*maxYears) {
			return Value{}, errDateRange
		}
		a.Time = t.AddDate(0, 0, int(days)) // keeps the wall clock across DST changes
		return a, nil
	}
	if !(math.Abs(secs) < math.MaxInt64/1e9) {
		return Value{}, errDateRange
	}
	a.Time = t.Add(time.Duration(math.Round(secs * 1e9)))
	if a.TimeKind == Date {
		a.TimeKind = DateTime
	}
	return a, nil
}

// addMonths moves t by m calendar months, clamping the day to the end of the target month:
// Jan 31 + 1 month is Feb 29 in a leap year.
func addMonths(t time.Time, m int) time.Time {
	y, mo, d := t.Date()
	first := time.Date(y, mo+time.Month(m), 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(d, last)-1)
}

// timeDiff is a − b: whole calendar days between dates, hours between clock times,
// fractional days otherwise.
func timeDiff(a, b Value) Value {
	switch {
	case a.TimeKind == Date && b.TimeKind == Date:
		ay, am, ad := a.Time.Date()
		by, bm, bd := b.Time.Date()
		days := time.Date(ay, am, ad, 0, 0, 0, 0, time.UTC).Sub(time.Date(by, bm, bd, 0, 0, 0, 0, time.UTC)).Hours() / 24
		return quantity(math.Round(days), Unit{{units.sym["d"], 1}})
	case a.TimeKind == Clock && b.TimeKind == Clock:
		return quantity(a.Time.Sub(b.Time).Hours(), Unit{{units.sym["h"], 1}})
	}
	return quantity(a.Time.Sub(b.Time).Hours()/24, Unit{{units.sym["d"], 1}})
}

// inZone shows the same instant in loc.
func inZone(v Value, loc *time.Location) (Value, error) {
	if v.Kind != KindTime {
		return Value{}, errors.New("only times convert to a timezone")
	}
	v.Time = v.Time.In(loc)
	if v.TimeKind == Date {
		v.TimeKind = DateTime
	}
	return v, nil
}

// atZone keeps the wall clock of v but places it in loc: 3pm PST.
func atZone(v Value, loc *time.Location) Value {
	t := v.Time
	v.Time = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), loc)
	return v
}

func toUnix(v Value) (Value, error) {
	if v.Kind != KindTime {
		return Value{}, errors.New("only times convert to unix time")
	}
	return Value{Num: float64(v.Time.Unix()), Format: FmtInt}, nil
}

// fromUnix reads seconds since 1970 as a time; it covers years 1 through 9999.
func fromUnix(x float64, loc *time.Location) (Value, error) {
	if !(x >= -62135596800 && x <= 253402300799) {
		return Value{}, errDateRange
	}
	sec, frac := math.Modf(x)
	return timeValue(time.Unix(int64(sec), int64(frac*1e9)).In(loc), DateTime), nil
}
