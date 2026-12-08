package calc

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type tokKind uint8

const (
	tEOF   tokKind = iota
	tNum           // num
	tClock         // ymd holds hour, minute, second
	tDate          // ymd holds year, month, day; year 0 means the current year
	tOp            // text is the normalized operator
	tWord          // text as written; merged words joined by one space
)

type token struct {
	kind       tokKind
	text       string
	low        string // lowercase text, words only
	num        float64
	format     NumFormat // how a number literal displays: 0xFF stays hex, #FF8800 a color
	ymd        [3]int
	start, end int      // rune offsets in the line
	parts      [][2]int // per-word rune ranges of a merged multi-word token
	hl         TokenKind
	err        error // a literal that reads as a number but has no value: overflow, Feb 30
	call       bool  // a word directly followed by (
	bound      bool  // the variable of a ddx/d2dx expression
}

var eof = &token{kind: tEOF}

func isOp(t *token, s string) bool { return t.kind == tOp && t.text == s }

func isWord(t *token, w string) bool { return t.kind == tWord && t.low == w }

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

func isWordRune(r rune) bool { return unicode.IsLetter(r) || isDigit(r) || r == '_' }

// opAliases normalizes Unicode operators.
var opAliases = map[rune]string{'×': "*", '÷': "/", '−': "-", '→': "->", '·': "*", '⋅': "*"}

const opRunes = "+-*/^()%!&|~,=²³[];\\"

var phrases, maxPhraseWords = buildPhrases()

func buildPhrases() (map[string]bool, int) {
	set := map[string]bool{}
	longest := 0
	for _, list := range [][]string{unitPhrases(), zonePhrases(), opPhrases} {
		for _, p := range list {
			set[p] = true
			longest = max(longest, strings.Count(p, " ")+1)
		}
	}
	return set, longest
}

// lex splits rs[from:] into tokens, returning comment and quoted-text spans separately.
func (e *env) lex(rs []rune, from int) (toks []*token, comments []Span) {
	at := func(i int) rune {
		if i < len(rs) {
			return rs[i]
		}
		return 0
	}
	var grouping []bool // per open bracket, whether 1,000 groups digits inside it: not in a call or [ ]
	for i := from; i < len(rs); {
		r := rs[i]
		afterNumber := len(toks) > 0 && toks[len(toks)-1].kind == tNum && toks[len(toks)-1].end == i
		switch {
		case unicode.IsSpace(r):
			i++
		case r == '/' && at(i+1) == '/':
			comments = append(comments, Span{i, trimmedEnd(rs), TokComment})
			i = len(rs)
		case r == '"' && !afterNumber:
			j := i + 1
			for j < len(rs) && rs[j] != '"' {
				j++
			}
			if j < len(rs) {
				j++
			}
			comments = append(comments, Span{i, j, TokComment})
			i = j
		case isDigit(r) || r == '.' && isDigit(at(i+1)):
			t := lexNumber(rs, i, len(grouping) == 0 || grouping[len(grouping)-1])
			toks = append(toks, t)
			i = t.end
		case unicode.IsLetter(r) || r == '_':
			j := i + 1
			for j < len(rs) && (isWordRune(rs[j]) || rs[j] == '\'' && unicode.IsLetter(at(j+1))) {
				j++
			}
			if t := lexMonthDate(rs, i, j); t != nil {
				toks = append(toks, t)
				i = t.end
				continue
			}
			toks = append(toks, newWord(rs, i, j))
			i = j
		case r == '°':
			j := i + 1
			if (at(j) == 'C' || at(j) == 'F') && !isWordRune(at(j+1)) {
				j++
			}
			toks = append(toks, newWord(rs, i, j))
			i = j
		case strings.ContainsRune(currencyRunes, r) || r == '\'' || r == '"':
			toks = append(toks, newWord(rs, i, i+1))
			i++
		default:
			t := lexColor(rs, i)
			if t == nil {
				t = lexOp(rs, i)
			}
			switch t.text {
			case "(":
				call := false
				if len(toks) > 0 && toks[len(toks)-1].kind == tWord {
					prev := toks[len(toks)-1]
					prev.call = true
					call = e.isFn(prev)
				}
				grouping = append(grouping, !call)
			case "[":
				grouping = append(grouping, false)
			case ")", "]":
				if len(grouping) > 0 {
					grouping = grouping[:len(grouping)-1]
				}
			}
			toks = append(toks, t)
			i = t.end
		}
	}
	toks = mergePhrases(rs, toks)
	markBound(toks)
	return toks, comments
}

