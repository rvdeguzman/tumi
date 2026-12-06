package calc

import "math"

// keywords maps every reserved word (lowercase) to its highlight. Assigning a reserved word
// is an error, and fuzzy parsing may drop a filler or word operator when it is out of place.
var keywords = map[string]TokenKind{
	// conversion
	"in": TokKeyword, "into": TokKeyword, "to": TokKeyword, "as": TokKeyword,
	// formats and targets
	"hex": TokKeyword, "binary": TokKeyword, "bin": TokKeyword, "octal": TokKeyword, "oct": TokKeyword,
	"sci": TokKeyword, "scientific": TokKeyword, "dec": TokKeyword, "decimal": TokKeyword,
	"color": TokKeyword, "colour": TokKeyword,
	"unix": TokKeyword, "timestamp": TokKeyword,
	// references
	"prev": TokKeyword, "sum": TokKeyword, "total": TokKeyword, "avg": TokKeyword, "average": TokKeyword,
	"now": TokKeyword, "today": TokKeyword, "tomorrow": TokKeyword, "yesterday": TokKeyword, "time": TokKeyword,
	// percent phrasing fillers ("a" in "as a % of" is matched there, not reserved)
	"what": TokKeyword, "is": TokKeyword,
	// word operators
	"plus": TokOperator, "and": TokOperator, "with": TokOperator, "minus": TokOperator, "without": TokOperator,
	"times": TokOperator, "multiplied by": TokOperator, "mul": TokOperator, "divided by": TokOperator,
	"divide by": TokOperator, "mod": TokOperator, "per": TokOperator, "xor": TokOperator,
	"of": TokOperator, "on": TokOperator, "off": TokOperator,
}

// convWords start a conversion (besides the -> and → operators).
var convWords = map[string]bool{"in": true, "into": true, "to": true, "as": true}

// fillers are the keywords besides the word operators that fuzzy parsing may drop.
var fillers = map[string]bool{"what": true, "is": true}

// angleModes are the words that, alone on a line, set how later lines read plain trig
// arguments and show inverse trig results; the value is the angle unit's symbol.
var angleModes = map[string]string{
	"deg": "°", "degree": "°", "degrees": "°",
	"rad": "rad", "rads": "rad", "radian": "rad", "radians": "rad",
}

// addWords are the additive word operators and their sign.
var addWords = map[string]float64{"plus": 1, "and": 1, "with": 1, "minus": -1, "without": -1}

// mulWords are the multiplicative word operators, mapped to the symbol they mean.
var mulWords = map[string]string{
	"times": "*", "multiplied by": "*", "mul": "*",
	"divided by": "/", "divide by": "/", "per": "/",
	"mod": "%",
}

// formatWords are conversion targets that change only how a number is shown.
var formatWords = map[string]NumFormat{
	"hex": FmtHex, "binary": FmtBin, "bin": FmtBin, "octal": FmtOct, "oct": FmtOct,
	"sci": FmtSci, "scientific": FmtSci, "dec": FmtDec, "decimal": FmtDec,
	"color": FmtColor, "colour": FmtColor,
}

// percentWords: p% of X = X·p, p% on X = X·(1+p), p% off X = X·(1−p).
var percentWords = map[string]func(p float64) float64{
	"of":  func(p float64) float64 { return p },
	"on":  func(p float64) float64 { return 1 + p },
	"off": func(p float64) float64 { return 1 - p },
}

// opPhrases are multi-word operators the lexer merges into one token.
var opPhrases = []string{"multiplied by", "divided by", "divide by"}

// Scale suffixes: exact spellings are case-sensitive (k vs K kelvin, M vs m metre).
var (
	scaleExact = map[string]float64{"k": 1e3, "M": 1e6, "bn": 1e9}
	scaleNames = map[string]float64{"thousand": 1e3, "million": 1e6, "billion": 1e9, "trillion": 1e12}
)

// constants are matched exactly.
var constants = map[string]float64{
	"pi": math.Pi, "π": math.Pi,
	"e":   math.E,
	"tau": 2 * math.Pi, "τ": 2 * math.Pi,
	"phi": math.Phi, "φ": math.Phi,
}
