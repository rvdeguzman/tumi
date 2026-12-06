package calc

import (
	"errors"
	"math"
	"regexp"
	"slices"
	"time"
	"unicode"
)

// env is the state that flows down a document: variables, prev and the sum/avg block.
type env struct {
	now   time.Time
	rates Rates
	vars  map[string]Value
	money map[string]*BaseUnit // one unit per currency code, created on first use

	prev    Value
	hasPrev bool
	block   []Value // values since the last blank line or header
}

func evalDocument(r Rates, lines []string, now time.Time) []LineResult {
	e := &env{now: now, rates: r, vars: map[string]Value{}, money: map[string]*BaseUnit{}}
	out := make([]LineResult, len(lines))
	for i, l := range lines {
		out[i] = e.line(l)
	}
	return out
}

func (e *env) line(s string) LineResult {
	rs := []rune(s)
	from := 0
	for from < len(rs) && unicode.IsSpace(rs[from]) {
		from++
	}
	if from == len(rs) {
		e.block = nil
		return LineResult{}
	}
	if rs[from] == '#' {
		e.block = nil
		return LineResult{Spans: []Span{{from, trimmedEnd(rs), TokHeader}}}
	}
	var spans []Span
	if end, ok := labelEnd(rs, from); ok {
		spans = append(spans, Span{from, end, TokLabel})
		from = end
	}
	toks, comments := lex(rs, from)
	v, ok, err := e.statement(toks)
	spans = append(spans, comments...)
	for _, t := range toks {
		if t.parts == nil {
			spans = append(spans, Span{t.start, t.end, t.hl})
			continue
		}
		for _, r := range t.parts {
			spans = append(spans, Span{r[0], r[1], t.hl})
		}
	}
	slices.SortFunc(spans, func(a, b Span) int { return a.Start - b.Start })
	res := LineResult{Spans: spans}
	if !ok {
		return res
	}
	if err == nil && v.Kind == KindNumber {
		if math.IsNaN(v.Num) {
			err = errors.New("not a number")
		} else if math.IsInf(v.Num, 0) {
			err = errors.New("number too large")
		}
	}
	if err != nil {
		res.Err = err
		return res
	}
	res.Text = formatValue(v, e.now.Location())
	e.prev, e.hasPrev = v, true
	e.block = append(e.block, v)
	return res
}

// labelEnd finds a leading "text:" label: text starts with a letter and the colon is not
// between digits (12:30 is a time). It returns the index after the colon.
func labelEnd(rs []rune, from int) (int, bool) {
	if !unicode.IsLetter(rs[from]) {
		return 0, false
	}
	for j := from; j < len(rs); j++ {
		switch rs[j] {
		case '"':
			return 0, false
		case '/':
			if j+1 < len(rs) && rs[j+1] == '/' {
				return 0, false
			}
		case ':':
			if j > 0 && isDigit(rs[j-1]) && j+1 < len(rs) && isDigit(rs[j+1]) {
				return 0, false
			}
			return j + 1, true
		}
	}
	return 0, false
}

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// statement evaluates "name = expr" or a bare expression.
func (e *env) statement(toks []*token) (Value, bool, error) {
	if len(toks) >= 2 && isOp(toks[1], "=") && e.assignable(toks[0]) {
		toks[0].hl, toks[1].hl = TokVariable, TokOperator
		v, ok, err := e.fuzzy(toks[2:])
		if ok && err == nil {
			e.vars[toks[0].text] = v
		}
		return v, ok, err
	}
	return e.fuzzy(toks)
}

func (e *env) assignable(t *token) bool {
	_, isKeyword := keywords[t.low]
	_, isFn := functions[t.low]
	return t.kind == tWord && identRe.MatchString(t.text) && !isKeyword && !isFn
}

