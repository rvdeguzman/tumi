package calc

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"time"
	"unicode"
)

// env is the state that flows down a document: variables, user functions, prev, the sum/avg
// block and the angle mode.
type env struct {
	now   time.Time
	rates Rates
	vars  map[string]Value
	funcs map[string]*userFn
	money map[string]*BaseUnit // one unit per currency code, created on first use

	prev    Value
	hasPrev bool
	block   []Value // values since the last blank line or header

	aggregate bool // the parse reads sum or avg, so its result stays out of the block

	angle *BaseUnit // unit of plain trig arguments and inverse trig results; a deg or rad line switches it
	opts  Options

	calculus int // nesting of ddx/d2dx evaluations, which read trig arguments in radians
	depth    int // nesting of user function and derivative evaluations
}

func evalDocument(r Rates, o Options, lines []string, now time.Time) []LineResult {
	angle := units.sym["°"]
	if o.Radians {
		angle = units.sym["rad"]
	}
	e := &env{now: now, rates: r, vars: map[string]Value{}, funcs: map[string]*userFn{}, money: map[string]*BaseUnit{}, angle: angle, opts: o}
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
	if rs[from] == '#' && lexColor(rs, from) == nil {
		e.block = nil
		return LineResult{Spans: []Span{{from, trimmedEnd(rs), TokHeader}}}
	}
	var spans []Span
	if end, ok := labelEnd(rs, from); ok {
		spans = append(spans, Span{from, end, TokLabel})
		from = end
	}
	toks, comments := e.lex(rs, from)
	var v Value
	var ok bool
	var err error
	if mode, isMode := angleMode(toks); isMode {
		e.angle = units.sym[mode]
		toks[0].hl = TokKeyword
	} else {
		v, ok, err = e.statement(toks)
	}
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
	if err == nil {
		err = displayable(v)
	}
	if err != nil {
		res.Err = err
		return res
	}
	res.Text = e.opts.value(v, e.now.Location())
	res.Color, _ = colorHex(v)
	if v.Kind == KindMatrix {
		res.Rows = matrixGrid(v.Mat, e.opts)
	}
	e.prev, e.hasPrev = v, true
	if !e.aggregate {
		e.block = append(e.block, v)
	}
	return res
}

