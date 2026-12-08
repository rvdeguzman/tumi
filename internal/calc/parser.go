package calc

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// parseError aborts a parse; pos is the index of the offending token (len(toks) at end).
type parseError struct{ pos int }

// parser is a recursive-descent parser that evaluates as it goes. Grammar errors unwind
// with a parseError panic; evaluation errors are kept in err (first wins) and parsing
// continues, so the caller can tell "not an expression" from "expression that failed".
type parser struct {
	env  *env
	toks []*token
	pos  int
	err  error

	spaceSep bool // directly inside [ ], where a space also separates entries: [1 -2]
}

func (p *parser) run() (v Value, ok bool, failPos int) {
	defer func() {
		if r := recover(); r != nil {
			pe, isParse := r.(parseError)
			if !isParse {
				panic(r)
			}
			ok, failPos = false, pe.pos
		}
	}()
	if len(p.toks) == 0 {
		p.fail()
	}
	v = p.conv()
	if p.pos < len(p.toks) {
		p.fail()
	}
	return v, true, 0
}

func (p *parser) fail() { panic(parseError{p.pos}) }

func (p *parser) peekAt(k int) *token {
	if i := p.pos + k; i < len(p.toks) {
		return p.toks[i]
	}
	return eof
}

func (p *parser) peek() *token { return p.peekAt(0) }

// take consumes the next token and records how to highlight it.
func (p *parser) take(hl TokenKind) *token {
	t := p.peek()
	if t == eof {
		p.fail()
	}
	t.hl = hl
	p.pos++
	return t
}

func (p *parser) expect(op string) {
	if !isOp(p.peek(), op) {
		p.fail()
	}
	p.take(TokOperator)
}

// check records an evaluation error and returns v.
func (p *parser) check(v Value, err error) Value {
	if err != nil && p.err == nil {
		p.err = err
	}
	return v
}

// conv: expr { (in|into|to|as|->) target [operator operand …] }. A converted value is the left
// operand of a following binary operator: 100 EUR in USD * 2 is $220.
func (p *parser) conv() Value {
	v := p.bitor()
	for {
		t := p.peek()
		if !(t.kind == tWord && convWords[t.low]) && !isOp(t, "->") {
			return v
		}
		p.take(TokKeyword)
		if word, ok := p.asPercentPhrase(t); ok {
			v = p.check(asPercent(word, v, p.bitor()))
			continue
		}
		v = p.bitorFrom(p.bitandFrom(p.shiftFrom(p.additiveFrom(p.termFrom(p.target(v))))))
	}
}

// asPercentPhrase matches the "a % of" / "% on" … tail of "X as a % of Y" after the
// conversion word conv. Only there is "a" a filler; elsewhere it is an ordinary name.
func (p *parser) asPercentPhrase(conv *token) (string, bool) {
	if conv.low != "as" {
		return "", false
	}
	k := 0
	if isWord(p.peekAt(k), "a") {
		k++
	}
	w := p.peekAt(k + 1)
	if !isOp(p.peekAt(k), "%") || w.kind != tWord || percentWords[w.low] == nil {
		return "", false
	}
	if k == 1 {
		p.take(TokKeyword)
	}
	p.take(TokOperator)
	p.take(TokOperator)
	return w.low, true
}

// target parses a conversion target and converts v to it. A matrix converts to nothing; the
// target is still parsed so the line reads as a failed conversion.
func (p *parser) target(v Value) Value {
	if v.Kind == KindMatrix {
		p.check(Value{}, errMatrixOp)
	}
	t := p.peek()
	if isOp(t, "%") {
		p.take(TokOperator)
		if v.Kind == KindTime {
			return p.check(Value{}, errTimeOp)
		}
		v.Percent = true
		return v
	}
	if t.kind != tWord {
		p.fail()
	}
	if f, ok := formatWords[t.low]; ok {
		p.take(TokKeyword)
		return p.check(withFormat(v, f))
	}
	if t.low == "unix" || t.low == "timestamp" {
		p.take(TokKeyword)
		return p.check(toUnix(v))
	}
	if v.Kind == KindTime {
		if loc, ok := lookupZone(t); ok {
			p.take(TokUnit)
			return p.check(inZone(v, loc))
		}
	}
	if u, ok := p.unitExpr(); ok {
		return p.check(convertTo(v, u))
	}
	if loc, ok := lookupZone(t); ok {
		p.take(TokUnit)
		return p.check(inZone(v, loc))
	}
	p.fail()
	return v
}

