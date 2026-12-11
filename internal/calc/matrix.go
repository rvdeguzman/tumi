package calc

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

var (
	errEntries  = errors.New("matrix entries must be plain numbers")
	errDims     = errors.New("dimensions don't match")
	errSingular = errors.New("matrix is singular")
	errSquare   = errors.New("matrix must be square")
	errComplex  = errors.New("complex eigenvalues")
	errEmpty    = errors.New("empty matrix")
	errTooBig   = errors.New("matrix too large")
	errMatrixOp = errors.New("can't do that with a matrix")
)

// maxEntries bounds the size of a matrix built from a size, such as zeros(100, 100).
const maxEntries = 10000

// Matrix is a Rows×Cols grid of plain numbers in row-major order. Kernels never modify their
// arguments' Data.
type Matrix struct {
	Rows, Cols int
	Data       []float64
}

func newMatrix(r, c int) Matrix { return Matrix{r, c, make([]float64, r*c)} }

func (m Matrix) at(i, j int) float64     { return m.Data[i*m.Cols+j] }
func (m Matrix) set(i, j int, x float64) { m.Data[i*m.Cols+j] = x }
func (m Matrix) clone() Matrix           { return Matrix{m.Rows, m.Cols, slices.Clone(m.Data)} }
func (m Matrix) vector() bool            { return m.Rows == 1 || m.Cols == 1 }

func (m Matrix) swapRows(a, b int) {
	ra, rb := m.Data[a*m.Cols:(a+1)*m.Cols], m.Data[b*m.Cols:(b+1)*m.Cols]
	for j := range ra {
		ra[j], rb[j] = rb[j], ra[j]
	}
}

func (m Matrix) maxAbs() float64 {
	big := 0.0
	for _, x := range m.Data {
		big = math.Max(big, math.Abs(x))
	}
	return big
}

func identity(n int) Matrix {
	m := newMatrix(n, n)
	for i := range n {
		m.set(i, i, 1)
	}
	return m
}

func (m Matrix) transpose() Matrix {
	t := newMatrix(m.Cols, m.Rows)
	for i := range m.Rows {
		for j := range m.Cols {
			t.set(j, i, m.at(i, j))
		}
	}
	return t
}

func (m Matrix) apply(f func(float64) float64) Matrix {
	out := newMatrix(m.Rows, m.Cols)
	for i, x := range m.Data {
		out.Data[i] = f(x)
	}
	return out
}

// zip combines same-shape matrices entry by entry.
func zip(a, b Matrix, f func(x, y float64) float64) (Matrix, error) {
	if a.Rows != b.Rows || a.Cols != b.Cols {
		return Matrix{}, errDims
	}
	out := newMatrix(a.Rows, a.Cols)
	for i := range out.Data {
		out.Data[i] = f(a.Data[i], b.Data[i])
	}
	return out, nil
}

func matMul(a, b Matrix) (Matrix, error) {
	if a.Cols != b.Rows {
		return Matrix{}, fmt.Errorf("can't multiply %d×%d by %d×%d", a.Rows, a.Cols, b.Rows, b.Cols)
	}
	out := newMatrix(a.Rows, b.Cols)
	for i := range a.Rows {
		for k := range a.Cols {
			x := a.at(i, k)
			for j := range b.Cols {
				out.Data[i*out.Cols+j] += x * b.at(k, j)
			}
		}
	}
	return out, nil
}

// hcat joins matrices side by side; vcat stacks them.
func hcat(ms []Matrix) (Matrix, error) {
	ts := make([]Matrix, len(ms))
	for i, m := range ms {
		ts[i] = m.transpose()
	}
	t, err := vcat(ts)
	return t.transpose(), err
}

func vcat(ms []Matrix) (Matrix, error) {
	out := Matrix{Cols: ms[0].Cols}
	for _, m := range ms {
		if m.Cols != out.Cols {
			return Matrix{}, errDims
		}
		out.Rows += m.Rows
		out.Data = append(out.Data, m.Data...)
	}
	return out, nil
}

// lu is P·A = L·U for a square A with partial pivoting: U on and above the diagonal of f, L's
// multipliers below it (L has a unit diagonal), and row i of P·A is row perm[i] of A.
type lu struct {
	f    Matrix
	perm []int
	sign float64 // det(P)
}

