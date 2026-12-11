// Package calc evaluates Numi-style calculator documents line by line.
package calc

import "time"

// Rates prices each currency in US dollars: USDPer["EUR"] = 1.08 means 1 EUR = 1.08 USD.
// USD itself is implicit (1). A currency missing from USDPer cannot be converted.
type Rates struct {
	USDPer  map[string]float64
	Updated time.Time
}

// TokenKind classifies a span of a line for syntax highlighting.
type TokenKind int

const (
	TokNumber   TokenKind = iota // 12, 0xFF, 1e3, 3pm, 2024-01-31
	TokUnit                      // km, $, EUR, °C, Berlin (timezone / city)
	TokOperator                  // + - * / ^ ( ) % ! = & | << >>, and word operators: plus, times, of, mod, xor
	TokKeyword                   // in, to, as, what, is, prev, sum, total, avg, now, today, hex, ...
	TokFunction                  // sqrt, round, fromunix, ...
	TokVariable                  // user-assigned names
	TokConstant                  // pi, e
	TokComment                   // // trailing comment, "quoted text"
	TokHeader                    // whole line starting with #
	TokLabel                     // "Rent:" prefix
	TokText                      // words ignored by fuzzy parsing
)

// Span marks runes [Start, End) of a line as Kind. Spans are sorted and non-overlapping;
// whitespace and unclassified runes have no span.
type Span struct {
	Start, End int
	Kind       TokenKind
}

// LineResult is the outcome of one document line.
type LineResult struct {
	Text  string   // formatted result; "" when the line yields no value (blank, header, comment, plain text, error)
	Rows  []string // a matrix result with 2+ rows drawn as an aligned grid (⎡1  2⎤ / ⎣3  4⎦); Text keeps the one-line form [1, 2; 3, 4]
	Color string   // the result as #RRGGBB when it is a color (#F80, 0xFF8800 in color), for a swatch; else ""
	Err   error    // set when the line parsed as an expression but evaluation failed (e.g. division by zero, unknown rate)
	Spans []Span
}

// Options set how documents evaluate and how results print.
type Options struct {
	Radians   bool // plain trig arguments are radians until a deg line; else degrees until a rad line
	Decimals  int  // -1 keeps each result's own precision; 0 or more rounds numbers, quantities and money to exactly that many places
	Thousands bool // group the integer digits of results as 1,234,567
}

// DefaultOptions are degrees, auto decimals and thousands separators.
func DefaultOptions() Options { return Options{Decimals: -1, Thousands: true} }

// Engine evaluates documents. It is not safe for concurrent use.
type Engine struct {
	rates Rates
	opts  Options
}

// NewEngine returns an engine using r for currency conversion and DefaultOptions.
func NewEngine(r Rates) *Engine { return &Engine{rates: r, opts: DefaultOptions()} }

// SetOptions replaces the options used by later evaluations.
func (e *Engine) SetOptions(o Options) { e.opts = o }

// SetRates replaces the currency rates used by later evaluations.
func (e *Engine) SetRates(r Rates) { e.rates = r }

// EvalDocument evaluates every line in order; variables, prev, sum and avg flow top to bottom.
// now is the current instant; now.Location() is the user's local zone. len(result) == len(lines).
func (e *Engine) EvalDocument(lines []string, now time.Time) []LineResult {
	return evalDocument(e.rates, e.opts, lines, now)
}
