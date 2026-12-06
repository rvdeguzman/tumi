package calc

import (
	"reflect"
	"testing"
	"time"
)

var (
	nyc, _   = time.LoadLocation("America/New_York")
	testNow  = time.Date(2026, 12, 6, 15, 4, 0, 0, nyc)
	testRate = Rates{USDPer: map[string]float64{"EUR": 1.10, "GBP": 1.25, "JPY": 0.0067, "BTC": 100000, "CHF": 1.12}}
)

func evalLines(lines ...string) []LineResult {
	return NewEngine(testRate).EvalDocument(lines, testNow)
}

// errRow marks a line that must fail evaluation.
const errRow = "<err>"

func TestLines(t *testing.T) {
	rows := []struct{ in, want string }{
		// Required rows.
		{"20% of 100", "20"},
		{"5% on 30", "31.5"},
		{"6% off 40", "37.6"},
		{"50 as a % of 100", "50%"},
		{"5% of what is 6", "120"},
		{"$100 - 20%", "$80"},
		{"5 km in miles", "3.10685596 mi"},
		{"100 °F in °C", "37.77777778 °C"},
		{"10 km/h * 30 min", "5 km"},
		{"€20 in USD", "$22"},
		{"$30 + €20", "$52"},
		{"1 BTC in EUR", "€90,909.09"},
		{"255 in hex", "0xFF"},
		{"0.1 + 0.2", "0.3"},
		{"2^10", "1,024"},
		{"-2^2", "-4"},
		{"sqrt 16", "4"},
		{"5!", "120"},
		{"sin(30°)", "0.5"},
		{"Rent 1200 + utilities 150", "1,350"},
		{"1 GiB in MB", "1,073.741824 MB"},
		{"3 in in cm", "7.62 cm"},
		{"2pi", "6.28318531"},
		{"hello world", ""},
		{"1/0", errRow},

		// Line structure.
		{"", ""},
		{"# Budget", ""},
		{"// just a comment", ""},
		{"5 + 5 // ten", "10"},
		{`"apples" 5 + 3`, "8"},
		{"Rent: $1200", "$1,200"},
		{"Lunch at 12:30", "12:30 PM"},
		{"I paid $20 for lunch and $5 tip", "$25"},
		{"I walked 5 km to the store", "5 km"},

		// Lexing: numbers and literals.
		{"1,000,000 + 1", "1,000,001"},
		{"max(1,000)", "1"},
		{"1_000", "1,000"},
		{".5", "0.5"},
		{"1e3", "1,000"},
		{"0xFF + 1", "256"},
		{"0b1010", "10"},
		{"0o17", "15"},
		{"3pm", "3:00 PM"},
		{"3:30pm", "3:30 PM"},
		{"3:30 pm", "3:30 PM"},
		{"15:30", "3:30 PM"},
		{"15:30:10", "3:30 PM"},
		{"2024-12-25", "Wed, Dec 25, 2024"},

		// Lexing: multi-word names and Unicode.
		{"5 sq ft in sq in", "720 in²"},
		{"100 square meters in sq ft", "1,076.391042 ft²"},
		{"1 cubic feet in L", "28.31684659 L"},
		{"8 fl oz in ml", "236.5882365 ml"},
		{"1 light year in km", "9,460,730,473,000 km"},
		{"6 multiplied by 7", "42"},
		{"20 divided by 4", "5"},
		{"6 × 7", "42"},
		{"10 ÷ 4", "2.5"},
		{"10 − 3", "7"},
		{"π", "3.14159265"},
		{"2 m²", "2 m²"},
		{"2 m³ in L", "2,000 L"},
		{"5 km → m", "5,000 m"},
		{"£5 + 10 GBP", "£15"},
		{"¥1000 in USD", "$6.70"},
		{"₹100", "₹100"},
		{"₿0.5", "0.5 BTC"},

		// Conversion operators.
		{"5 km to m", "5,000 m"},
		{"5 km into m", "5,000 m"},
		{"5 km as m", "5,000 m"},
		{"5 km -> m", "5,000 m"},
		{"1 km in m in cm", "100,000 cm"},
		{"1 km + 500 m in cm", "150,000 cm"},
		{"120 as a % on 100", "20%"},
		{"80 as a % off 100", "20%"},
		{"25 as % of 200", "12.5%"},
		{"0.25 as %", "25%"},
		{"3 in", "3 in"},
		{"3 in + 1 in", "4 in"},
		{"3 in cm", "3 cm"},
		{"12 in in ft", "1 ft"},

		// Bitwise and shifts.
		{"6 | 3", "7"},
		{"6 xor 3", "5"},
		{"6 & 3", "2"},
		{"1 << 4", "16"},
		{"256 >> 2", "64"},
		{"~5", "-6"},
		{"1.5 & 1", errRow},

		// Additive and multiplicative, words included.
		{"5 plus 3 minus 1", "7"},
		{"10 with 5", "15"},
		{"10 without 4", "6"},
		{"3 times 4", "12"},
		{"7 mul 6", "42"},
		{"10 mod 3", "1"},
		{"10 % 3", "1"},
		{"10 divide by 4", "2.5"},
		{"3(4+1)", "15"},
		{"2 2", ""},
		{"km", ""},

		// Percent phrasings.
		{"5% on what is 31.5", "30"},
		{"6% off what is 37.6", "40"},
		{"200 + 10%", "220"},
		{"$50 * 10%", "$5"},
		{"50% + 10%", "60%"},
		{"20% off $40", "$32"},

		// Unary, power, postfix.
		{"-(3 + 2)", "-5"},
		{"+5", "5"},
		{"2^3^2", "512"},
		{"2**-1", "0.5"},
		{"5²", "25"},
		{"25%", "25%"},
		{"5k", "5,000"},
		{"$2M", "$2,000,000"},
		{"3 billion", "3,000,000,000"},
		{"1.5bn", "1,500,000,000"},
		{"5 thousand dollars", "$5,000"},
		{"3.5!", errRow},

		// Primaries.
		{"$5", "$5"},
		{"5$", "$5"},
		{"5 USD", "$5"},
		{"5 usd", "$5"},
		{"20 CHF", "20 CHF"},
		{"EUR 5", "€5"},
		{"5 euros in dollars", "$5.50"},
		{"USD in EUR", "€0.91"},
		{"mile in km", "1.609344 km"},
		{"-$5", "-$5"},
		{"$1234.5", "$1,234.50"},
		{"(1 + 2) * 3", "9"},

		// Unit semantics.
		{"$10 + 5", "$15"},
		{"10 km / 5 m", "2,000"},
		{"$5/hour * 40 hours", "$200"},
		{"$5 per hour * 40 hours", "$200"},
		{"3 m * 4 m", "12 m²"},
		{"2 N * 3 m", "6 N·m"},
		{"9.81 m/s^2", "9.81 m/s²"},
		{"5 km/h in m/s", "1.38888889 m/s"},
		{"60 mph in kph", "96.56064 km/h"},
		{"5 km in kg", errRow},
		{"10 Hz * 2 s", "20"},
		{"$1 / €1", "0.90909091"},

		// Unit families.
		{"6 ft in m", "1.8288 m"},
		{"1 nmi in km", "1.852 km"},
		{"100 px in pt", "75 pt"},
		{"1 em in px", "16 px"},
		{"1 acre in sq ft", "43,560 ft²"},
		{"1 ha in m2", "10,000 m²"},
		{"1 gal in L", "3.78541178 L"},
		{"1 cup in tbsp", "16 tbsp"},
		{"10 kg in lb", "22.04622622 lb"},
		{"1 lb in oz", "16 oz"},
		{"5 ct in g", "1 g"},
		{"1 st in kg", "6.35029318 kg"},
		{"90 min in h", "1.5 h"},
		{"2 weeks in days", "14 d"},
		{"1 year in days", "365.2425 d"},
		{"1 day in hours", "24 h"},
		{"0 C in F", "32 °F"},
		{"300 K in °C", "26.85 °C"},
		{"8 bits in bytes", "1 B"},
		{"100 Mb in MB", "12.5 MB"},
		{"1 MB in KiB", "976.5625 KiB"},
		{"90 deg in rad", "1.57079633 rad"},
		{"asin(1) in deg", "90°"},
		{"1 turn in °", "360°"},
		{"10 knots in km/h", "18.52 km/h"},
		{"1 kWh in J", "3,600,000 J"},
		{"1 kcal in kJ", "4.184 kJ"},
		{"1 hp in W", "745.6998716 W"},
		{"1 atm in psi", "14.69594878 psi"},
		{"1 bar in kPa", "100 kPa"},
		{"1 GHz in MHz", "1,000 MHz"},

		// Currency.
		{"10 CAD", "10 CAD"},
		{"10 CAD in USD", errRow},
		{"$30 + €20 in EUR", "€47.27"},
		{"1 BTC", "1 BTC"},
		{"$100 in BTC", "0.001 BTC"},
		{"50 francs in CHF", "50 CHF"},

		// Functions and constants.
		{"cbrt 27", "3"},
		{"root(3, 27)", "3"},
		{"abs(-5 km)", "5 km"},
		{"ln(e)", "1"},
		{"log(100)", "2"},
		{"log(2, 8)", "3"},
		{"log2(8)", "3"},
		{"exp(0)", "1"},
		{"fact(5)", "120"},
		{"factorial(4)", "24"},
		{"round(3.14159, 2)", "3.14"},
		{"round 2.5", "3"},
		{"ceil 2.1", "3"},
		{"floor 2.9", "2"},
		{"trunc -2.9", "-2"},
		{"cos(0)", "1"},
		{"tan(45 deg)", "1"},
		{"atan(1) in deg", "45°"},
		{"sinh(0)", "0"},
		{"max(1, 5, 3)", "5"},
		{"min(5 m, 300 cm)", "3 m"},
		{"gcd(12, 18)", "6"},
		{"lcm(4, 6)", "12"},
		{"5 min", "5 min"},
		{"tau", "6.28318531"},
		{"phi", "1.61803399"},
		{"sqrt(9 m^2)", "3 m"},
		{"sqrt(-1)", errRow},

		// Dates, times and zones.
		{"today", "Sun, Dec 6, 2026"},
		{"tomorrow", "Mon, Dec 7, 2026"},
		{"yesterday", "Sat, Dec 5, 2026"},
		{"now", "Sun, Dec 6, 2026 at 3:04 PM"},
		{"time", "3:04 PM"},
		{"today + 3 days", "Wed, Dec 9, 2026"},
		{"today + 1 month", "Wed, Jan 6, 2027"},
		{"now + 2 hours", "Sun, Dec 6, 2026 at 5:04 PM"},
		{"3pm + 30 min", "3:30 PM"},
		{"2026-12-25 - today", "19 d"},
		{"5pm - 3:30pm", "1.5 h"},
		{"fromunix(1700000000)", "Tue, Nov 14, 2023 at 5:13 PM"},
		{"now in unix", "1,796,587,440"},
		{"3pm PST in Berlin", "12:00 AM CET"},
		{"time in Tokyo", "5:04 AM JST"},
		{"Tokyo time", "5:04 AM JST"},
		{"New York time", "3:04 PM"},
		{"now in PST", "Sun, Dec 6, 2026 at 12:04 PM PST"},
		{"9am JST", "9:00 AM JST"},
		{"today * 2", errRow},

		// Formatting.
		{"1234567.5", "1,234,567.5"},
		{"1e20", "1e+20"},
		{"0.000000001", "1e-9"},
		{"255 in binary", "0b11111111"},
		{"8 in oct", "0o10"},
		{"255 in sci", "2.55e+2"},
		{"0xFF in dec", "255"},
		{"2.5 in hex", errRow},
		{"1/3", "0.33333333"},
		{"123456789.123", "123,456,789.1"},
	}
	for _, r := range rows {
		got := evalLines(r.in)[0]
		if r.want == errRow {
			if got.Err == nil || got.Text != "" {
				t.Errorf("%q: got Text %q Err %v, want an error", r.in, got.Text, got.Err)
			}
			continue
		}
		if got.Err != nil || got.Text != r.want {
			t.Errorf("%q: got Text %q Err %v, want %q", r.in, got.Text, got.Err, r.want)
		}
	}
}

