package calc

import (
	"errors"
	"iter"
	"math"
)

// entries flattens matrices in row-major order without discarding scalar units.
func entries(args []Value) iter.Seq[Value] {
	return func(yield func(Value) bool) {
		for _, v := range args {
			if v.Kind == KindMatrix {
				for _, x := range v.Mat.Data {
					if !yield(number(x)) {
						return
					}
				}
			} else if !yield(v) {
				return
			}
		}
	}
}

func reduceFn(product, mean bool) func(*env, []Value) (Value, error) {
	return func(_ *env, args []Value) (Value, error) {
		var result Value
		count := 0
		for v := range entries(args) {
			if v.Kind != KindNumber {
				return Value{}, errPlain
			}
			if count == 0 {
				result = v
			} else {
				var err error
				if product {
					result, err = mul(result, v)
				} else {
					result, err = add(result, v, 1)
				}
				if err != nil {
					return Value{}, err
				}
			}
			count++
		}
		if mean {
			return div(result, number(float64(count)))
		}
		return result, nil
	}
}

func argExtreme(sign float64) func(*env, []Value) (Value, error) {
	return func(_ *env, args []Value) (Value, error) {
		best, at, index := 0.0, 0, 0
		for v := range entries(args) {
			x, err := plainArg(v)
			if err != nil {
				return Value{}, err
			}
			index++
			if at == 0 || sign*(x-best) > 0 {
				best, at = x, index
			}
		}
		return number(float64(at)), nil
	}
}

func softmaxFn(_ *env, args []Value) (Value, error) {
	var m Matrix
	if len(args) == 1 && args[0].Kind == KindMatrix {
		m = args[0].Mat.clone()
	} else {
		m = newMatrix(1, len(args))
		for i, v := range args {
			x, err := plainArg(v)
			if err != nil {
				return Value{}, err
			}
			m.Data[i] = x
		}
	}
	max := m.Data[0]
	for _, x := range m.Data[1:] {
		if x > max {
			max = x
		}
	}
	total := 0.0
	for i, x := range m.Data {
		m.Data[i] = math.Exp(x - max)
		total += m.Data[i]
	}
	for i := range m.Data {
		m.Data[i] /= total
	}
	return matrixValue(m), nil
}

// weightEntropy also returns the total for weighting children in information gain.
// A zero-total child contributes no information; entropyFn rejects it as a distribution.
func weightEntropy(args []Value) (entropy, total float64, err error) {
	for v := range entries(args) {
		x, err := plainArg(v)
		if err != nil {
			return 0, 0, err
		}
		if x < 0 {
			return 0, 0, errors.New("weights must be non-negative")
		}
		total += x
	}
	if err := finite(total); err != nil {
		return 0, 0, err
	}
	if total == 0 {
		return 0, 0, nil
	}
	for v := range entries(args) {
		if v.Num > 0 {
			p := v.Num / total
			if p > 0 {
				entropy -= p * math.Log2(p)
			}
		}
	}
	return entropy, total, nil
}

func entropyFn(_ *env, args []Value) (Value, error) {
	h, total, err := weightEntropy(args)
	if err != nil {
		return Value{}, err
	}
	if total == 0 {
		return Value{}, errors.New("weights must have a positive sum")
	}
	return number(h), nil
}

func gainFn(_ *env, args []Value) (Value, error) {
	for _, v := range args {
		if v.Kind != KindMatrix || !v.Mat.vector() {
			return Value{}, errors.New("expected class-count vectors")
		}
		if len(v.Mat.Data) != len(args[0].Mat.Data) {
			return Value{}, errDims
		}
	}
	h, parentTotal, err := weightEntropy(args[:1])
	if err != nil {
		return Value{}, err
	}
	if parentTotal == 0 {
		return Value{}, errors.New("weights must have a positive sum")
	}
	for i := 1; i < len(args); i++ {
		childH, childTotal, err := weightEntropy(args[i : i+1])
		if err != nil {
			return Value{}, err
		}
		h -= childTotal / parentTotal * childH
	}
	for i, parent := range args[0].Mat.Data {
		total := 0.0
		for _, child := range args[1:] {
			total += child.Mat.Data[i]
		}
		if math.IsInf(total, 0) || math.Abs(total-parent) > 1e-12*math.Max(total, parent) {
			return Value{}, errors.New("the children's counts don't add up to the parent's")
		}
	}
	return number(h), nil
}

func combinations(permutation bool) func(*env, []Value) (Value, error) {
	return func(_ *env, args []Value) (Value, error) {
		n, err := plainArg(args[0])
		if err != nil {
			return Value{}, err
		}
		r, err := plainArg(args[1])
		if err != nil {
			return Value{}, err
		}
		if n < 0 || r < 0 || r > n || n != math.Trunc(n) || r != math.Trunc(r) {
			return Value{}, errors.New("expected whole numbers with 0 <= r <= n")
		}
		if err := finite(n); err != nil {
			return Value{}, err
		}
		if !permutation {
			r = math.Min(r, n-r)
		}
		result := 1.0
		for i := 1.0; i <= r; i++ {
			if permutation {
				result *= n - i + 1
			} else {
				result *= (n - r + i) / i
			}
			if math.IsInf(result, 0) {
				break // displayable reports overflow without iterating the remaining terms.
			}
		}
		return number(result), nil
	}
}

func fraction(numerator, denominator float64) (Value, error) {
	if denominator == 0 {
		return Value{}, errUndefined
	}
	return number(numerator / denominator), nil
}

func metricFn(_ *env, args []Value) (Value, error) {
	tp, err := plainArg(args[0])
	if err != nil {
		return Value{}, err
	}
	other, err := plainArg(args[1])
	if err != nil {
		return Value{}, err
	}
	return fraction(tp, tp+other)
}

func f1Fn(_ *env, args []Value) (Value, error) {
	var x [3]float64
	for i, v := range args {
		n, err := plainArg(v)
		if err != nil {
			return Value{}, err
		}
		x[i] = n
	}
	if len(args) == 2 {
		return fraction(2*x[0]*x[1], x[0]+x[1])
	}
	return fraction(2*x[0], 2*x[0]+x[1]+x[2])
}

func accuracy(m Matrix) (float64, error) {
	trace, err := traceOf(m)
	if err != nil {
		return 0, err
	}
	total := 0.0
	for _, x := range m.Data {
		total += x
	}
	if err := finite(total); err != nil {
		return 0, err
	}
	if total == 0 {
		return 0, errUndefined
	}
	return trace / total, nil
}
