package calc

import (
	"reflect"
	"testing"
	"time"
)

var (
	nyc, _   = time.LoadLocation("America/New_York")
	testNow  = time.Date(2026, 12, 6, 15, 4, 0, 0, nyc)
	testRate = Rates{USDPer: map[string]float64{"EUR": 1.10, "GBP": 1.25, "JPY": 0.0067, "BTC": 100000, "CHF": 1.12, "PHP": 0.0175}}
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
		{"I paid $20 for lunch", "$20"},
		{"Rent: $1,200", "$1,200"},
		{"foo (2)", "2"},
		{"det ([1 2; 3 4])", "-2"},
		{"sqrt (16)", "4"},
		{"I walked 5 km to the store", "5 km"},

		// Information theory, combinatorics and classification metrics.
		{"entropy(9, 5)", "0.94028596"},
		{"entropy([0.5 0.5])", "1"},
		{"entropy([1 0])", "0"},
		{"entropy([1 1; 1 1])", "2"},
		{"entropy([1 1], 2)", "1.5"},
		{"entropy([-1 2])", errRow},
		{"entropy([0 0])", errRow},
		{"entropy(1 m)", errRow},
		{"entropy()", errRow},
		{"gain([9 5], [6 2], [3 3])", "0.04812703"},
		{"gain([9 5], [2 3], [4 0], [3 2])", "0.24674982"},
		{"gain([9; 5], [6 2], [3; 3])", "0.04812703"},
		{"gain([9 5], [9 5], [0 0])", "0"},
		{"gain([1 1], [1 0], [0 1])", "1"},
		{"gain([0.3 0.7], [0.1 0.2], [0.2 0.5])", "0.00161775"},
		{"gain([9 5])", errRow},
		{"gain([9 5], [6 2], [3 2])", errRow},
		{"gain([9 5], [6 2 1], [3 3])", errRow},
		{"gain([9 5], [10 2], [-1 3])", errRow},
		{"gain([0 0], [0 0])", errRow},
		{"gain([1 2; 3 4], [1 2; 3 4])", errRow},
		{"ncr(5, 2)", "10"},
		{"ncr(100, 2)", "4,950"},
		{"ncr(5, 3)", "10"},
		{"ncr(5, 0)", "1"},
		{"ncr(5, 5)", "1"},
		{"ncr(0, 0)", "1"},
		{"ncr(1e20, 1)", "1e+20"},
		{"npr(5, 2)", "20"},
		{"npr(5, 0)", "1"},
		{"npr(5, 5)", "120"},
		{"npr(0, 0)", "1"},
		{"5 NPR", "5 NPR"}, // The currency still works outside a function call.
		{"ncr(-1, 0)", errRow},
		{"ncr(5, -1)", errRow},
		{"ncr(5, 6)", errRow},
		{"ncr(5.5, 2)", errRow},
		{"npr(5, 1.5)", errRow},
		{"npr(5, 6)", errRow},
		{"ncr(5 m, 2)", errRow},
		{"ncr(2000, 1000)", errRow},
		{"npr(1000, 1000)", errRow},
		{"precision(8, 2)", "0.8"},
		{"recall(6, 4)", "0.6"},
		{"f1(0.8, 0.6)", "0.68571429"},
		{"f1(8, 2, 4)", "0.72727273"},
		{"f1(0, 1)", "0"},
		{"f1(0, 1, 1)", "0"},
		{"accuracy([8 2; 1 9])", "0.85"},
		{"accuracy([1 0 0; 0 2 0; 1 0 6])", "0.9"},
		{"precision(0, 0)", errRow},
		{"recall(0, 0)", errRow},
		{"f1(0, 0)", errRow},
		{"f1(0, 0, 0)", errRow},
		{"accuracy([0 0; 0 0])", errRow},
		{"accuracy([1 2 3])", errRow},
		{"precision(8 m, 2)", errRow},
		{"recall([6 4], 2)", errRow},
		{"f1(0.8, 6 m)", errRow},
		{"f1(8, 2, 4 m)", errRow},

		// Lexing: numbers and literals.
		{"1,000,000 + 1", "1,000,001"},
		{"max(1,000)", "1"},
		{"1_000", "1,000"},
		{".5", "0.5"},
		{"1e3", "1,000"},
		{"0xFF + 1", "0x100"},
		{"0b1010", "0b1010"},
		{"0o17", "0o17"},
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
		{"₱100 in USD", "$1.75"},
		{"$1.75 in PHP", "₱100"},
		{"100 php in usd", "$1.75"},
		{"1.75 Usd to php", "₱100"},
		{"10 cad", "10 CAD"},
		{"5 TRY", "5 TRY"},
		{"try 5 + 5", "10"},
		{"ang 5 + 5", "10"},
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
		// Plain trig arguments are degrees unless a rad line comes first.
		{"sin(30)", "0.5"},
		{"sin(180)", "0"},
		{"cos(90)", "0"},
		{"tan(90)", errRow},
		{"sin(pi rad)", "0"},
		{"sin(1e-20 rad)", "1e-20"},
		{"asin(0.5)", "30°"},
		{"acos(0) in rad", "1.57079633 rad"},
		{"atan2(1, 1)", "45°"},
		{"acosh(1)", "0"},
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

		// Scalar functions preserve matrix shape and reject units or undefined entries.
		{"sqrt([1 4; 9 16])", "[1, 2; 3, 4]"},
		{"cbrt([-8 27])", "[-2, 3]"},
		{"root([2 3], 64)", "[8, 4]"},
		{"abs([-2 3])", "[2, 3]"},
		{"ceil([1.2 -1.2])", "[2, -1]"},
		{"floor([1.2 -1.2])", "[1, -2]"},
		{"trunc([1.2 -1.2])", "[1, -1]"},
		{"round([1.234 5.678], 2)", "[1.23, 5.68]"},
		{"ln([1 e])", "[0, 1]"},
		{"log([10 100])", "[1, 2]"},
		{"log([2 4], 16)", "[4, 2]"},
		{"log2([1 8])", "[0, 3]"},
		{"exp([0 1])", "[1, 2.71828183]"},
		{"fact([0 5])", "[1, 120]"},
		{"factorial([1 4])", "[1, 24]"},
		{"sin([0 30; 90 180])", "[0, 0.5; 1, 0]"},
		{"cos([0 90])", "[1, 0]"},
		{"tan([0 45])", "[0, 1]"},
		{"sinh([0 1])", "[0, 1.17520119]"},
		{"cosh([0 1])", "[1, 1.54308063]"},
		{"tanh([0 1])", "[0, 0.76159416]"},
		{"asinh([0 1])", "[0, 0.88137359]"},
		{"acosh([1 2])", "[0, 1.3169579]"},
		{"atanh([0 0.5])", "[0, 0.54930614]"},
		{"asin([0 1])", errRow},
		{"acos([0 1])", errRow},
		{"atan([0 1])", errRow},
		{"arcsin([0 1])", errRow},
		{"arccos([0 1])", errRow},
		{"arctan([0 1])", errRow},
		{"sqrt([1 -1])", errRow},
		{"tan([0 90])", errRow},
		{"round([1 2], [1 2])", errRow},
		{"atan2([1 2], 1)", errRow},
		{"gcd([2 4])", errRow},
		{"lcm([2 4])", errRow},

		// Calls reduce entries, while bare sum/avg remain document aggregates.
		{"sum([1 2 3])", "6"},
		{"sum(2 m, 50 cm)", "2.5 m"},
		{"sum([1 2; 3 4], 5)", "15"},
		{"mean([1 2 3 4])", "2.5"},
		{"mean(2 m, 50 cm)", "1.25 m"},
		{"avg([1 2], 3)", "2"},
		{"average([1; 3])", "2"},
		{"prod([1 2 3 4])", "24"},
		{"prod(2 m, 3 m)", "6 m²"},
		{"max([1 5 3])", "5"},
		{"min([4 2], 3)", "2"},
		{"max(2 m, 250 cm)", "2.5 m"},
		{"argmax([0.1 0.7 0.2])", "2"},
		{"argmax([1 5; 5 2], 5)", "2"},
		{"argmin([4; 2], 1)", "3"},
		{"argmin(2, 2, 3)", "1"},
		{"argmax(2 m, 50 cm)", errRow}, // Indices require plain numbers.
		{"softmax([1 1])", "[0.5, 0.5]"},
		{"softmax([1000; 1000])", "[0.5; 0.5]"},
		{"softmax(1, 2, 3)", "[0.09003057, 0.24472847, 0.66524096]"},
		{"softmax([1 2; 1 2])", "[0.13447071, 0.36552929; 0.13447071, 0.36552929]"},
		{"softmax([1 2], 3)", errRow},
		{"softmax(1 m)", errRow},
		{"sum()", errRow},
		{"mean()", errRow},
		{"prod()", errRow},
		{"argmax()", errRow},
		{"softmax()", errRow},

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
		{"now in unix", "1796587440"},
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

		// Base literals keep their base through arithmetic; the left operand's base wins.
		{"0xFF + 0x10", "0x10F"},
		{"2 * 0xFF", "0x1FE"},
		{"0x10 / 4", "0x4"},
		{"0x10 / 3", "5.33333333"},
		{"0b1010 + 0xF", "0b11001"},
		{"0xF0 | 0x0F", "0xFF"},
		{"0xFF in dec + 1", "256"},
		{"$5 * 0x10", "$80"},
		{"0x10 + $5", "$21"},
		{"#ff8800 / 2", "#7FC400"},

		// Colors are 24-bit numbers shown as #RRGGBB.
		{"#ff8800", "#FF8800"},
		{"#F80", "#FF8800"},
		{"#f00 + #00f", "#FF00FF"},
		{"#ff8800 in dec", "16,746,496"},
		{"#ff8800 in hex", "0xFF8800"},
		{"16746496 in color", "#FF8800"},
		{"0xff8800 as colour", "#FF8800"},
		{"#ffffff + 1", "0x1000000"},
		{"1.5 in color", errRow},
		{"2^24 in color", errRow},
		{"#ff88", ""},
		{"#ff8800ff", ""},
		{"# ff8800", ""},

		// A converted value is the left operand of a following operator; a line that fails
		// as written gives no result instead of dropping a unit or conversion word.
		{"100 EUR in USD * 2", "$220"},
		{"5 km in m + 1", "5,001 m"},
		{"10 km in m / 2", "5,000 m"},
		{"255 in hex + 1", "0x100"},
		{"1 h in min + 30 min", "90 min"},
		{"3pm PST in Berlin + 1 hour", "1:00 AM CET"},
		{"I won $5", "$5"},
		{"5 km in m 3", ""},
		{"what is 5 + 5", "10"},
		{"I spent $5 on lunch", "$5"},

		// Unit symbols in another case match when only one unit folds to them.
		{"5 KM in miles", "3.10685596 mi"},
		{"10 KG in lb", "22.04622622 lb"},
		{"100 MPH in km/h", "160.9344 km/h"},
		{"6 FT in cm", "182.88 cm"},
		{"70 f in c", "21.11111111 °C"},
		{"5 Miles in KM", "8.04672 km"},
		{"1 gb in mb", ""},
		{"5 M", "5,000,000"},

		// A displayed value that overflows is an error, not a panic.
		{"1e307 as %", errRow},
		{"1.7e308 as a % of 1", errRow},

		// Signed amount after a currency symbol.
		{"$-5", "-$5"},
		{"€-20 + €5", "-€15"},

		// A function call after a unit and * or /.
		{"10 km / min(2, 5)", "5 km"},
		{"5 m * min(2, 3)", "10 m"},

		// Integers below 1e15 print exactly; money rounds to cents.
		{"2^40", "1,099,511,627,776"},
		{"$12,345,678,901.23", "$12,345,678,901.23"},
		{"12345678901234 + 1", "12,345,678,901,235"},

		// ISO codes are currencies even without a rate.
		{"100 SEK", "100 SEK"},
		{"100 SEK in USD", errRow},
		{"100 NOK in SEK", errRow},

		// Base formats fall back to decimal for a value that is not a whole int64.
		{"(255 in hex) / 2", "127.5"},
		{"(255 in hex) * 1e30", "2.55e+32"},
		{"(now in unix) / 86400", "20,793.83611"},
		{"(now in unix) * 1e12", "1.79658744e+21"},

		// The local zone shows no suffix, whatever its name.
		{"Toronto time", "3:04 PM"},

		// Integer conversions are range-checked.
		{"today + 1e20 days", errRow},
		{"fromunix(1e30)", errRow},
		{"fromunix(-1e30)", errRow},
		{"1 << 63", errRow},
		{"2 m ^ 1000", errRow},

		// in % is a percent conversion.
		{"3/4 in %", "75%"},
		{"5 in %", "500%"},

		// Adding a temperature adds a difference.
		{"20 °C + 5 K", "25 °C"},
		{"20 °C + 5 °F", "22.77777778 °C"},

		// Month arithmetic clamps to the month's end; nonexistent dates are rejected.
		{"2024-01-31 + 1 month", "Thu, Feb 29, 2024"},
		{"2024-03-31 - 1 month", "Thu, Feb 29, 2024"},
		{"2024-02-30", errRow},
		{"Jan 31 + 1 month", "Sat, Feb 28, 2026"},
		{"jan 31 2024 + 1 month", "Thu, Feb 29, 2024"},
		{"January 31, 2024 + 1 month", "Thu, Feb 29, 2024"},
		{"Dec 25 - today", "19 d"},
		{"Feb 29 2023", errRow},
		{"Feb 30", errRow},
		{"255 in oct", "0o377"},

		// Compound units reduce.
		{"60 mph * 2 h", "120 mi"},
		{"120 mi / 60 mph", "2 h"},
		{"1 ha / 100 m", "100 m"},
		{"1 acre / 10 m", "1,327.7088 ft"},
		{"1 kWh / 2 h", "0.5 kW"},

		// Overflowing literals are errors.
		{"0xFFFFFFFFFFFFFFFFF", errRow},
		{"5 + 0xFFFFFFFFFFFFFFFFF", errRow},
		{"1e400", errRow},

		// Comma grouping inside parentheses that are not a function call.
		{"(1,000 + 500) * 2", "3,000"},
		{"sqrt(1,000,000)", errRow},

		// Matrix literals: , and ; separate; a space separates at the top level of [ ].
		{"[1, 2, 3; 4, 5, 6]", "[1, 2, 3; 4, 5, 6]"},
		{"[1 2; 3 4]", "[1, 2; 3, 4]"},
		{"[1 -2]", "[1, -2]"},
		{"[3 -4]", "[3, -4]"},
		{"[1 - 2]", "[-1]"},
		{"[3-4]", "[-1]"},
		{"[1 2+3]", "[1, 5]"},
		{"[-1 -2]", "[-1, -2]"},
		{"[2 pi]", "[2, 3.14159265]"},
		{"[2pi 3]", "[6.28318531, 3]"},
		{"[(1 -2) 3]", "[-1, 3]"},
		{"[max(1, 2) 3]", "[2, 3]"},
		{"[cos(60), -sin(30); sin(30), cos(60)]", "[0.5, -0.5; 0.5, 0.5]"},
		{"[50% 1]", "[0.5, 1]"},
		{"[[1 2]; [3 4]]", "[1, 2; 3, 4]"},
		{"[10 % 3]", "[1]"},
		{"[[1; 2], [3; 4]]", "[1, 3; 2, 4]"},
		{"[1e-20 1]", "[0, 1]"},
		{"[1 2; 3]", errRow},
		{"[[1 2], [3; 4]]", errRow},
		{"[]", errRow},
		{"[1 m, 2]", errRow},
		{"[today 1]", errRow},

		// Inside [ ] a comma always separates; outside, 1,000 groups digits.
		{"[1,000]", "[1, 0]"},
		{"1,000 + 5", "1,005"},
		{"[(1,000) 2]", "[1,000, 2]"},

		// Matrix operators.
		{"[1 2] + [3 4]", "[4, 6]"},
		{"[1 2] - 1", "[0, 1]"},
		{"10 - [1 2]", "[9, 8]"},
		{"-[1 2]", "[-1, -2]"},
		{"2 * [1 2]", "[2, 4]"},
		{"[1 2 3] * 50%", "[0.5, 1, 1.5]"},
		{"[1, 2; 3, 4] * [1; 1]", "[3; 7]"},
		{"[1 2] * [3; 4]", "[11]"},
		{"[1,2]*[3,4]", errRow},
		{"[1 2] + [1 2 3]", errRow},
		{"[2 4] / 2", "[1, 2]"},
		{"[1 2] / 0", errRow},
		{"[1, 2; 3, 4] / [1, 2; 3, 4]", "[1, 0; 0, 1]"},
		{"1 / [2, 0; 0, 4]", "[0.5, 0; 0, 0.25]"},
		{"[2, 1; 1, 3] \\ [3; 5]", "[0.8; 1.4]"},
		{"[1, 2; 3, 4] .* [1, 2; 3, 4]", "[1, 4; 9, 16]"},
		{"[1 2] ./ [2 4]", "[0.5, 0.5]"},
		{"[1 2] ./ [1 0]", errRow},
		{"[1 2] .^ 2", "[1, 4]"},
		{"2 .^ [1 2]", "[2, 4]"},
		{"6 .* 7", "42"},
		{"[1, 2; 3, 4]^2", "[7, 10; 15, 22]"},
		{"[1, 2; 3, 4]^-1", "[-2, 1; 1.5, -0.5]"},
		{"[1, 2; 3, 4]^0", "[1, 0; 0, 1]"},
		{"[1, 2; 3, 4]²", "[7, 10; 15, 22]"},
		{"[1, 2; 3, 4]^0.5", errRow},
		{"[1 2]^2", errRow},
		{"2^[1 2]", errRow},
		{"[1 2 3]'", "[1; 2; 3]"},
		{"[1, 2; 3, 4]'", "[1, 3; 2, 4]"},
		{"[1, 2; 3, 4]^T", "[1, 3; 2, 4]"},
		{"5'", "5 ft"},
		{"[1 2] in hex", errRow},
		{"[1 2] in km", errRow},
		{"[1 2] as %", errRow},
		{"[1 2] mod 2", errRow},
		{"5 % [1 2]", errRow},
		{"20% of [1 2]", errRow},
		{"[1 2]!", errRow},

		// Matrix functions.
		{"det([1,2;3,4])", "-2"},
		{"det([1,2;2,4])", "0"},
		{"det([1,2,3;4,5,6;7,8,9])", "0"},
		{"det([2,0,0;0,3,0;0,0,4])", "24"},
		{"det([1 2 3])", errRow},
		{"inv([2,0;0,4])", "[0.5, 0; 0, 0.25]"},
		{"inv([1,2;2,4])", errRow},
		{"inv([1,2,3;4,5,6;7,8,10])", "[-0.66666667, -1.33333333, 1; -0.66666667, 3.66666667, -2; 1, -2, 1]"},
		{"rref([1,2,3;4,5,6])", "[1, 0, -1; 0, 1, 2]"},
		{"rref([1,2;2,4])", "[1, 2; 0, 0]"},
		{"rank([1,2;2,4])", "1"},
		{"rank([1,2;3,4])", "2"},
		{"rank(zeros(2))", "0"},
		{"trace([1,2;3,4])", "5"},
		{"tr([1,2;3,4])", "5"},
		{"trace([1 2])", errRow},
		{"transpose([1 2])", "[1; 2]"},
		{"solve([2,1;1,3],[3;5])", "[0.8; 1.4]"},
		{"solve([1,2;2,4],[3;5])", errRow},
		{"solve([2,1;1,3],[3;5;7])", errRow},
		{"eye(2)", "[1, 0; 0, 1]"},
		{"identity(3)", "[1, 0, 0; 0, 1, 0; 0, 0, 1]"},
		{"zeros(2, 3)", "[0, 0, 0; 0, 0, 0]"},
		{"ones(2)", "[1, 1; 1, 1]"},
		{"ones(1, 3)", "[1, 1, 1]"},
		{"zeros(0)", errRow},
		{"zeros(1.5)", errRow},
		{"ones(1000, 1000)", errRow},
		{"diag([1 2 3])", "[1, 0, 0; 0, 2, 0; 0, 0, 3]"},
		{"diag([1,2;3,4])", "[1; 4]"},
		{"dot([1 2 3], [4 5 6])", "32"},
		{"dot([1 2], [1 2 3])", errRow},
		{"cross([1,0,0],[0,1,0])", "[0, 0, 1]"},
		{"cross([1 2], [3 4])", errRow},
		{"norm([3 4])", "5"},
		{"norm([1, 2; 3, 4])", "5.47722558"},
		{"eig([2,1;1,2])", "[3; 1]"},
		{"eig([4,1;2,3])", "[5; 2]"},
		{"eig([2,0,0;1,3,0;4,5,6])", "[6; 3; 2]"},
		{"eig([1,2,3;4,5,6;7,8,10])", "[16.70749332; 0.19824686; -0.90574018]"},
		{"eig([2,1;-1,0])", "[1; 1]"},
		{"eig([0,-1;1,0])", errRow},
		{"eig([1 2 3])", errRow},
		{"size([1 2 3])", "[1, 3]"},
		{"rows([1; 2])", "2"},
		{"cols([1 2])", "2"},
		{"det(5)", "5"},
		{"det(5 m)", errRow},
		{"2det([1,2;3,4])", "-4"},

		// Matrix function names are prose unless a call's ( follows.
		{"I have 3 ones", "3"},
		{"eye", ""},
		{"3 eye", "3"},
		{"rank 5", "5"},

		// Derivatives at a point; trig inside reads radians.
		{"ddx(x^3, 2)", "12"},
		{"d2dx(x^3, 2)", "12"},
		{"ddx(sin(x), 0)", "1"},
		{"ddx(cos(x), 0)", "0"},
		{"d2dx(cos(x), 0)", "-1"},
		{"ddx(e^x, 0)", "1"},
		{"ddx(ln(x), 1)", "1"},
		{"ddx(sqrt(x), 4)", "0.25"},
		{"ddx(t^2, t, 3)", "6"},
		{"d2dx(t^3, t, 1)", "6"},
		{"ddx(asin(x), 0)", "1"},
		{"ddx(5 m * x, 1)", "5 m"},
		{"ddx(x^2, 3) + 1", "7"},
		{"ddx(ddx(x^3, x, x), 2)", "12"},
		{"the slope is ddx(x^2, 3)", "6"},
		{"ddx(x^2, 1 m)", errRow},
		{"ddx(x^2, today)", errRow},
		{"ddx([x 1], 1)", errRow},
		{"ddx(y^2, 1)", errRow},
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
		{"a is a variable", []string{"a = 5", "b = a + 1"}, []string{"5", "6"}},
		{"sum and avg skip sum lines", []string{"rent = 1200", "food = 300", "sum", "avg"}, []string{"1,200", "300", "1,500", "750"}},
		{"sum twice", []string{"1", "2", "sum", "sum"}, []string{"1", "2", "3", "3"}},
		{"angle mode", []string{"sin(90)", "rad", "sin(pi/2)", "asin(1)", "cos(90°)", "degrees", "asin(1)"},
			[]string{"1", "", "1", "1.57079633 rad", "0", "", "90°"}},
		{"user functions", []string{"f(x) = x^2 + 3x", "f(2)", "ddx(f(x), 2)", "d2dx(f(x), 2)"}, []string{"", "10", "7", "2"}},
		{"two parameters", []string{"g(a, b) = a*b + 1", "g(2, 3)", "g(1,000)"}, []string{"", "7", "1"}},
		{"parameters shadow variables", []string{"x = 10", "f(x) = x + 1", "f(2)", "x"}, []string{"10", "", "3", "10"}},
		{"the bound variable shadows x", []string{"x = 10", "ddx(x^2, 3)", "x"}, []string{"10", "6", "10"}},
		{"redefinition applies below", []string{"f(x) = x", "f(2)", "f(x) = 2x", "f(2)"}, []string{"", "2", "", "4"}},
		{"functions call functions", []string{"sq(x) = x^2", "h(x) = sq(x) + 1", "h(3)"}, []string{"", "", "10"}},
		{"functions of matrices", []string{"rot(t) = [cos(t), -sin(t); sin(t), cos(t)]", "rot(90) * [1; 0]", "tr2(A) = trace(A)", "tr2([1,2;3,4])"},
			[]string{"", "[0; 1]", "", "5"}},
		{"vector sigmoid", []string{"sig(z) = 1 ./ (1 + exp(-z))", "sig([-1 0 1])"},
			[]string{"", "[0.26894142, 0.5, 0.73105858]"}},
		{"a call after a number", []string{"f(x) = x^2", "2 f(3)", "5 f"}, []string{"", "18", "5 °F"}},
		{"calculus reads radians in any mode", []string{"ddx(sin(x), 0)", "sin(30)", "rad", "ddx(sin(x), 0)"}, []string{"1", "0.5", "", "1"}},
		{"user functions called from calculus read radians", []string{"s(x) = sin(x)", "s(90)", "ddx(s(x), 0)"}, []string{"", "1", "1"}},
		{"matrix variables", []string{"A = [1,2;3,4]", "A'", "A^T", "A * [1; 1]", "det(A)", "A^2", "[A, [5;6]]", "[A; 0 0]"},
			[]string{"[1, 2; 3, 4]", "[1, 3; 2, 4]", "[1, 3; 2, 4]", "[3; 7]", "-2", "[7, 10; 15, 22]", "[1, 2, 5; 3, 4, 6]", "[1, 2; 3, 4; 0, 0]"}},
		{"T as a variable is a power", []string{"T = 2", "[1,2;3,4]^T"}, []string{"2", "[7, 10; 15, 22]"}},
		{"matrix prev, sum and avg", []string{"[1 2]", "prev * 2", "sum", "avg"}, []string{"[1, 2]", "[2, 4]", "[3, 6]", "[1.5, 3]"}},
		{"sum of a matrix and a number", []string{"[1 2]", "5", "sum"}, []string{"[1, 2]", "5", ""}},
		{"sum of different shapes", []string{"[1 2]", "[1 2 3]", "sum"}, []string{"[1, 2]", "[1, 2, 3]", ""}},
		{"call-only names stay variables", []string{"rows = 3", "rows * 2", "rows([1;2;3])"}, []string{"3", "6", "3"}},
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
		{"mean2([1 2])", "unknown function mean2"},
		{"gain([9 5], [6 2], [3 2])", "the children's counts don't add up to the parent's"},
		{"precision(0, 0)", "undefined"},
		{"recall(0, 0)", "undefined"},
		{"f1(0, 0)", "undefined"},
		{"f1(0, 0, 0)", "undefined"},
		{"accuracy([0 0; 0 0])", "undefined"},
		{"foo(3) + 2", "unknown function foo"},
		{"value = foo(3)", "unknown function foo"},
		{"5 km in kg", "can't convert km to kg"},
		{"10 CAD in USD", "no rate for CAD"},
		{"100 SEK in USD", "no rate for SEK"},
		{"total = 100 + 50", "total is reserved"},
		{"sqrt = 2", "sqrt is reserved"},
		{"1e307 as %", "number too large"},
		{"0xFFFFFFFFFFFFFFFFF", "number too large"},
		{"2024-02-30", "2024-02-30 is not a date"},
		{"1 << 63", "result out of range"},
		{"fromunix(1e30)", "date out of range"},
		{"2^24 in color", "a color is a whole number from #000000 to #FFFFFF"},
		{"inv([1,2;2,4])", "matrix is singular"},
		{"solve([1,2;2,4], [1; 2])", "matrix is singular"},
		{"[1,2,3;4,5,6] * [1,2,3;4,5,6]", "can't multiply 2×3 by 2×3"},
		{"[1 2; 3]", "dimensions don't match"},
		{"[1 2] + [1 2 3]", "dimensions don't match"},
		{"[]", "empty matrix"},
		{"[1 m, 2]", "matrix entries must be plain numbers"},
		{"[1 2] * 5 m", "matrix entries must be plain numbers"},
		{"eig([0,-1;1,0])", "complex eigenvalues"},
		{"det([1 2 3])", "matrix must be square"},
		{"[1 2] in hex", "can't do that with a matrix"},
		{"det(x) = x", "det is reserved"},
		{"sum(x) = x", "sum is reserved"},
		{"ddx(x) = x", "ddx is reserved"},
	}
	for _, r := range rows {
		got := evalLines(r.in)[0]
		if got.Err == nil || got.Err.Error() != r.msg || got.Text != "" {
			t.Errorf("%q: got Text %q Err %v, want error %q", r.in, got.Text, got.Err, r.msg)
		}
	}
}