// factor computes the LU factors of a square m; ok is false when m is singular: a pivot within
// 1e-12·max|entry| of zero.
func factor(m Matrix) (lu, bool) {
	n := m.Rows
	a := m.clone()
	perm := make([]int, n)
	for i := range perm {
		perm[i] = i
	}
	sign := 1.0
	tol := 1e-12 * m.maxAbs()
	for k := range n {
		p := k
		for i := k + 1; i < n; i++ {
			if math.Abs(a.at(i, k)) > math.Abs(a.at(p, k)) {
				p = i
			}
		}
		if math.Abs(a.at(p, k)) <= tol {
			return lu{}, false
		}
		if p != k {
			a.swapRows(p, k)
			perm[p], perm[k] = perm[k], perm[p]
			sign = -sign
		}
		piv := a.at(k, k)
		for i := k + 1; i < n; i++ {
			l := a.at(i, k) / piv
			a.set(i, k, l)
			for j := k + 1; j < n; j++ {
				a.set(i, j, a.at(i, j)-l*a.at(k, j))
			}
		}
	}
	return lu{a, perm, sign}, true
}

// solve returns X with A·X = b, for b with as many rows as A.
func (d lu) solve(b Matrix) Matrix {
	n := d.f.Rows
	x := newMatrix(n, b.Cols)
	for c := range b.Cols {
		for i := range n {
			s := b.at(d.perm[i], c)
			for j := range i {
				s -= d.f.at(i, j) * x.at(j, c)
			}
			x.set(i, c, s)
		}
		for i := n - 1; i >= 0; i-- {
			s := x.at(i, c)
			for j := i + 1; j < n; j++ {
				s -= d.f.at(i, j) * x.at(j, c)
			}
			x.set(i, c, s/d.f.at(i, i))
		}
	}
	return x
}

func det(m Matrix) (float64, error) {
	if m.Rows != m.Cols {
		return 0, errSquare
	}
	d, ok := factor(m)
	if !ok {
		return 0, nil
	}
	x := d.sign
	for i := range m.Rows {
		x *= d.f.at(i, i)
	}
	return x, nil
}

func inverse(m Matrix) (Matrix, error) {
	return solve(m, identity(m.Rows))
}

// solve returns x with a·x = b.
func solve(a, b Matrix) (Matrix, error) {
	if a.Rows != a.Cols {
		return Matrix{}, errSquare
	}
	if b.Rows != a.Rows {
		return Matrix{}, errDims
	}
	d, ok := factor(a)
	if !ok {
		return Matrix{}, errSingular
	}
	return d.solve(b), nil
}

// rref returns the reduced row echelon form of m and its rank. A column whose remaining
// entries are within 1e-10·max|entry| of zero has no pivot.
func rref(m Matrix) (Matrix, int) {
	a := m.clone()
	tol := 1e-10 * m.maxAbs()
	r := 0
	for c := 0; c < a.Cols && r < a.Rows; c++ {
		p := r
		for i := r + 1; i < a.Rows; i++ {
			if math.Abs(a.at(i, c)) > math.Abs(a.at(p, c)) {
				p = i
			}
		}
		if math.Abs(a.at(p, c)) <= tol {
			for i := r; i < a.Rows; i++ {
				a.set(i, c, 0)
			}
			continue
		}
		a.swapRows(p, r)
		piv := a.at(r, c)
		for j := c; j < a.Cols; j++ {
			a.set(r, j, a.at(r, j)/piv)
		}
		for i := range a.Rows {
			if f := a.at(i, c); i != r && f != 0 {
				for j := c; j < a.Cols; j++ {
					a.set(i, j, a.at(i, j)-f*a.at(r, j))
				}
			}
		}
		r++
	}
	return a, r
}

// matPow raises a square m to the whole power n; a negative power inverts first.
func matPow(m Matrix, n int64) (Matrix, error) {
	if m.Rows != m.Cols {
		return Matrix{}, errSquare
	}
	if n < 0 {
		inv, err := inverse(m)
		if err != nil {
			return Matrix{}, err
		}
		m, n = inv, -n
	}
	r := identity(m.Rows)
	for ; n > 0; n >>= 1 {
		if n&1 == 1 {
			r, _ = matMul(r, m)
		}
		m, _ = matMul(m, m)
	}
	return r, nil
}