func TestDocuments(t *testing.T) {
	docs := []struct {
		name  string
		lines []string
		want  []string
	}{
		{"variables", []string{"x = 5", "x * 2", "rate = $20/hour", "rate * 8 hours"}, []string{"5", "10", "$20/h", "$160"}},
		{"units beat variables after a number", []string{"m = 3", "5 m", "m * 2"}, []string{"3", "5 m", "6"}},
		{"prev", []string{"10", "", "prev * 2"}, []string{"10", "", "20"}},
		{"sum and avg per block", []string{"$10", "$20", "€10", "sum", "", "2", "4", "avg", "# next", "1", "total"},
			[]string{"$10", "$20", "€10", "$41", "", "2", "4", "3", "", "1", "1"}},
		{"failed assignment leaves variable unset", []string{"y = 1/0", "y"}, []string{"", ""}},
	}
	for _, d := range docs {
		res := NewEngine(testRate).EvalDocument(d.lines, testNow)
		got := make([]string, len(res))
		for i, r := range res {
			got[i] = r.Text
		}
		if !reflect.DeepEqual(got, d.want) {
			t.Errorf("%s: got %q, want %q", d.name, got, d.want)
		}
	}
}

func TestErrors(t *testing.T) {
	rows := []struct{ in, msg string }{
		{"1/0", "division by zero"},
		{"5 km in kg", "can't convert km to kg"},
		{"10 CAD in USD", "no rate for CAD"},
	}
	for _, r := range rows {
		got := evalLines(r.in)[0]
		if got.Err == nil || got.Err.Error() != r.msg || got.Text != "" {
			t.Errorf("%q: got Text %q Err %v, want error %q", r.in, got.Text, got.Err, r.msg)
		}
	}
}