func TestFunctionErrors(t *testing.T) {
	docs := []struct {
		lines []string
		msg   string // the last line's error
	}{
		{[]string{"f(x) = f(x)", "f(1)"}, "too much recursion"},
		{[]string{"h(x) = h(x) + h(x)", "h(1)"}, "too much recursion"},
		{[]string{"g(a, b) = a*b", "g(2)"}, "wrong number of arguments to g"},
		{[]string{"A = [1, 2]", "[A, 1; 2]"}, "dimensions don't match"},
	}
	for _, d := range docs {
		res := evalLines(d.lines...)
		got := res[len(res)-1]
		if got.Err == nil || got.Err.Error() != d.msg {
			t.Errorf("%q: got Text %q Err %v, want error %q", d.lines, got.Text, got.Err, d.msg)
		}
	}
}

// A matrix of 2+ rows draws as an aligned grid; a row vector or number has no Rows.
func TestMatrixRows(t *testing.T) {
	rows := []struct {
		in   string
		want []string
	}{
		{"[1 2; 3 -4]", []string{"⎡1   2⎤", "⎣3  -4⎦"}},
		{"inv([2,0;0,4])", []string{"⎡0.5     0⎤", "⎣  0  0.25⎦"}},
		{"[1.5, -2, 3; -4, 5.25, -6; 7, 8, -9.125]", []string{"⎡1.5    -2       3⎤", "⎢ -4  5.25      -6⎥", "⎣  7     8  -9.125⎦"}},
		{"[1000 1; 2 3]", []string{"⎡1,000  1⎤", "⎣    2  3⎦"}},
		{"eig([2,1;1,2])", []string{"⎡3⎤", "⎣1⎦"}},
		{"[1 2 3]", nil},
		{"[5]", nil},
		{"5", nil},
	}
	for _, r := range rows {
		got := evalLines(r.in)[0]
		if got.Err != nil || !reflect.DeepEqual(got.Rows, r.want) {
			t.Errorf("%q: got Rows %q Err %v, want %q", r.in, got.Rows, got.Err, r.want)
		}
	}
	if got := evalLines("[1.5, -2, 3; -4, 5.25, -6; 7, 8, -9.125]")[0].Text; got != "[1.5, -2, 3; -4, 5.25, -6; 7, 8, -9.125]" {
		t.Errorf("one-line Text: got %q", got)
	}
}