// angleMode reports whether toks is a lone angle mode word such as rad or degrees.
func angleMode(toks []*token) (string, bool) {
	if len(toks) != 1 || toks[0].kind != tWord {
		return "", false
	}
	mode, ok := angleModes[toks[0].low]
	return mode, ok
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

// statement evaluates "name = expr", "name(params) = body" or a bare expression. Assigning a
// reserved word (a keyword or function name such as total or sqrt) is an error rather than
// prose. A function definition has no result.
func (e *env) statement(toks []*token) (Value, bool, error) {
	if params, body, ok := definition(toks); ok {
		err := e.define(toks, params, body)
		return Value{}, err != nil, err
	}
	if len(toks) >= 2 && isOp(toks[1], "=") && toks[0].kind == tWord && identRe.MatchString(toks[0].text) {
		name := toks[0]
		_, isKeyword := keywords[name.low]
		_, isFn := functions[name.low]
		_, callOnly := callOnlyFunctions[name.low]
		if isKeyword || isFn && !callOnly {
			for _, t := range toks {
				t.hl = e.guess(t)
			}
			return Value{}, true, fmt.Errorf("%s is reserved", name.text)
		}
		name.hl, toks[1].hl = TokVariable, TokOperator
		v, ok, err := e.fuzzy(toks[2:])
		if ok && err == nil {
			e.vars[name.text] = v
		}
		return v, ok, err
	}
	return e.fuzzy(toks)
}

// fuzzy parses toks strictly; failing that it drops unknown words, then drops prose (see
// prose) nearest each parse failure until the rest parses or nothing droppable is left.
func (e *env) fuzzy(toks []*token) (Value, bool, error) {
	cur := toks
	v, ok, at, err := e.try(cur)
	if !ok {
		// An unknown word written as a call, foo(2), is a typo or missing function rather than
		// prose; with a space, foo (2), it stays prose.
		for i, t := range toks {
			if t.kind == tWord && t.call && t.end == toks[i+1].start && e.guess(t) == TokText {
				return Value{}, true, fmt.Errorf("unknown function %s", t.text)
			}
		}
		cur = slices.DeleteFunc(slices.Clone(toks), func(t *token) bool { return e.guess(t) == TokText })
		for len(cur) > 0 {
			if v, ok, at, err = e.try(cur); ok {
				break
			}
			i, j, found := e.prose(cur, at)
			if !found {
				break
			}
			cur = slices.Delete(slices.Clone(cur), i, j)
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

// prose picks the tokens [i, j) of cur that the second fuzzy pass drops after a parse failed
// at index at: the filler or word operator nearest before the failure, else a conversion word
// with nothing after it (5 km to [the store]), else a run of bare unit words in front of the
// failing operand (I won $5). Numbers, units, currencies, zones and a conversion word with a
// target are never dropped, so a line that fails as written yields no result rather than a
// different calculation.
func (e *env) prose(cur []*token, at int) (int, int, bool) {
	for i := min(at, len(cur)-1); i >= 0; i-- {
		if t := cur[i]; t.kind == tWord && (fillers[t.low] || keywords[t.low] == TokOperator) {
			return i, i + 1, true
		}
	}
	if last := cur[len(cur)-1]; last.kind == tWord && convWords[last.low] {
		return len(cur) - 1, len(cur), true
	}
	if at > 0 && at < len(cur) && !slices.ContainsFunc(cur[:at], func(t *token) bool { return e.guess(t) != TokUnit }) {
		return 0, at, true
	}
	return 0, 0, false
}

func (e *env) try(toks []*token) (Value, bool, int, error) {
	e.aggregate = false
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
	if t.bound || e.isVar(t.text) {
		return TokVariable
	}
	if e.isFn(t) {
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
	if u, ok := units.fold[t.low]; ok && u == nil {
		return TokUnit // an ambiguous symbol (gb: GB or Gb) is a unit word, just not a usable one
	}
	if _, ok := lookupZone(t); ok {
		return TokUnit
	}
	if _, ok := scaleOf(t); ok {
		return TokUnit
	}
	return TokText
}

// isFn reports whether t names a function where it stands: a built-in, or a derivative or user
// function followed by (.
func (e *env) isFn(t *token) bool {
	if _, ok := builtin(t); ok {
		return true
	}
	return t.kind == tWord && t.call && (derivatives[t.low] > 0 || e.funcs[t.text] != nil)
}

func (e *env) isVar(name string) bool {
	_, ok := e.vars[name]
	return ok
}

// lookupUnit resolves a unit or currency word. Symbols match by case first (m metre, M
// million); a symbol written in another case (KM, Kg) matches when only one unit folds to it.
func (e *env) lookupUnit(t *token) (Unit, bool) {
	if u, ok := units.exact[t.text]; ok {
		return u, true
	}
	if u, ok := units.lower[t.low]; ok {
		return u, true
	}
	if b := e.currency(t); b != nil {
		return Unit{{b, 1}}, true
	}
	if _, isScale := scaleExact[t.text]; isScale {
		return nil, false
	}
	u := units.fold[t.low]
	return u, u != nil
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
	e.aggregate = true
	v, _, err := e.blockTotal()
	return v, err
}

func (e *env) avg() (Value, error) {
	e.aggregate = true
	v, n, err := e.blockTotal()
	if err != nil || n == 0 {
		return v, err
	}
	if v.Kind == KindMatrix {
		return matrixValue(v.Mat.apply(func(x float64) float64 { return x / float64(n) })), nil
	}
	v.Num /= float64(n)
	return v, nil
}

// blockTotal adds the numbers, or the same-shape matrices, of the current block.
func (e *env) blockTotal() (Value, int, error) {
	var acc Value
	n := 0
	for _, v := range e.block {
		if v.Kind == KindTime {
			continue
		}
		if n == 0 {
			acc = v
		} else {
			if (acc.Kind == KindMatrix) != (v.Kind == KindMatrix) {
				return Value{}, 0, errors.New("can't add a matrix and a number")
			}
			var err error
			if acc, err = add(acc, v, 1); err != nil {
				return Value{}, 0, err
			}
		}
		n++
	}
	return acc, n, nil
}

// displayable rejects a result that would print as NaN or infinity.
func displayable(v Value) error {
	switch v.Kind {
	case KindNumber:
		if v.Percent {
			return finite(v.Num * 100) // what Options.value prints
		}
		return finite(v.Num)
	case KindMatrix:
		for _, x := range v.Mat.Data {
			if err := finite(x); err != nil {
				return err
			}
		}
	}
	return nil
}

func finite(x float64) error {
	switch {
	case math.IsNaN(x):
		return errors.New("not a number")
	case math.IsInf(x, 0):
		return errTooLarge
	}
	return nil
}