func TestSpans(t *testing.T) {
	got := evalLines(`Rent: $1200 + 5% in EUR "note" // c`)[0].Spans
	want := []Span{
		{0, 5, TokLabel},
		{6, 7, TokUnit},
		{7, 11, TokNumber},
		{12, 13, TokOperator},
		{14, 15, TokNumber},
		{15, 16, TokOperator},
		{17, 19, TokKeyword},
		{20, 23, TokUnit},
		{24, 30, TokComment},
		{31, 35, TokComment},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("spans:\n got %v\nwant %v", got, want)
	}

	got = evalLines("Rent 1200 + utilities 150")[0].Spans
	want = []Span{
		{0, 4, TokText},
		{5, 9, TokNumber},
		{10, 11, TokOperator},
		{12, 21, TokText},
		{22, 25, TokNumber},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("fuzzy spans:\n got %v\nwant %v", got, want)
	}

	got = evalLines("New York time")[0].Spans
	want = []Span{{0, 3, TokUnit}, {4, 8, TokUnit}, {9, 13, TokKeyword}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("multi-word spans:\n got %v\nwant %v", got, want)
	}

	if got := evalLines("# Header")[0].Spans; !reflect.DeepEqual(got, []Span{{0, 8, TokHeader}}) {
		t.Errorf("header spans: got %v", got)
	}
}

func TestRatesUpdate(t *testing.T) {
	e := NewEngine(Rates{})
	if r := e.EvalDocument([]string{"€10 in USD"}, testNow)[0]; r.Err == nil {
		t.Fatalf("without rates: got %q, want an error", r.Text)
	}
	e.SetRates(testRate)
	if r := e.EvalDocument([]string{"€10 in USD"}, testNow)[0]; r.Text != "$11" {
		t.Fatalf("after SetRates: got %q, %v", r.Text, r.Err)
	}
}