// argEnd returns the index of the , or ) that ends the call argument starting at toks[i],
// skipping nested brackets; len(toks) when none does.
func argEnd(toks []*token, i int) int {
	depth := 0
	for ; i < len(toks); i++ {
		t := toks[i]
		switch {
		case depth == 0 && (isOp(t, ",") || isOp(t, ")")):
			return i
		case isOp(t, "("), isOp(t, "["):
			depth++
		case isOp(t, ")"), isOp(t, "]"):
			depth--
		}
	}
	return i
}

// markBound flags the variable of each ddx/d2dx expression argument (x unless named), so
// fuzzy parsing keeps it rather than dropping it as an unknown word.
func markBound(toks []*token) {
	for i, t := range toks {
		if t.kind != tWord || !t.call || derivatives[t.low] == 0 {
			continue
		}
		end := argEnd(toks, i+2)
		name := "x"
		if end+2 < len(toks) && isOp(toks[end], ",") && toks[end+1].kind == tWord && isOp(toks[end+2], ",") {
			name = toks[end+1].text
			toks[end+1].bound = true
		}
		for _, b := range toks[i+2 : end] {
			if b.kind == tWord && b.text == name {
				b.bound = true
			}
		}
	}
}

func trimmedEnd(rs []rune) int {
	end := len(rs)
	for end > 0 && unicode.IsSpace(rs[end-1]) {
		end--
	}
	return end
}

func newWord(rs []rune, i, j int) *token {
	s := string(rs[i:j])
	return &token{kind: tWord, text: s, low: strings.ToLower(s), start: i, end: j}
}

var monthNames = map[string]int{
	"jan": 1, "january": 1, "feb": 2, "february": 2, "mar": 3, "march": 3, "apr": 4, "april": 4,
	"may": 5, "jun": 6, "june": 6, "jul": 7, "july": 7, "aug": 8, "august": 8,
	"sep": 9, "sept": 9, "september": 9, "oct": 10, "october": 10, "nov": 11, "november": 11,
	"dec": 12, "december": 12,
}

// lexMonthDate reads a date written with a month name, the word rs[i:j]: Jan 31,
// January 31 2027 or Jan 31, 2027. It returns nil when the word does not start one.
func lexMonthDate(rs []rune, i, j int) *token {
	m, ok := monthNames[strings.ToLower(string(rs[i:j]))]
	if !ok {
		return nil
	}
	at := func(k int) rune {
		if k < len(rs) {
			return rs[k]
		}
		return 0
	}
	skipSpace := func(k int) int {
		for k < len(rs) && unicode.IsSpace(rs[k]) {
			k++
		}
		return k
	}
	// number reads exactly n digits at k that end the word, or returns -1.
	number := func(k, n int) int {
		v := 0
		for e := k + n; k < e; k++ {
			if !isDigit(at(k)) {
				return -1
			}
			v = v*10 + int(rs[k]-'0')
		}
		if r := at(k); isWordRune(r) || r == '.' || r == ':' || r == '-' {
			return -1
		}
		return v
	}
	k := skipSpace(j)
	if k == j {
		return nil
	}
	n := 2
	if !isDigit(at(k + 1)) {
		n = 1
	}
	d := number(k, n)
	if d < 1 || d > 31 {
		return nil
	}
	end := k + n
	y := 0
	k = end
	if at(k) == ',' {
		k++
	}
	if s := skipSpace(k); s > k || k > end {
		if v := number(s, 4); v >= 0 {
			y, end = v, s+4
		}
	}
	t := &token{kind: tDate, ymd: [3]int{y, m, d}, start: i, end: end}
	// Without a year, the day is checked against a leap year here and the current year later.
	if check := max(y, 2024); time.Date(check, time.Month(m), d, 0, 0, 0, 0, time.UTC).Day() != d {
		t.err = fmt.Errorf("%s is not a date", string(rs[i:end]))
	}
	return t
}