// eigenvalues returns the real eigenvalues of a square m in descending order, computed by
// reduction to Hessenberg form and the shifted QR algorithm (Numerical Recipes elmhes, hqr).
func eigenvalues(m Matrix) ([]float64, error) {
	if m.Rows != m.Cols {
		return nil, errSquare
	}
	n := m.Rows
	a := make([][]float64, n+1) // 1-indexed, as in the reference
	for i := 1; i <= n; i++ {
		a[i] = make([]float64, n+1)
		for j := 1; j <= n; j++ {
			a[i][j] = m.at(i-1, j-1)
		}
	}
	hessenberg(a, n)
	wr, wi, ok := hqr(a, n)
	if !ok {
		return nil, errors.New("eigenvalues did not converge")
	}
	for _, x := range wi {
		if x != 0 {
			return nil, errComplex
		}
	}
	slices.SortFunc(wr, func(x, y float64) int { return cmp.Compare(y, x) })
	return wr, nil
}

// hessenberg reduces the 1-indexed n×n matrix a to upper Hessenberg form by stabilized
// elementary similarity transforms, then clears the entries below the subdiagonal.
func hessenberg(a [][]float64, n int) {
	for m := 2; m < n; m++ {
		x, i := 0.0, m
		for j := m; j <= n; j++ {
			if math.Abs(a[j][m-1]) > math.Abs(x) {
				x, i = a[j][m-1], j
			}
		}
		if i != m {
			for j := m - 1; j <= n; j++ {
				a[i][j], a[m][j] = a[m][j], a[i][j]
			}
			for j := 1; j <= n; j++ {
				a[j][i], a[j][m] = a[j][m], a[j][i]
			}
		}
		if x == 0 {
			continue
		}
		for i := m + 1; i <= n; i++ {
			y := a[i][m-1]
			if y == 0 {
				continue
			}
			y /= x
			a[i][m-1] = y
			for j := m; j <= n; j++ {
				a[i][j] -= y * a[m][j]
			}
			for j := 1; j <= n; j++ {
				a[j][m] += y * a[j][i]
			}
		}
	}
	for i := 3; i <= n; i++ {
		for j := 1; j < i-1; j++ {
			a[i][j] = 0
		}
	}
}

func signOf(a, b float64) float64 {
	if b >= 0 {
		return math.Abs(a)
	}
	return -math.Abs(a)
}