// bitor: bitand { (| | xor) bitand }
func (p *parser) bitor() Value { return p.bitorFrom(p.bitand()) }

func (p *parser) bitorFrom(v Value) Value {
	for t := p.peek(); isOp(t, "|") || isWord(t, "xor"); t = p.peek() {
		p.take(TokOperator)
		op := t.text
		if t.kind == tWord {
			op = "xor"
		}
		v = p.check(bitwise(op, v, p.bitand()))
	}
	return v
}

// bitand: shift { & shift }
func (p *parser) bitand() Value { return p.bitandFrom(p.shift()) }

func (p *parser) bitandFrom(v Value) Value {
	for isOp(p.peek(), "&") {
		p.take(TokOperator)
		v = p.check(bitwise("&", v, p.shift()))
	}
	return v
}

// shift: additive { (<< | >>) additive }
func (p *parser) shift() Value { return p.shiftFrom(p.additive()) }

func (p *parser) shiftFrom(v Value) Value {
	for t := p.peek(); isOp(t, "<<") || isOp(t, ">>"); t = p.peek() {
		p.take(TokOperator)
		v = p.check(bitwise(t.text, v, p.additive()))
	}
	return v
}

func addSign(t *token) float64 {
	switch {
	case isOp(t, "+"):
		return 1
	case isOp(t, "-"):
		return -1
	case t.kind == tWord:
		return addWords[t.low]
	}
	return 0
}

// additive: term { (+ | - | plus | and | with | minus | without) term }
func (p *parser) additive() Value { return p.additiveFrom(p.term()) }

func (p *parser) additiveFrom(v Value) Value {
	for sign := addSign(p.peek()); sign != 0 && !p.signedEntry(); sign = addSign(p.peek()) {
		p.take(TokOperator)
		v = p.check(add(v, p.term(), sign))
	}
	return v
}

// spaced reports whether whitespace separates the next token from the previous one.
func (p *parser) spaced() bool { return p.pos > 0 && p.toks[p.pos-1].end < p.peek().start }

// signedEntry reports whether the next token is a sign that starts a new matrix entry rather
// than subtracting: a space before it and none after, as in [1 -2].
func (p *parser) signedEntry() bool {
	t := p.peek()
	return p.spaceSep && t.kind == tOp && p.spaced() && p.peekAt(1).start == t.end
}