// lexColor reads a #RGB or #RRGGBB color starting at rs[i] as its 24-bit number, or returns
// nil when rs[i] does not start one.
func lexColor(rs []rune, i int) *token {
	if rs[i] != '#' {
		return nil
	}
	k := i + 1
	for k < len(rs) && digitOK(rs[k], 16) {
		k++
	}
	digits := rs[i+1 : k]
	if len(digits) != 3 && len(digits) != 6 || k < len(rs) && isWordRune(rs[k]) {
		return nil
	}
	if len(digits) == 3 {
		digits = []rune{digits[0], digits[0], digits[1], digits[1], digits[2], digits[2]}
	}
	v, _ := strconv.ParseUint(string(digits), 16, 32)
	return &token{kind: tNum, num: float64(v), format: FmtColor, start: i, end: k}
}

func lexOp(rs []rune, i int) *token {
	if i+1 < len(rs) {
		switch two := string(rs[i : i+2]); two {
		case "<<", ">>", "**", "->", ".*", "./", ".^":
			return &token{kind: tOp, text: two, start: i, end: i + 2}
		}
	}
	r := rs[i]
	if s, ok := opAliases[r]; ok {
		return &token{kind: tOp, text: s, start: i, end: i + 1}
	}
	if strings.ContainsRune(opRunes, r) {
		return &token{kind: tOp, text: string(r), start: i, end: i + 1}
	}
	// Unknown punctuation is a word that matches nothing, so fuzzy parsing drops it.
	return newWord(rs, i, i+1)
}

// lexNumber reads a number, ISO date or clock time starting at rs[i]. Comma grouping
// (1,000,000) applies only when grouping is set, outside a function call's parentheses and
// matrix brackets, so f(1,2) and [1,2] keep their separators.
func lexNumber(rs []rune, i int, grouping bool) *token {
	at := func(k int) rune {
		if k < len(rs) {
			return rs[k]
		}
		return 0
	}
	digitsEnd := func(k int) int {
		for k < len(rs) && isDigit(rs[k]) {
			k++
		}
		return k
	}
	atoi := func(a, b int) int {
		v, _ := strconv.Atoi(string(rs[a:b]))
		return v
	}
	tok := func(kind tokKind, end int) *token {
		return &token{kind: kind, start: i, end: end}
	}
	j := digitsEnd(i)

	// ISO date: 2024-12-25
	if j-i == 4 && at(j) == '-' && digitsEnd(j+1) == j+3 && at(j+3) == '-' && digitsEnd(j+4) == j+6 {
		y, m, d := atoi(i, j), atoi(j+1, j+3), atoi(j+4, j+6)
		if m >= 1 && m <= 12 && d >= 1 && d <= 31 {
			t := tok(tDate, j+6)
			t.ymd = [3]int{y, m, d}
			if time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC).Day() != d {
				t.err = fmt.Errorf("%s is not a date", string(rs[i:j+6]))
			}
			return t
		}
	}

	// 0xFF, 0b1010, 0o17
	if rs[i] == '0' && j == i+1 {
		base := map[rune]int{'x': 16, 'X': 16, 'b': 2, 'B': 2, 'o': 8, 'O': 8}[at(i+1)]
		format := [17]NumFormat{2: FmtBin, 8: FmtOct, 16: FmtHex}[base]
		if base != 0 && digitOK(at(i+2), base) {
			k := i + 2
			for k < len(rs) && (digitOK(rs[k], base) || rs[k] == '_') {
				k++
			}
			v, err := strconv.ParseUint(strings.ReplaceAll(string(rs[i+2:k]), "_", ""), base, 64)
			if err == nil || errors.Is(err, strconv.ErrRange) {
				t := tok(tNum, k)
				t.num, t.format = float64(v), format
				if err != nil {
					t.err = errTooLarge
				}
				return t
			}
		}
	}

	// Clock: 15:30, 15:30:10, 3:30pm, 3:30 pm, 3pm, 3 pm
	if j-i <= 2 {
		h, m, s, k := atoi(i, j), 0, 0, j
		colon := at(j) == ':' && digitsEnd(j+1) == j+3
		if colon {
			m = atoi(j+1, j+3)
			k = j + 3
			if at(k) == ':' && digitsEnd(k+1) == k+3 {
				s = atoi(k+1, k+3)
				k += 3
			}
		}
		h2, k2, meridiem := ampm(rs, k, h)
		if meridiem {
			h, k = h2, k2
		}
		if (colon || meridiem) && h < 24 && m < 60 && s < 60 {
			t := tok(tClock, k)
			t.ymd = [3]int{h, m, s}
			return t
		}
	}

	var b strings.Builder
	k := i
	for k < len(rs) && (isDigit(rs[k]) || rs[k] == '_' && k > i && isDigit(at(k+1))) {
		if rs[k] != '_' {
			b.WriteRune(rs[k])
		}
		k++
	}
	if grouping && k-i <= 3 && k == j && validGroups(rs, k) {
		for at(k) == ',' && isDigit(at(k+1)) {
			b.WriteString(string(rs[k+1 : k+4]))
			k += 4
		}
	}
	if at(k) == '.' && isDigit(at(k+1)) {
		b.WriteRune('.')
		k++
		for k < len(rs) && isDigit(rs[k]) {
			b.WriteRune(rs[k])
			k++
		}
	}
	if e := at(k); (e == 'e' || e == 'E') && (isDigit(at(k+1)) || (at(k+1) == '+' || at(k+1) == '-') && isDigit(at(k+2))) {
		b.WriteRune('e')
		b.WriteRune(at(k + 1))
		k += 2
		for k < len(rs) && isDigit(rs[k]) {
			b.WriteRune(rs[k])
			k++
		}
	}
	t := tok(tNum, k)
	t.num, _ = strconv.ParseFloat(b.String(), 64)
	if math.IsInf(t.num, 0) {
		t.err = errTooLarge
	}
	return t
}