// Options change how a document evaluates and prints, and leave the base formats alone.
func TestOptions(t *testing.T) {
	def := DefaultOptions()
	with := func(f func(*Options)) Options { o := def; f(&o); return o }
	dec := func(n int) Options { return with(func(o *Options) { o.Decimals = n }) }
	noGroup := with(func(o *Options) { o.Thousands = false })
	rad := with(func(o *Options) { o.Radians = true })
	rows := []struct {
		opts  Options
		lines []string
		want  string // the last line's result
	}{
		{dec(2), []string{"1/3"}, "0.33"},
		{dec(2), []string{"4"}, "4.00"},
		{dec(0), []string{"2/3"}, "1"},
		{dec(2), []string{"-0.001"}, "0.00"},
		{dec(2), []string{"5 km in miles"}, "3.11 mi"},
		{dec(2), []string{"50 as a % of 300"}, "16.67%"},
		{dec(2), []string{"1234567.891"}, "1,234,567.89"},
		{dec(2), []string{"[1 2; 3 4] / 3"}, "[0.33, 0.67; 1.00, 1.33]"},
		{def, []string{"$5"}, "$5"},
		{dec(2), []string{"$5"}, "$5.00"},
		{dec(0), []string{"$1,234.56"}, "$1,235"},
		{dec(4), []string{"€20 in USD"}, "$22.0000"},
		{dec(2), []string{"0.123456789 BTC"}, "0.12 BTC"},
		{dec(2), []string{"255 in hex"}, "0xFF"},
		{dec(2), []string{"1e20"}, "1e+20"},
		{dec(2), []string{"#ff8800"}, "#FF8800"},
		{noGroup, []string{"1234567"}, "1234567"},
		{noGroup, []string{"$1234567.5"}, "$1234567.50"},
		{noGroup, []string{"[1000 1]"}, "[1000, 1]"},
		{noGroup, []string{"0xFFFFFF in dec"}, "16777215"},
		{def, []string{"sin(pi/2)"}, "0.02741213"},
		{rad, []string{"sin(pi/2)"}, "1"},
		{rad, []string{"asin(1)"}, "1.57079633 rad"},
		{rad, []string{"deg", "sin(90)"}, "1"},
		{def, []string{"rad", "sin(pi/2)"}, "1"},
	}
	for _, r := range rows {
		e := NewEngine(testRate)
		e.SetOptions(r.opts)
		res := e.EvalDocument(r.lines, testNow)
		if got := res[len(res)-1]; got.Err != nil || got.Text != r.want {
			t.Errorf("%+v %q: got %q (err %v), want %q", r.opts, r.lines, got.Text, got.Err, r.want)
		}
	}
	e := NewEngine(testRate)
	e.SetOptions(dec(1))
	if got := e.EvalDocument([]string{"[1 2; 3 4] / 3"}, testNow)[0].Rows; !reflect.DeepEqual(got, []string{"⎡0.3  0.7⎤", "⎣1.0  1.3⎦"}) {
		t.Errorf("grid with 1 decimal: got %q", got)
	}
}

