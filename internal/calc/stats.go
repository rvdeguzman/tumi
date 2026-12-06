package calc

import (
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