func digitOK(r rune, base int) bool {
	v, err := strconv.ParseUint(string(r), base, 8)
	return err == nil && int(v) < base
}

// validGroups reports whether rs[k:] continues a number with ",ddd" groups, each exactly
// three digits.
func validGroups(rs []rune, k int) bool {
	groups := 0
	for k < len(rs) && rs[k] == ',' && k+1 < len(rs) && isDigit(rs[k+1]) {
		e := k + 1
		for e < len(rs) && isDigit(rs[e]) {
			e++
		}
		if e-k-1 != 3 {
			return false
		}
		k = e
		groups++
	}
	return groups > 0
}

// ampm reads an optional "am"/"pm" (one space allowed before it) at rs[k] and converts
// hour h to 24-hour time.
func ampm(rs []rune, k, h int) (int, int, bool) {
	if k < len(rs) && rs[k] == ' ' {
		k++
	}
	if k+2 > len(rs) || h < 1 || h > 12 {
		return h, k, false
	}
	if k+2 < len(rs) && isWordRune(rs[k+2]) {
		return h, k, false
	}
	switch strings.ToLower(string(rs[k : k+2])) {
	case "am":
		return h % 12, k + 2, true
	case "pm":
		return h%12 + 12, k + 2, true
	}
	return h, k, false
}

// mergePhrases joins runs of space-separated words that name one thing: sq ft, New York,
// divided by.
func mergePhrases(rs []rune, toks []*token) []*token {
	out := make([]*token, 0, len(toks))
	for i := 0; i < len(toks); {
		merged := false
		for n := min(maxPhraseWords, len(toks)-i); n >= 2 && !merged; n-- {
			ws := toks[i : i+n]
			key, ok := phraseKey(rs, ws)
			if !ok || !phrases[key] {
				continue
			}
			t := &token{kind: tWord, low: key, start: ws[0].start, end: ws[n-1].end}
			texts := make([]string, n)
			for k, w := range ws {
				texts[k] = w.text
				t.parts = append(t.parts, [2]int{w.start, w.end})
			}
			t.text = strings.Join(texts, " ")
			out = append(out, t)
			i += n
			merged = true
		}
		if !merged {
			out = append(out, toks[i])
			i++
		}
	}
	return out
}

func phraseKey(rs []rune, ws []*token) (string, bool) {
	parts := make([]string, len(ws))
	for k, w := range ws {
		if w.kind != tWord {
			return "", false
		}
		if k > 0 && strings.TrimSpace(string(rs[ws[k-1].end:w.start])) != "" || k > 0 && ws[k-1].end == w.start {
			return "", false
		}
		parts[k] = w.low
	}
	return strings.Join(parts, " "), true
}
