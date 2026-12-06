package calc

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// userFn is a function defined in the document, f(x) = x^2 + 1: its body tokens are
// re-evaluated with the parameters bound for each call.
type userFn struct {
	params []string
	body   []*token
}

// maxDepth bounds nested user function calls and derivative evaluations.
const maxDepth = 64

var errDepth = errors.New("too much recursion")

// definition matches "name(p1, p2, …) = body".
func definition(toks []*token) (params, body []*token, ok bool) {
	if len(toks) < 5 || toks[0].kind != tWord || !identRe.MatchString(toks[0].text) || !isOp(toks[1], "(") {
		return nil, nil, false
	}
	i := 2
	for {
		if i+1 >= len(toks) || toks[i].kind != tWord || !identRe.MatchString(toks[i].text) {
			return nil, nil, false
		}
		params = append(params, toks[i])
		i++
		if isOp(toks[i], ")") {
			break
		}
		if !isOp(toks[i], ",") {
			return nil, nil, false
		}
		i++
	}
	if i+2 >= len(toks) || !isOp(toks[i+1], "=") {
		return nil, nil, false
	}
	return params, toks[i+2:], true
}

// define stores the user function toks defines for the lines below; a built-in function or
// keyword name is reserved.
func (e *env) define(toks, params, body []*token) error {
	name := toks[0]
	for _, t := range toks {
		t.hl = e.guess(t)
	}
	_, isKeyword := keywords[name.low]
	_, isFn := functions[name.low]
	if isKeyword || isFn || derivatives[name.low] > 0 {
		return fmt.Errorf("%s is reserved", name.text)
	}
	f := &userFn{body: body}
	for _, p := range params {
		f.params = append(f.params, p.text)
	}
	name.hl = TokFunction
	for _, t := range toks[1:] {
		if t.kind == tWord && slices.Contains(f.params, t.text) {
			t.hl = TokVariable
		}
	}
	e.funcs[name.text] = f
	return nil
}

// callUser evaluates f's body with its parameters bound to args; they shadow variables.
func (e *env) callUser(name string, f *userFn, args []Value) (Value, error) {
	if len(args) != len(f.params) {
		return Value{}, fmt.Errorf("wrong number of arguments to %s", name)
	}
	defer e.bind(f.params, args)()
	return e.eval(f.body)
}

// bind sets variables for one evaluation and returns the function that restores them.
func (e *env) bind(names []string, vals []Value) (restore func()) {
	type saved struct {
		v   Value
		had bool
	}
	old := make([]saved, len(names))
	for i, n := range names {
		old[i].v, old[i].had = e.vars[n]
		e.vars[n] = vals[i]
	}
	return func() {
		for i := len(names) - 1; i >= 0; i-- {
			if old[i].had {
				e.vars[names[i]] = old[i].v
			} else {
				delete(e.vars, names[i])
			}
		}
	}
}

// eval evaluates stored tokens strictly, as a function body or a derivative's expression.
func (e *env) eval(toks []*token) (Value, error) {
	if e.depth >= maxDepth {
		return Value{}, errDepth
	}
	e.depth++
	defer func() { e.depth-- }()
	p := &parser{env: e, toks: toks}
	v, ok, _ := p.run()
	if !ok {
		return Value{}, errors.New("can't evaluate that expression")
	}
	return v, p.err
}

// derivative is the order-th derivative of body with respect to the variable name at a. Trig
// inside reads radians. The result takes the expression's unit.
func (e *env) derivative(body []*token, name string, a float64, order int) (Value, error) {
	e.calculus++
	defer func() { e.calculus-- }()
	defer e.bind([]string{name}, []Value{number(a)})()
	at, err := e.eval(body)
	if err != nil {
		return Value{}, err
	}
	if at.Kind != KindNumber {
		return Value{}, errors.New("only a number can be differentiated")
	}
	f := func(x float64) float64 {
		if err != nil {
			return math.NaN()
		}
		e.vars[name] = number(x)
		var v Value
		v, err = e.eval(body)
		return v.Num
	}
	d := ridders(f, a, at.Num, order)
	if err != nil {
		return Value{}, err
	}
	return quantity(d, at.Unit), nil
}

// ridders estimates the first or second derivative of f at a, where f(a) = fa, by Ridders'
// polynomial extrapolation of central differences to step 0 (Numerical Recipes dfridr). Both
// differences have errors in even powers of the step, so one tableau serves both orders.
func ridders(f func(float64) float64, a, fa float64, order int) float64 {
	const (
		ntab = 10
		con  = 1.4 // step shrink factor
		safe = 2.0 // stop once the error grows by this factor
	)
	diff := func(h float64) float64 {
		if order == 1 {
			return (f(a+h) - f(a-h)) / (2 * h)
		}
		return (f(a+h) - 2*fa + f(a-h)) / (h * h)
	}
	h := 0.1 * math.Max(1, math.Abs(a))
	var tab [ntab][ntab]float64
	tab[0][0] = diff(h)
	// A first step that leaves f's domain (ln(x) near 0) shrinks until it stays inside.
	for tries := 0; tries < 8 && (math.IsNaN(tab[0][0]) || math.IsInf(tab[0][0], 0)); tries++ {
		h /= 10
		tab[0][0] = diff(h)
	}
	best, bestErr := tab[0][0], math.Inf(1)
	for i := 1; i < ntab; i++ {
		h /= con
		tab[0][i] = diff(h)
		fac := con * con
		for j := 1; j <= i; j++ {
			tab[j][i] = (tab[j-1][i]*fac - tab[j-1][i-1]) / (fac - 1)
			fac *= con * con
			if e := math.Max(math.Abs(tab[j][i]-tab[j-1][i]), math.Abs(tab[j][i]-tab[j-1][i-1])); e <= bestErr {
				best, bestErr = tab[j][i], e
			}
		}
		if math.Abs(tab[i][i]-tab[i-1][i-1]) >= safe*bestErr {
			break
		}
	}
	return best
}