// hqr finds the eigenvalues (real parts wr, imaginary parts wi) of the 1-indexed upper
// Hessenberg matrix a, which it destroys. ok is false when an eigenvalue takes more than 30
// iterations. A 2×2 block whose discriminant is negative only by rounding (a repeated real
// eigenvalue) counts as real.
func hqr(a [][]float64, n int) (wr, wi []float64, ok bool) {
	wr, wi = make([]float64, n+1), make([]float64, n+1)
	anorm := 0.0
	for i := 1; i <= n; i++ {
		for j := max(i-1, 1); j <= n; j++ {
			anorm += math.Abs(a[i][j])
		}
	}
	var p, q, r, s, t, w, x, y, z float64
	for nn := n; nn >= 1; {
		its, l := 0, 0
		for {
			for l = nn; l >= 2; l-- {
				s = math.Abs(a[l-1][l-1]) + math.Abs(a[l][l])
				if s == 0 {
					s = anorm
				}
				if math.Abs(a[l][l-1])+s == s {
					a[l][l-1] = 0
					break
				}
			}
			x = a[nn][nn]
			if l == nn {
				wr[nn], wi[nn] = x+t, 0
				nn--
			} else {
				y = a[nn-1][nn-1]
				w = a[nn][nn-1] * a[nn-1][nn]
				if l == nn-1 {
					p = 0.5 * (y - x)
					q = p*p + w
					if q < 0 && -q <= 1e-12*(p*p+math.Abs(w)) {
						q = 0
					}
					z = math.Sqrt(math.Abs(q))
					x += t
					if q >= 0 {
						z = p + signOf(z, p)
						wr[nn-1], wr[nn] = x+z, x+z
						if z != 0 {
							wr[nn] = x - w/z
						}
						wi[nn-1], wi[nn] = 0, 0
					} else {
						wr[nn-1], wr[nn] = x+p, x+p
						wi[nn-1], wi[nn] = -z, z
					}
					nn -= 2
				} else {
					if its == 30 {
						return nil, nil, false
					}
					if its == 10 || its == 20 { // exceptional shift
						t += x
						for i := 1; i <= nn; i++ {
							a[i][i] -= x
						}
						s = math.Abs(a[nn][nn-1]) + math.Abs(a[nn-1][nn-2])
						x = 0.75 * s
						y = x
						w = -0.4375 * s * s
					}
					its++
					m := nn - 2
					for ; m >= l; m-- {
						z = a[m][m]
						r = x - z
						s = y - z
						p = (r*s-w)/a[m+1][m] + a[m][m+1]
						q = a[m+1][m+1] - z - r - s
						r = a[m+2][m+1]
						s = math.Abs(p) + math.Abs(q) + math.Abs(r)
						p /= s
						q /= s
						r /= s
						if m == l {
							break
						}
						u := math.Abs(a[m][m-1]) * (math.Abs(q) + math.Abs(r))
						v := math.Abs(p) * (math.Abs(a[m-1][m-1]) + math.Abs(z) + math.Abs(a[m+1][m+1]))
						if u+v == v {
							break
						}
					}
					for i := m + 2; i <= nn; i++ {
						a[i][i-2] = 0
						if i != m+2 {
							a[i][i-3] = 0
						}
					}
					for k := m; k <= nn-1; k++ {
						if k != m {
							p = a[k][k-1]
							q = a[k+1][k-1]
							r = 0
							if k != nn-1 {
								r = a[k+2][k-1]
							}
							if x = math.Abs(p) + math.Abs(q) + math.Abs(r); x != 0 {
								p /= x
								q /= x
								r /= x
							}
						}
						if s = signOf(math.Sqrt(p*p+q*q+r*r), p); s == 0 {
							continue
						}
						if k == m {
							if l != m {
								a[k][k-1] = -a[k][k-1]
							}
						} else {
							a[k][k-1] = -s * x
						}
						p += s
						x = p / s
						y = q / s
						z = r / s
						q /= p
						r /= p
						for j := k; j <= nn; j++ {
							p = a[k][j] + q*a[k+1][j]
							if k != nn-1 {
								p += r * a[k+2][j]
								a[k+2][j] -= p * z
							}
							a[k+1][j] -= p * y
							a[k][j] -= p * x
						}
						for i := l; i <= min(nn, k+3); i++ {
							p = x*a[i][k] + y*a[i][k+1]
							if k != nn-1 {
								p += z * a[i][k+2]
								a[i][k+2] -= p * r
							}
							a[i][k+1] -= p * q
							a[i][k] -= p
						}
					}
				}
			}
			if l >= nn-1 {
				break
			}
		}
	}
	return wr[1:], wi[1:], true
}

// matrixCells formats each entry like any number; an entry within 1e-12·max|entry| of zero
// shows as 0, hiding rounding noise such as 1e-17 or -0.
func matrixCells(m Matrix, o Options) []string {
	tol := 1e-12 * m.maxAbs()
	out := make([]string, len(m.Data))
	for i, x := range m.Data {
		if math.Abs(x) <= tol {
			x = 0
		}
		out[i] = o.num(x)
	}
	return out
}

// formatMatrix is the one-line form: [1, 2; 3, 4].
func formatMatrix(m Matrix, o Options) string {
	cells := matrixCells(m, o)
	rows := make([]string, m.Rows)
	for i := range rows {
		rows[i] = strings.Join(cells[i*m.Cols:(i+1)*m.Cols], ", ")
	}
	return "[" + strings.Join(rows, "; ") + "]"
}

// matrixGrid draws a matrix of 2+ rows with each column right-aligned, two spaces between
// columns, inside ⎡ ⎤ / ⎢ ⎥ / ⎣ ⎦ brackets; nil for a single row.
func matrixGrid(m Matrix, o Options) []string {
	if m.Rows < 2 {
		return nil
	}
	cells := matrixCells(m, o)
	widths := make([]int, m.Cols)
	for i, c := range cells {
		widths[i%m.Cols] = max(widths[i%m.Cols], len(c))
	}
	out := make([]string, m.Rows)
	for i := range out {
		left, right := "⎢", "⎥"
		switch i {
		case 0:
			left, right = "⎡", "⎤"
		case m.Rows - 1:
			left, right = "⎣", "⎦"
		}
		var b strings.Builder
		b.WriteString(left)
		for j := range m.Cols {
			if j > 0 {
				b.WriteString("  ")
			}
			c := cells[i*m.Cols+j]
			b.WriteString(strings.Repeat(" ", widths[j]-len(c)))
			b.WriteString(c)
		}
		b.WriteString(right)
		out[i] = b.String()
	}
	return out
}