func mulOp(t *token) string {
	switch {
	case isOp(t, "*"), isOp(t, "/"), isOp(t, "%"), isOp(t, ".*"), isOp(t, "./"), isOp(t, `\`):
		return t.text
	case t.kind == tWord:
		return mulWords[t.low]
	}
	return ""
}

// term: unary { (* | / | mod | % | .* | ./ | \ | times | …) unary | p% (of|on|off) [what is] unary | implicit }
func (p *parser) term() Value { return p.termFrom(p.unary()) }

func (p *parser) termFrom(v Value) Value {
	for {
		t := p.peek()
		if v.Percent && t.kind == tWord && percentWords[t.low] != nil {
			p.take(TokOperator)
			what := isWord(p.peek(), "what") && isWord(p.peekAt(1), "is")
			if what {
				p.take(TokKeyword)
				p.take(TokKeyword)
			}
			v = p.check(percentOf(t.low, v, p.unary(), what))
			continue
		}
		switch mulOp(t) {
		case "*":
			p.take(TokOperator)
			v = p.check(mul(v, p.unary()))
		case "/":
			p.take(TokOperator)
			v = p.check(div(v, p.unary()))
		case "%":
			p.take(TokOperator)
			v = p.check(mod(v, p.unary()))
		case ".*", "./":
			p.take(TokOperator)
			v = p.check(elementwise(t.text, v, p.unary()))
		case `\`:
			p.take(TokOperator)
			v = p.check(leftDiv(v, p.unary()))
		default:
			if !p.implicitMul() {
				return v
			}
			v = p.check(mul(v, p.power()))
		}
	}
}

// implicitMul: a number or ) directly followed by (, a constant, a variable or a function;
// between matrix entries, a space separates instead: [2 pi] has two entries.
func (p *parser) implicitMul() bool {
	if p.pos == 0 || p.spaceSep && p.spaced() {
		return false
	}
	prev, t := p.toks[p.pos-1], p.peek()
	if prev.kind != tNum && !isOp(prev, ")") {
		return false
	}
	if isOp(t, "(") {
		return true
	}
	if t.kind != tWord {
		return false
	}
	_, isConst := constants[t.text]
	return isConst || p.env.isVar(t.text) || p.env.isFn(t)
}

// unary: (- | + | ~) unary | power
func (p *parser) unary() Value {
	t := p.peek()
	switch {
	case isOp(t, "-"):
		p.take(TokOperator)
		return p.check(negate(p.unary()))
	case isOp(t, "+"):
		p.take(TokOperator)
		return p.unary()
	case isOp(t, "~"):
		p.take(TokOperator)
		return p.check(bitNot(p.unary()))
	}
	return p.power()
}

// power: postfix [ (^ | ** | .^) unary | ^T ], right-associative and tighter than unary minus.
// A^T transposes a matrix unless T is a variable.
func (p *parser) power() Value {
	v := p.postfix()
	t := p.peek()
	switch {
	case (isOp(t, "^") || isOp(t, "**")) && v.Kind == KindMatrix && p.peekAt(1).text == "T" && p.peekAt(1).kind == tWord && !p.env.isVar("T"):
		p.take(TokOperator)
		p.take(TokOperator)
		return matrixValue(v.Mat.transpose())
	case isOp(t, "^") || isOp(t, "**"):
		p.take(TokOperator)
		return p.check(power(v, p.unary()))
	case isOp(t, ".^"):
		p.take(TokOperator)
		return p.check(elementwise(".^", v, p.unary()))
	}
	return v
}

// postfix: primary { ! | % | ² | ³ | ' | zone | scale | unit }; ' right after a matrix
// transposes it.
func (p *parser) postfix() Value {
	v := p.primary()
	for {
		t := p.peek()
		switch {
		case isOp(t, "!"):
			p.take(TokOperator)
			v = p.check(factorial(v))
		case isOp(t, "%") && (!p.operandAt(1) || p.spaceSep && !p.spaced() && p.peekAt(1).start > t.end): // [50% 1]
			p.take(TokOperator)
			switch v.Kind {
			case KindTime:
				v = p.check(Value{}, errTimeOp)
			case KindMatrix:
				v = p.check(Value{}, errMatrixOp)
			}
			v.Percent = true
			v.Num /= 100
		case isOp(t, "²"), isOp(t, "³"):
			p.take(TokOperator)
			v = p.check(power(v, number(map[string]float64{"²": 2, "³": 3}[t.text])))
		case v.Kind == KindMatrix && isWord(t, "'") && !p.spaced():
			p.take(TokOperator)
			v = matrixValue(v.Mat.transpose())
		case v.Kind == KindTime && v.TimeKind == Clock && t.kind == tWord:
			loc, ok := lookupZone(t)
			if !ok {
				return v
			}
			p.take(TokUnit)
			v = atZone(v, loc)
		case v.Kind == KindNumber && len(v.Unit) == 0 && !v.Percent && t.kind == tWord:
			if f, ok := scaleOf(t); ok {
				p.take(TokUnit)
				v.Num *= f
				continue
			}
			if p.env.isFn(t) && isOp(p.peekAt(1), "(") {
				return v
			}
			u, ok := p.unitExpr()
			if !ok {
				return v
			}
			v.Unit = u
		default:
			return v
		}
	}
}

func scaleOf(t *token) (float64, bool) {
	if f, ok := scaleExact[t.text]; ok {
		return f, true
	}
	f, ok := scaleNames[t.low]
	return f, ok
}

// operandAt reports whether the token k ahead can start an operand, which makes a
// preceding % the modulo operator rather than a percent sign.
func (p *parser) operandAt(k int) bool {
	t := p.peekAt(k)
	switch t.kind {
	case tNum, tClock, tDate:
		return true
	case tOp:
		return t.text == "(" || t.text == "["
	case tWord:
		_, isConst := constants[t.text]
		_, isMoney := currencyExact[t.text]
		return isConst || p.env.isFn(t) || p.env.isVar(t.text) || isMoney && len([]rune(t.text)) == 1
	}
	return false
}

// unitExpr: unitTerm { (/ | per | *) unitTerm }, e.g. km/h, m/s^2, $ per hour.
func (p *parser) unitExpr() (Unit, bool) {
	u, ok := p.unitTerm()
	if !ok {
		return nil, false
	}
	return p.unitTail(u), true
}

func (p *parser) unitTail(u Unit) Unit {
	for {
		t := p.peek()
		sign := 0
		switch {
		case isOp(t, "/"), isWord(t, "per"):
			sign = -1
		case isOp(t, "*"):
			sign = 1
		default:
			return u
		}
		save := p.pos
		p.pos++
		// after a slash, a variable, a function call or a currency-prefixed amount ($1 / €1)
		// is an operand
		next := p.peek()
		if next.kind == tWord && (p.env.isVar(next.text) || p.env.isFn(next) && isOp(p.peekAt(1), "(") || p.env.currency(next) != nil && p.peekAt(1).kind == tNum) {
			p.pos = save
			return u
		}
		w, ok := p.unitTerm()
		if !ok {
			p.pos = save
			return u
		}
		t.hl = TokOperator
		u = u.times(w, sign)
	}
}

// unitTerm: unit word [ ² | ³ | (^|**) [-] integer ]
func (p *parser) unitTerm() (Unit, bool) {
	t := p.peek()
	if t.kind != tWord || t.low == "in" && !p.inchAt(p.pos) {
		return nil, false
	}
	u, ok := p.env.lookupUnit(t)
	if !ok {
		return nil, false
	}
	p.take(TokUnit)
	switch next := p.peek(); {
	case isOp(next, "²"):
		p.take(TokOperator)
		return u.pow(2), true
	case isOp(next, "³"):
		p.take(TokOperator)
		return u.pow(3), true
	case isOp(next, "^") || isOp(next, "**"):
		k, neg := 1, 1.0
		if isOp(p.peekAt(1), "-") {
			k, neg = 2, -1
		}
		if e := p.peekAt(k); e.kind == tNum && e.num == math.Trunc(e.num) && math.Abs(e.num) <= maxUnitPow {
			for range k + 1 {
				p.take(TokOperator)
			}
			e.hl = TokNumber
			return u.pow(int(neg * e.num)), true
		}
	}
	return u, true
}

// inchAt decides whether "in" at index i is the inch unit: only when nothing follows, an
// operator follows, or another conversion word follows (3 in in cm).
func (p *parser) inchAt(i int) bool {
	if i+1 >= len(p.toks) {
		return true
	}
	t := p.toks[i+1]
	switch t.kind {
	case tOp:
		return t.text != "(" && t.text != "%" // 5 in % is a percent conversion
	case tWord:
		return convWords[t.low] || keywords[t.low] == TokOperator
	}
	return false
}

// primary: number | time | ( expr ) | [ matrix ] | word
func (p *parser) primary() Value {
	t := p.peek()
	now := p.env.now
	switch t.kind {
	case tNum:
		p.take(TokNumber)
		if t.err != nil {
			return p.check(Value{}, t.err)
		}
		return Value{Num: t.num, Format: t.format}
	case tClock:
		p.take(TokNumber)
		return clockToday(now, t.ymd[0], t.ymd[1], t.ymd[2])
	case tDate:
		p.take(TokNumber)
		if t.err != nil {
			return p.check(Value{}, t.err)
		}
		y := t.ymd[0]
		if y == 0 {
			y = now.Year()
		}
		d := time.Date(y, time.Month(t.ymd[1]), t.ymd[2], 0, 0, 0, 0, now.Location())
		if d.Day() != t.ymd[2] {
			return p.check(Value{}, fmt.Errorf("%s %d is not a date in %d", time.Month(t.ymd[1]), t.ymd[2], y))
		}
		return timeValue(d, Date)
	case tOp:
		switch t.text {
		case "(":
			p.take(TokOperator)
			spaceSep := p.spaceSep
			p.spaceSep = false
			v := p.conv()
			p.expect(")")
			p.spaceSep = spaceSep
			return v
		case "[":
			return p.matrix()
		}
	case tWord:
		return p.word()
	}
	p.fail()
	return Value{}
}

// matrix: [ entry { (, | space) entry } { ; entry { (, | space) entry } } ]. Entries are
// expressions; a matrix entry concatenates: [A, b] side by side, [A; 0 0] stacked.
func (p *parser) matrix() Value {
	p.take(TokOperator)
	if isOp(p.peek(), "]") {
		p.take(TokOperator)
		return p.check(Value{}, errEmpty)
	}
	spaceSep := p.spaceSep
	p.spaceSep = true
	var rows [][]Value
	var row []Value
	for {
		row = append(row, p.conv())
		switch t := p.peek(); {
		case isOp(t, ","):
			p.take(TokOperator)
		case isOp(t, ";"):
			p.take(TokOperator)
			rows, row = append(rows, row), nil
		case isOp(t, "]"):
			p.take(TokOperator)
			p.spaceSep = spaceSep
			return p.check(concat(append(rows, row)))
		case !p.spaced():
			p.fail()
		}
	}
}

// concat joins each row's entries side by side, then stacks the rows.
func concat(rows [][]Value) (Value, error) {
	stack := make([]Matrix, len(rows))
	for i, row := range rows {
		parts := make([]Matrix, len(row))
		for j, v := range row {
			m, err := asMatrix(v)
			if err != nil {
				return Value{}, err
			}
			parts[j] = m
		}
		m, err := hcat(parts)
		if err != nil {
			return Value{}, err
		}
		stack[i] = m
	}
	m, err := vcat(stack)
	return matrixValue(m), err
}

// refs are the keywords that evaluate to a value on their own.
var refs = map[string]func(e *env) (Value, error){
	"prev":      func(e *env) (Value, error) { return e.previous() },
	"sum":       func(e *env) (Value, error) { return e.sum() },
	"total":     func(e *env) (Value, error) { return e.sum() },
	"avg":       func(e *env) (Value, error) { return e.avg() },
	"average":   func(e *env) (Value, error) { return e.avg() },
	"now":       func(e *env) (Value, error) { return timeValue(e.now, DateTime), nil },
	"today":     func(e *env) (Value, error) { return dayOf(e.now, 0), nil },
	"tomorrow":  func(e *env) (Value, error) { return dayOf(e.now, 1), nil },
	"yesterday": func(e *env) (Value, error) { return dayOf(e.now, -1), nil },
	"time":      func(e *env) (Value, error) { return timeValue(e.now, Clock), nil },
}

// word resolves a word in operand position. Order matters: currency prefix, function call,
// variable, constant, reference keyword, "<zone> time", then a bare unit (1 of it).
func (p *parser) word() Value {
	t := p.peek()
	e := p.env
	if fn, ok := builtin(t); ok {
		_, isUnit := e.lookupUnit(t)
		if !isUnit || isOp(p.peekAt(1), "(") {
			p.take(TokFunction)
			return p.call(t.low, fn)
		}
	}
	if cur := e.currency(t); cur != nil {
		// $5, $(2+3), and a signed amount after the symbol: $-5
		k, sign := 1, 1.0
		if s := p.peekAt(1); isOp(s, "-") || isOp(s, "+") {
			k = 2
			if s.text == "-" {
				sign = -1
			}
		}
		if next := p.peekAt(k); next.kind == tNum || isOp(next, "(") {
			p.take(TokUnit)
			if k == 2 {
				p.take(TokOperator)
			}
			v := p.primary()
			v.Num *= sign
			for {
				f, ok := scaleOf(p.peek())
				if !ok {
					break
				}
				p.take(TokUnit)
				v.Num *= f
			}
			switch v.Kind {
			case KindTime:
				return p.check(Value{}, errTimeOp)
			case KindMatrix:
				return p.check(Value{}, errMatrixOp)
			}
			if len(v.Unit) > 0 {
				return p.check(convertTo(v, Unit{{cur, 1}}))
			}
			v.Unit = p.unitTail(Unit{{cur, 1}})
			return v
		}
	}
	if order := derivatives[t.low]; order > 0 && isOp(p.peekAt(1), "(") {
		p.take(TokFunction)
		return p.derivative(order)
	}
	if f, ok := e.funcs[t.text]; ok && isOp(p.peekAt(1), "(") {
		p.take(TokFunction)
		args := p.args()
		if p.err != nil {
			return Value{} // the line already failed; skipping keeps failed recursion linear
		}
		return p.check(e.callUser(t.text, f, args))
	}
	if v, ok := e.vars[t.text]; ok {
		p.take(TokVariable)
		return v
	}
	if c, ok := constants[t.text]; ok {
		p.take(TokConstant)
		return number(c)
	}
	if ref, ok := refs[t.low]; ok {
		p.take(TokKeyword)
		return p.check(ref(e))
	}
	if loc, ok := lookupZone(t); ok && isWord(p.peekAt(1), "time") {
		p.take(TokUnit)
		p.take(TokKeyword)
		return timeValue(e.now.In(loc), Clock)
	}
	if u, ok := p.unitExpr(); ok {
		return quantity(1, u)
	}
	p.fail()
	return Value{}
}

// call parses f(a, b, …) or the prefix form f x (sqrt 16).
func (p *parser) call(name string, fn function) Value {
	var args []Value
	if isOp(p.peek(), "(") {
		args = p.args()
	} else {
		args = []Value{p.unary()}
	}
	return p.check(fn.apply(p.env, name, args))
}

// args parses a call's parenthesized, comma-separated arguments.
func (p *parser) args() []Value {
	p.expect("(")
	spaceSep := p.spaceSep
	p.spaceSep = false
	var args []Value
	if !isOp(p.peek(), ")") {
		args = append(args, p.conv())
		for isOp(p.peek(), ",") {
			p.take(TokOperator)
			args = append(args, p.conv())
		}
	}
	p.expect(")")
	p.spaceSep = spaceSep
	return args
}

// derivative parses the rest of ddx(expr, [var,] a) or d2dx(…) after the name. expr is not
// evaluated here: its tokens are re-evaluated with var (x unless named) bound near a.
func (p *parser) derivative(order int) Value {
	p.expect("(")
	end := argEnd(p.toks, p.pos)
	if end == p.pos || end == len(p.toks) || !isOp(p.toks[end], ",") {
		p.pos = end
		p.fail()
	}
	body := p.toks[p.pos:end]
	p.pos = end
	p.take(TokOperator)
	name := "x"
	if t := p.peek(); t.kind == tWord && identRe.MatchString(t.text) && isOp(p.peekAt(1), ",") {
		p.take(TokVariable)
		p.take(TokOperator)
		name = t.text
	}
	spaceSep := p.spaceSep
	p.spaceSep = false
	at := p.conv()
	p.expect(")")
	p.spaceSep = spaceSep
	if p.err != nil {
		return Value{}
	}
	a, err := plainArg(at)
	if err != nil {
		return p.check(Value{}, errors.New("the point of a derivative must be a plain number"))
	}
	return p.check(p.env.derivative(body, name, a, order))
}