// Color marks the results a swatch shows, and only those.
func TestColorResults(t *testing.T) {
	res := evalLines("#f80", "c = #ff0000", "c + #00f", "0xff8800", "#ffffff + 1", "#ff8800 in dec", "#ff0000 km")
	want := []string{"#FF8800", "#FF0000", "#FF00FF", "", "", "", ""}
	for i, r := range res {
		if r.Color != want[i] {
			t.Errorf("line %d: Color %q (Text %q), want %q", i, r.Color, r.Text, want[i])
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

	got = evalLines("[1, 2; 3 4]'")[0].Spans
	want = []Span{
		{0, 1, TokOperator}, {1, 2, TokNumber}, {2, 3, TokOperator}, {4, 5, TokNumber}, {5, 6, TokOperator},
		{7, 8, TokNumber}, {9, 10, TokNumber}, {10, 11, TokOperator}, {11, 12, TokOperator},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("matrix spans:\n got %v\nwant %v", got, want)
	}

	got = evalLines("f(x) = x^2 + 3x")[0].Spans
	want = []Span{
		{0, 1, TokFunction}, {1, 2, TokOperator}, {2, 3, TokVariable}, {3, 4, TokOperator}, {5, 6, TokOperator},
		{7, 8, TokVariable}, {8, 9, TokOperator}, {9, 10, TokNumber}, {11, 12, TokOperator}, {13, 14, TokNumber}, {14, 15, TokVariable},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("definition spans:\n got %v\nwant %v", got, want)
	}

	got = evalLines("ddx(x^2, 3)")[0].Spans
	want = []Span{
		{0, 3, TokFunction}, {3, 4, TokOperator}, {4, 5, TokVariable}, {5, 6, TokOperator}, {6, 7, TokNumber},
		{7, 8, TokOperator}, {9, 10, TokNumber}, {10, 11, TokOperator},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("derivative spans:\n got %v\nwant %v", got, want)
	}

	got = evalLines("I have 3 ones")[0].Spans
	want = []Span{{0, 1, TokText}, {2, 6, TokText}, {7, 8, TokNumber}, {9, 13, TokText}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("prose function name spans:\n got %v\nwant %v", got, want)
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