func matrixValue(m Matrix) Value { return Value{Kind: KindMatrix, Mat: m} }

// asMatrix reads an operand of a matrix operation: a plain number is 1×1 and a percent counts
// as its fraction; a unit or a time is not an entry.
func asMatrix(v Value) (Matrix, error) {
	switch {
	case v.Kind == KindMatrix:
		return v.Mat, nil
	case v.Kind == KindTime || len(v.Unit) > 0:
		return Matrix{}, errEntries
	}
	return Matrix{1, 1, []float64{v.Num}}, nil
}

// broadcast applies f entry by entry to same-shape matrices, or to each entry of one matrix
// and a number.
func broadcast(a, b Value, f func(x, y float64) float64) (Value, error) {
	ma, err := asMatrix(a)
	if err != nil {
		return Value{}, err
	}
	mb, err := asMatrix(b)
	if err != nil {
		return Value{}, err
	}
	switch {
	case a.Kind != KindMatrix:
		return matrixValue(mb.apply(func(y float64) float64 { return f(ma.Data[0], y) })), nil
	case b.Kind != KindMatrix:
		return matrixValue(ma.apply(func(x float64) float64 { return f(x, mb.Data[0]) })), nil
	}
	m, err := zip(ma, mb, f)
	return matrixValue(m), err
}

func matAdd(a, b Value, sign float64) (Value, error) {
	return broadcast(a, b, func(x, y float64) float64 { return x + sign*y })
}

func matMulValues(a, b Value) (Value, error) {
	if a.Kind != KindMatrix || b.Kind != KindMatrix {
		return broadcast(a, b, func(x, y float64) float64 { return x * y })
	}
	m, err := matMul(a.Mat, b.Mat)
	return matrixValue(m), err
}

// matDiv divides by a number entry by entry; A / B is A·B⁻¹.
func matDiv(a, b Value) (Value, error) {
	if b.Kind != KindMatrix {
		if b.Kind == KindNumber && b.Num == 0 {
			return Value{}, errDivZero
		}
		return broadcast(a, b, func(x, y float64) float64 { return x / y })
	}
	inv, err := inverse(b.Mat)
	if err != nil {
		return Value{}, err
	}
	return matMulValues(a, matrixValue(inv))
}

// leftDiv is a \ b: the solution x of a·x = b.
func leftDiv(a, b Value) (Value, error) {
	if a.Kind != KindMatrix && b.Kind != KindMatrix {
		return div(b, a)
	}
	if a.Kind != KindMatrix {
		return matDiv(b, a)
	}
	mb, err := asMatrix(b)
	if err != nil {
		return Value{}, err
	}
	x, err := solve(a.Mat, mb)
	return matrixValue(x), err
}

// matPower raises a square matrix to a whole power: A^0 is the identity, A^-1 its inverse.
func matPower(a, b Value) (Value, error) {
	if b.Kind == KindMatrix {
		return Value{}, errMatrixOp
	}
	n, err := plainArg(b)
	if err != nil {
		return Value{}, err
	}
	switch {
	case n != math.Trunc(n):
		return Value{}, errors.New("a matrix can only be raised to a whole power")
	case math.Abs(n) > 1<<31:
		return Value{}, errRange
	}
	m, err := matPow(a.Mat, int64(n))
	return matrixValue(m), err
}

// elementwise applies .*, ./ or .^ entry by entry; on two numbers it is *, / or ^.
func elementwise(op string, a, b Value) (Value, error) {
	if a.Kind != KindMatrix && b.Kind != KindMatrix {
		switch op {
		case ".*":
			return mul(a, b)
		case "./":
			return div(a, b)
		}
		return power(a, b)
	}
	switch op {
	case ".*":
		return broadcast(a, b, func(x, y float64) float64 { return x * y })
	case "./":
		if mb, err := asMatrix(b); err == nil && slices.Contains(mb.Data, 0) {
			return Value{}, errDivZero
		}
		return broadcast(a, b, func(x, y float64) float64 { return x / y })
	}
	return broadcast(a, b, math.Pow)
}