// fuzzy parses toks strictly; failing that it drops unknown words, then drops the word
// nearest before each parse failure until the rest parses or nothing droppable is left.
func (e *env) fuzzy(toks []*token) (Value, bool, error) {
	cur := toks
	v, ok, at, err := e.try(cur)
	if !ok {
		cur = slices.DeleteFunc(slices.Clone(toks), func(t *token) bool { return e.guess(t) == TokText })
		for len(cur) > 0 {
			if v, ok, at, err = e.try(cur); ok {
				break
			}
			i := min(at, len(cur)-1)
			for i >= 0 && cur[i].kind != tWord {
				i--
			}
			if i < 0 {
				break
			}
			cur = slices.Delete(slices.Clone(cur), i, i+1)
		}
	}
	// A line that is only a unit word ("km", "$", "in") names a unit but computes nothing.
	if ok && !slices.ContainsFunc(cur, func(t *token) bool { return t.hl != TokUnit }) {
		ok = false
	}
	if !ok {
		for _, t := range toks {
			t.hl = e.guess(t)
		}
		return Value{}, false, nil
	}
	for _, t := range toks {
		if !slices.Contains(cur, t) {
			t.hl = TokText
		}
	}
	return v, true, err
}

func (e *env) try(toks []*token) (Value, bool, int, error) {
	for _, t := range toks {
		t.hl = e.guess(t)
	}
	p := &parser{env: e, toks: toks}
	v, ok, at := p.run()
	return v, ok, at, p.err
}

// guess classifies a token without context: highlighting for unparsed lines, and the
// "unknown word" test of fuzzy parsing.
func (e *env) guess(t *token) TokenKind {
	switch t.kind {
	case tNum, tClock, tDate:
		return TokNumber
	case tOp:
		return TokOperator
	}
	if e.isVar(t.text) {
		return TokVariable
	}
	if _, ok := functions[t.low]; ok {
		return TokFunction
	}
	if _, ok := constants[t.text]; ok {
		return TokConstant
	}
	if k, ok := keywords[t.low]; ok {
		return k
	}
	if _, ok := e.lookupUnit(t); ok {
		return TokUnit
	}
	if _, ok := lookupZone(t); ok {
		return TokUnit
	}
	if _, ok := scaleOf(t); ok {
		return TokUnit
	}
	return TokText
}

func (e *env) isVar(name string) bool {
	_, ok := e.vars[name]
	return ok
}

// lookupUnit resolves a unit or currency word.
func (e *env) lookupUnit(t *token) (Unit, bool) {
	if u, ok := units.exact[t.text]; ok {
		return u, true
	}
	if b := e.currency(t); b != nil {
		return Unit{{b, 1}}, true
	}
	u, ok := units.lower[t.low]
	return u, ok
}

// currency resolves a currency word: symbol, ISO code, or alias like "euros".
func (e *env) currency(t *token) *BaseUnit {
	if t.kind != tWord {
		return nil
	}
	code, ok := currencyExact[t.text]
	if !ok {
		code, ok = currencyNames[t.low]
	}
	if !ok {
		if _, known := e.rates.USDPer[t.text]; !known || !isUpperCode(t.text) {
			return nil
		}
		code = t.text
	}
	if b, ok := e.money[code]; ok {
		return b
	}
	b := &BaseUnit{Sym: code, Dim: dMoney, Factor: e.rates.USDPer[code], Currency: code}
	if code == "USD" {
		b.Factor = 1
	}
	e.money[code] = b
	return b
}

func isUpperCode(s string) bool {
	if len(s) < 3 || len(s) > 5 {
		return false
	}
	for _, r := range s {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

func (e *env) previous() (Value, error) {
	if !e.hasPrev {
		return Value{}, errors.New("no previous value")
	}
	return e.prev, nil
}

// sum adds the numbers of the current block in the first one's unit.
func (e *env) sum() (Value, error) {
	v, _, err := e.blockTotal()
	return v, err
}

func (e *env) avg() (Value, error) {
	v, n, err := e.blockTotal()
	if err != nil || n == 0 {
		return v, err
	}
	v.Num /= float64(n)
	return v, nil
}

func (e *env) blockTotal() (Value, int, error) {
	var acc Value
	n := 0
	for _, v := range e.block {
		if v.Kind != KindNumber {
			continue
		}
		if n == 0 {
			acc = v
		} else {
			var err error
			if acc, err = add(acc, v, 1); err != nil {
				return Value{}, 0, err
			}
		}
		n++
	}
	return acc, n, nil
}