// matrixArgs wraps a matrix function: each argument is read with asMatrix.
func matrixArgs(f func(ms []Matrix) (Value, error)) func(*env, []Value) (Value, error) {
	return func(_ *env, a []Value) (Value, error) {
		ms := make([]Matrix, len(a))
		for i, v := range a {
			m, err := asMatrix(v)
			if err != nil {
				return Value{}, err
			}
			ms[i] = m
		}
		return f(ms)
	}
}

func scalarResult(f func(m Matrix) (float64, error)) func(*env, []Value) (Value, error) {
	return matrixArgs(func(ms []Matrix) (Value, error) {
		x, err := f(ms[0])
		return number(x), err
	})
}

func matrixResult(f func(m Matrix) (Matrix, error)) func(*env, []Value) (Value, error) {
	return matrixArgs(func(ms []Matrix) (Value, error) {
		m, err := f(ms[0])
		return matrixValue(m), err
	})
}

func traceOf(m Matrix) (float64, error) {
	if m.Rows != m.Cols {
		return 0, errSquare
	}
	s := 0.0
	for i := range m.Rows {
		s += m.at(i, i)
	}
	return s, nil
}

func rankOf(m Matrix) (float64, error) {
	_, r := rref(m)
	return float64(r), nil
}

func norm(m Matrix) (float64, error) {
	s := 0.0
	for _, x := range m.Data {
		s += x * x
	}
	return math.Sqrt(s), nil
}

// diag turns a vector into a diagonal matrix and takes a matrix's diagonal as a column.
func diag(m Matrix) (Matrix, error) {
	if m.vector() {
		d := newMatrix(len(m.Data), len(m.Data))
		for i, x := range m.Data {
			d.set(i, i, x)
		}
		return d, nil
	}
	d := newMatrix(min(m.Rows, m.Cols), 1)
	for i := range d.Rows {
		d.Data[i] = m.at(i, i)
	}
	return d, nil
}

func eig(m Matrix) (Matrix, error) {
	ev, err := eigenvalues(m)
	if err != nil {
		return Matrix{}, err
	}
	return Matrix{len(ev), 1, ev}, nil
}

func solveFn(_ *env, a []Value) (Value, error) {
	return leftDiv(a[0], a[1])
}

func dotFn(ms []Matrix) (Value, error) {
	u, v := ms[0], ms[1]
	if !u.vector() || !v.vector() || len(u.Data) != len(v.Data) {
		return Value{}, errDims
	}
	s := 0.0
	for i, x := range u.Data {
		s += x * v.Data[i]
	}
	return number(s), nil
}

// crossFn is u × v for 3-vectors, shaped like u.
func crossFn(ms []Matrix) (Value, error) {
	u, v := ms[0], ms[1]
	if !u.vector() || !v.vector() || len(u.Data) != 3 || len(v.Data) != 3 {
		return Value{}, errors.New("cross needs two 3-vectors")
	}
	a, b := u.Data, v.Data
	c := []float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
	return matrixValue(Matrix{u.Rows, u.Cols, c}), nil
}

func sizeFn(ms []Matrix) (Value, error) {
	return matrixValue(Matrix{1, 2, []float64{float64(ms[0].Rows), float64(ms[0].Cols)}}), nil
}

// dimArg reads a matrix size: a whole number from 1 to maxEntries.
func dimArg(v Value) (int, error) {
	x, err := plainArg(v)
	if err != nil || x != math.Trunc(x) || x < 1 || x > maxEntries {
		return 0, fmt.Errorf("a matrix size is a whole number from 1 to %d", maxEntries)
	}
	return int(x), nil
}

// filled builds eye(n), zeros(m[, n]) and ones(m[, n]); a missing n makes the matrix square.
func filled(fill func(m Matrix)) func(*env, []Value) (Value, error) {
	return func(_ *env, a []Value) (Value, error) {
		r, err := dimArg(a[0])
		if err != nil {
			return Value{}, err
		}
		c := r
		if len(a) == 2 {
			if c, err = dimArg(a[1]); err != nil {
				return Value{}, err
			}
		}
		if r*c > maxEntries {
			return Value{}, errTooBig
		}
		m := newMatrix(r, c)
		fill(m)
		return matrixValue(m), nil
	}
}

func setDiagonal(m Matrix) {
	for i := range min(m.Rows, m.Cols) {
		m.set(i, i, 1)
	}
}

func setOnes(m Matrix) {
	for i := range m.Data {
		m.Data[i] = 1
	}
}
