package tui

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
)

// vimMode is the mode vim keys are in.
type vimMode uint8

const (
	vimNormal vimMode = iota
	vimInsert
	vimVisual
	vimVisualLine
	vimCommand // typing a ":" command
)

var vimModeNames = [...]string{
	vimNormal: "NORMAL", vimInsert: "INSERT", vimVisual: "VISUAL", vimVisualLine: "V-LINE", vimCommand: "COMMAND",
}

// register is vim's unnamed register: the text the last delete, change or yank took.
type register struct {
	text     string
	linewise bool
}

// vim is the state of vim keys. The model holds one only when vim keys are on.
type vim struct {
	mode vimMode
	// keys holds the Normal or Visual command typed so far, one token per key ("2", "d").
	// parse reads the count, the pending operator and the motion from it.
	keys    []string
	reg     register
	anchor  pos                      // the end of a Visual selection the cursor does not move
	cmdline []rune                   // the ":" command being typed
	find    struct{ key, ch string } // the last f F t T, for ; and ,

	rec       []tea.KeyMsg // keys of the change being typed, nil when no change is
	dot       []tea.KeyMsg // keys of the last change, replayed by .
	replaying bool
}

// span is the text an operator acts on: runes from a up to b, or whole rows a.row to b.row.
type span struct {
	a, b     pos
	linewise bool
}

// cols returns the rune columns [from, to) of row that s covers; a to past the end of the line
// means the line break is covered too. A nil span covers nothing.
func (s *span) cols(row int, line []rune) (from, to int) {
	if s == nil || row < s.a.row || row > s.b.row {
		return 0, 0
	}
	if s.linewise {
		return 0, len(line) + 1
	}
	to = len(line) + 1
	if row == s.a.row {
		from = s.a.col
	}
	if row == s.b.row {
		to = s.b.col
	}
	return from, to
}

// ---- motions ----

type motionKind uint8

const (
	exclusive motionKind = iota // an operator stops before the target
	inclusive                   // an operator takes the target grapheme too
	linewise                    // an operator takes whole lines
)

// motionArg is what a motion reads besides the cursor: its count (0 when none was typed), the
// character f F t T search for, and whether ; or , repeats that search.
type motionArg struct {
	n      int
	ch     string
	repeat bool
}

// A motion returns where it moves from p; ok is false when it cannot move.
type motion struct {
	fn        func(e *Editor, p pos, a motionArg) (q pos, ok bool)
	kind      motionKind
	needsChar bool // f F t T read a character
	vertical  bool // j k keep the preferred display column
	toEOL     bool // $ keeps later j and k at line ends
}

var motions = map[string]motion{
	"h":           {fn: charLeft},
	"<left>":      {fn: charLeft},
	"<backspace>": {fn: charLeft},
	"l":           {fn: charRight},
	"<right>":     {fn: charRight},
	" ":           {fn: charRight},
	"j":           {fn: lineDown, kind: linewise, vertical: true},
	"<down>":      {fn: lineDown, kind: linewise, vertical: true},
	"k":           {fn: lineUp, kind: linewise, vertical: true},
	"<up>":        {fn: lineUp, kind: linewise, vertical: true},
	"+":           {fn: lineStartBy(1), kind: linewise},
	"<enter>":     {fn: lineStartBy(1), kind: linewise},
	"-":           {fn: lineStartBy(-1), kind: linewise},
	"w":           {fn: wordForward(false)},
	"W":           {fn: wordForward(true)},
	"b":           {fn: wordBackward(false)},
	"B":           {fn: wordBackward(true)},
	"e":           {fn: wordEnd(false), kind: inclusive},
	"E":           {fn: wordEnd(true), kind: inclusive},
	"0":           {fn: lineStart},
	"<home>":      {fn: lineStart},
	"^":           {fn: lineFirstNonBlank},
	"$":           {fn: lineEnd, kind: inclusive, toEOL: true},
	"<end>":       {fn: lineEnd, kind: inclusive, toEOL: true},
	"gg":          {fn: gotoLine(false), kind: linewise},
	"G":           {fn: gotoLine(true), kind: linewise},
	"f":           {fn: findChar(true, false), kind: inclusive, needsChar: true},
	"t":           {fn: findChar(true, true), kind: inclusive, needsChar: true},
	"F":           {fn: findChar(false, false), needsChar: true},
	"T":           {fn: findChar(false, true), needsChar: true},
	"}":           {fn: paragraphForward},
	"{":           {fn: paragraphBackward},
}

func count1(n int) int { return max(n, 1) }

func charLeft(e *Editor, p pos, a motionArg) (pos, bool) {
	for range count1(a.n) {
		if p.col == 0 {
			break
		}
		p.col = prevBoundary(e.lines[p.row], p.col)
	}
	return p, true
}

// charRight may reach the end of the line, so dl and x take the last grapheme; Normal mode
// then steps the cursor back onto it.
func charRight(e *Editor, p pos, a motionArg) (pos, bool) {
	line := e.lines[p.row]
	for range count1(a.n) {
		if p.col >= len(line) {
			break
		}
		p.col = nextBoundary(line, p.col)
	}
	return p, true
}

// lineDown and lineUp only pick the row; moving the cursor keeps the preferred column.
func lineDown(e *Editor, p pos, a motionArg) (pos, bool) {
	r := min(p.row+count1(a.n), len(e.lines)-1)
	return pos{r, 0}, r != p.row
}

func lineUp(_ *Editor, p pos, a motionArg) (pos, bool) {
	r := max(p.row-count1(a.n), 0)
	return pos{r, 0}, r != p.row
}

func lineStartBy(dir int) func(*Editor, pos, motionArg) (pos, bool) {
	return func(e *Editor, p pos, a motionArg) (pos, bool) {
		r := clamp(p.row+dir*count1(a.n), 0, len(e.lines)-1)
		return pos{r, firstNonBlank(e.lines[r])}, r != p.row
	}
}

func lineStart(_ *Editor, p pos, _ motionArg) (pos, bool) { return pos{p.row, 0}, true }

func lineFirstNonBlank(e *Editor, p pos, _ motionArg) (pos, bool) {
	return pos{p.row, firstNonBlank(e.lines[p.row])}, true
}

// lineEnd goes to the last grapheme of the line count-1 lines down.
func lineEnd(e *Editor, p pos, a motionArg) (pos, bool) {
	r := min(p.row+count1(a.n)-1, len(e.lines)-1)
	line := e.lines[r]
	return pos{r, prevBoundary(line, len(line))}, true
}

// gotoLine goes to line n (gg and G with a count), else to the first or the last line.
func gotoLine(last bool) func(*Editor, pos, motionArg) (pos, bool) {
	return func(e *Editor, _ pos, a motionArg) (pos, bool) {
		r := 0
		switch {
		case a.n > 0:
			r = min(a.n, len(e.lines)) - 1
		case last:
			r = len(e.lines) - 1
		}
		return pos{r, firstNonBlank(e.lines[r])}, true
	}
}

// firstNonBlank returns the column of the first non-blank grapheme, or len(line) when none.
func firstNonBlank(line []rune) int {
	for c := range clusters(line) {
		if !unicode.IsSpace(line[c.start]) {
			return c.start
		}
	}
	return len(line)
}

// Character classes for word motions; W B E and iW aW see only blank and non-blank.
const (
	clsBlank = iota
	clsPunct
	clsWord
)

// charClass classifies the grapheme at p; a line end counts as blank.
func charClass(lines [][]rune, p pos, big bool) int {
	line := lines[p.row]
	switch {
	case p.col >= len(line) || unicode.IsSpace(line[p.col]):
		return clsBlank
	case big || isWordRune(line[p.col]):
		return clsWord
	}
	return clsPunct
}

// stepForward returns the next grapheme position, which may be a line end; it reports false at
// the end of the buffer.
func stepForward(lines [][]rune, p pos) (pos, bool) {
	switch {
	case p.col < len(lines[p.row]):
		return pos{p.row, nextBoundary(lines[p.row], p.col)}, true
	case p.row < len(lines)-1:
		return pos{p.row + 1, 0}, true
	}
	return p, false
}

// stepBack returns the previous grapheme position, or the previous line's end; p at the start
// of the buffer stays.
func stepBack(lines [][]rune, p pos) pos {
	switch {
	case p.col > 0:
		return pos{p.row, prevBoundary(lines[p.row], p.col)}
	case p.row > 0:
		return pos{p.row - 1, len(lines[p.row-1])}
	}
	return p
}

// wordForward is w and W: the start of the next word, where an empty line counts as a word.
func wordForward(big bool) func(*Editor, pos, motionArg) (pos, bool) {
	return func(e *Editor, p pos, a motionArg) (pos, bool) {
		lines := e.lines
		for range count1(a.n) {
			if c := charClass(lines, p, big); c != clsBlank {
				for p.col < len(lines[p.row]) && charClass(lines, p, big) == c {
					p.col = nextBoundary(lines[p.row], p.col)
				}
			}
			for charClass(lines, p, big) == clsBlank {
				if p.col < len(lines[p.row]) {
					p.col = nextBoundary(lines[p.row], p.col)
					continue
				}
				if p.row == len(lines)-1 {
					return p, true
				}
				p = pos{p.row + 1, 0}
				if len(lines[p.row]) == 0 {
					break
				}
			}
		}
		return p, true
	}
}

// wordBackward is b and B: the start of the previous word.
func wordBackward(big bool) func(*Editor, pos, motionArg) (pos, bool) {
	return func(e *Editor, p pos, a motionArg) (pos, bool) {
		lines := e.lines
		for range count1(a.n) {
			p = stepBack(lines, p)
			for charClass(lines, p, big) == clsBlank && len(lines[p.row]) > 0 && p != (pos{}) {
				p = stepBack(lines, p)
			}
			c := charClass(lines, p, big)
			if c == clsBlank {
				continue // an empty line or the start of the buffer
			}
			for p.col > 0 {
				q := pos{p.row, prevBoundary(lines[p.row], p.col)}
				if charClass(lines, q, big) != c {
					break
				}
				p = q
			}
		}
		return p, true
	}
}

// wordEnd is e and E: the last grapheme of the next word.
func wordEnd(big bool) func(*Editor, pos, motionArg) (pos, bool) {
	return func(e *Editor, p pos, a motionArg) (pos, bool) {
		for range count1(a.n) {
			p = wordEndFrom(e.lines, p, big, false)
		}
		return p, true
	}
}

// wordEndFrom returns the last grapheme of the word after p, or of the word p is in when stay
// is set (cw). At the end of the buffer it returns p.
func wordEndFrom(lines [][]rune, p pos, big, stay bool) pos {
	start := p
	if !stay {
		var ok bool
		if p, ok = stepForward(lines, p); !ok {
			return start
		}
		for charClass(lines, p, big) == clsBlank {
			if p, ok = stepForward(lines, p); !ok {
				return start
			}
		}
	}
	c, line := charClass(lines, p, big), lines[p.row]
	for {
		next := nextBoundary(line, p.col)
		if next >= len(line) || charClass(lines, pos{p.row, next}, big) != c {
			return p
		}
		p.col = next
	}
}

// findChar is f F t T: the nth occurrence of a character in the line, or the grapheme before
// (after) it for t (T). Repeated by ; a t skips the match right next to the cursor, so it moves on.
func findChar(forward, till bool) func(*Editor, pos, motionArg) (pos, bool) {
	step := 1
	if !forward {
		step = -1
	}
	return func(e *Editor, p pos, a motionArg) (pos, bool) {
		line := e.lines[p.row]
		cs := slices.Collect(clusters(line))
		i := slices.IndexFunc(cs, func(c cluster) bool { return c.start == p.col })
		if i < 0 {
			i = len(cs)
		}
		if till && a.repeat {
			i += step
		}
		for range count1(a.n) {
			for i += step; i >= 0 && i < len(cs) && string(line[cs[i].start:cs[i].end]) != a.ch; i += step {
			}
			if i < 0 || i >= len(cs) {
				return p, false
			}
		}
		if till {
			i -= step
		}
		return pos{p.row, cs[i].start}, true
	}
}

// isBlankLine reports whether a line holds only white space; blank lines separate blocks.
func isBlankLine(line []rune) bool {
	return !slices.ContainsFunc(line, func(r rune) bool { return !unicode.IsSpace(r) })
}

// paragraphForward is }: the next blank line after a block, or the end of the buffer.
func paragraphForward(e *Editor, p pos, a motionArg) (pos, bool) {
	lines, r, last := e.lines, p.row, len(e.lines)-1
	for range count1(a.n) {
		for r < last && isBlankLine(lines[r]) {
			r++
		}
		for r < last && !isBlankLine(lines[r]) {
			r++
		}
	}
	if isBlankLine(lines[r]) {
		return pos{r, 0}, true
	}
	return pos{r, len(lines[r])}, true
}

// paragraphBackward is {: the previous blank line before a block, or the start of the buffer.
func paragraphBackward(e *Editor, p pos, a motionArg) (pos, bool) {
	lines, r := e.lines, p.row
	for range count1(a.n) {
		for r > 0 && isBlankLine(lines[r]) {
			r--
		}
		for r > 0 && !isBlankLine(lines[r]) {
			r--
		}
	}
	return pos{r, 0}, true
}

// motionSpan is the text an operator takes for a motion from p to q.
func motionSpan(e *Editor, p, q pos, kind motionKind) span {
	a, b := p, q
	if b.before(a) {
		a, b = b, a
	}
	switch kind {
	case linewise:
		return span{a, b, true}
	case inclusive:
		b.col = nextBoundary(e.lines[b.row], b.col)
	case exclusive:
		// An exclusive motion that ends at the start of a later line stops at the end of the line
		// before; from at or before the first non-blank it takes whole lines (:h exclusive-linewise).
		if b.row > a.row && b.col == 0 {
			b = pos{b.row - 1, len(e.lines[b.row-1])}
			if a.col <= firstNonBlank(e.lines[a.row]) {
				return span{a, b, true}
			}
		}
	}
	return span{a: a, b: b}
}

// lastWordEnd pulls back q, where an operator's w crossed onto a later line, to the end of the
// last word it moved over: dw on the last word of a line does not join the next line.
func lastWordEnd(lines [][]rune, p, q pos) pos {
	for p.before(q) {
		r := stepBack(lines, q)
		if charClass(lines, r, false) != clsBlank {
			return q
		}
		q = r
	}
	return pos{p.row, len(lines[p.row])} // only blanks: take them to the line end
}

// ---- text objects ----

// A textObject returns the span of the object at p; n is the count, 0 when none was typed.
type textObject func(e *Editor, p pos, n int) (span, bool)

var textObjects = map[string]textObject{
	"iw": wordObject(false, false),
	"aw": wordObject(true, false),
	"iW": wordObject(false, true),
	"aW": wordObject(true, true),
	"ip": paragraphObject(false),
	"ap": paragraphObject(true),
}

func wordObject(around, big bool) textObject {
	return func(e *Editor, p pos, n int) (span, bool) {
		line := e.lines[p.row]
		cs := slices.Collect(clusters(line))
		if len(cs) == 0 {
			return span{}, false
		}
		i := slices.IndexFunc(cs, func(c cluster) bool { return c.end > p.col })
		if i < 0 {
			i = len(cs) - 1
		}
		class := func(j int) int { return charClass(e.lines, pos{p.row, cs[j].start}, big) }
		from, to := runObject(len(cs), i, count1(n), around, class)
		return span{a: pos{p.row, cs[from].start}, b: pos{p.row, cs[to].end}}, true
	}
}

func paragraphObject(around bool) textObject {
	return func(e *Editor, p pos, n int) (span, bool) {
		class := func(r int) int {
			if isBlankLine(e.lines[r]) {
				return clsBlank
			}
			return clsWord
		}
		from, to := runObject(len(e.lines), p.row, count1(n), around, class)
		return span{pos{from, 0}, pos{to, 0}, true}, true
	}
}

// runObject selects runs of items of equal class around item i of n items, returning the
// first and last item. An inner object takes count runs. An "a" object takes count units of a
// run plus the run after it (blank after a word, a word after blank), and when no blank run
// follows a word it takes the blank run before instead: vim's iw aw ip ap.
func runObject(n, i, count int, around bool, class func(int) int) (from, to int) {
	runEnd := func(j int) int {
		c := class(j)
		for j < n-1 && class(j+1) == c {
			j++
		}
		return j
	}
	from, to = i, runEnd(i)
	for from > 0 && class(from-1) == class(i) {
		from--
	}
	if !around {
		for k := 1; k < count && to < n-1; k++ {
			to = runEnd(to + 1)
		}
		return from, to
	}
	onBlank := class(i) == clsBlank
	paired := false
	for k := range count {
		if k > 0 {
			if to == n-1 {
				break
			}
			to = runEnd(to + 1)
		}
		paired = to < n-1 && (class(to+1) == clsBlank) != onBlank
		if paired {
			to = runEnd(to + 1)
		}
	}
	if !paired && !onBlank {
		for from > 0 && class(from-1) == clsBlank {
			from--
		}
	}
	return from, to
}

// ---- operators ----

var operators = map[string]func(m *model, s span){
	"d": opDelete,
	"c": opChange,
	"y": opYank,
}

// visualOperators maps Visual mode keys to the operator they apply to the selection; lines
// makes it take whole lines even in charwise Visual mode.
var visualOperators = map[string]struct {
	op    string
	lines bool
}{
	"d": {"d", false}, "x": {"d", false}, "<delete>": {"d", false}, "X": {"d", true}, "D": {"d", true},
	"y": {"y", false}, "Y": {"y", true},
	"c": {"c", false}, "s": {"c", false}, "C": {"c", true}, "S": {"c", true}, "R": {"c", true},
}

// yank puts the text of s in the register; an empty charwise span leaves it alone.
func (m *model) yank(s span) {
	e := m.ed
	switch {
	case s.linewise:
		end := pos{s.b.row, len(e.lines[s.b.row])}
		m.vim.reg = register{e.Slice(pos{s.a.row, 0}, end), true}
	case s.a != s.b:
		m.vim.reg = register{e.Slice(s.a, s.b), false}
	}
}

func opYank(m *model, s span) {
	m.yank(s)
	e := m.ed
	if !s.linewise {
		e.SetCursor(s.a)
	} else if row, _ := e.Cursor(); row != s.a.row {
		e.vmove(s.a.row - row)
	}
}

func opDelete(m *model, s span) {
	m.yank(s)
	e := m.ed
	if !s.linewise {
		e.Replace(s.a, s.b, "")
		return
	}
	endOf := func(r int) pos { return pos{r, len(e.lines[r])} }
	switch {
	case s.b.row < len(e.lines)-1:
		e.Replace(pos{s.a.row, 0}, pos{s.b.row + 1, 0}, "")
	case s.a.row > 0: // the last lines: take the line break before them
		e.Replace(endOf(s.a.row-1), endOf(s.b.row), "")
	default:
		e.Replace(pos{}, endOf(s.b.row), "")
	}
	r := min(s.a.row, len(e.lines)-1)
	e.SetCursor(pos{r, firstNonBlank(e.lines[r])})
}

// opChange deletes s, leaving one empty line for whole lines, and starts Insert mode there.
func opChange(m *model, s span) {
	m.yank(s)
	e := m.ed
	if s.linewise {
		s.a.col, s.b.col = 0, len(e.lines[s.b.row])
	}
	e.Replace(s.a, s.b, "")
	m.vim.mode = vimInsert
}

// ---- commands ----

// command is a key that acts on its own; n is its count, 0 when none was typed.
type command struct {
	run       func(m *model, n int, ch string)
	needsChar bool // r reads a character
	change    bool // edits the text, so . repeats it
}

var normalCommands = map[string]command{
	"i":        {run: insertAt(func(_ []rune, col int) int { return col }), change: true},
	"a":        {run: insertAt(nextBoundary), change: true},
	"I":        {run: insertAt(func(line []rune, _ int) int { return firstNonBlank(line) }), change: true},
	"A":        {run: insertAt(func(line []rune, _ int) int { return len(line) }), change: true},
	"o":        {run: openBelow, change: true},
	"O":        {run: openAbove, change: true},
	"p":        {run: put(true), change: true},
	"P":        {run: put(false), change: true},
	"~":        {run: toggleCase, change: true},
	"J":        {run: joinLines, change: true},
	"r":        {run: replaceChars, needsChar: true, change: true},
	"u":        {run: undo},
	"<ctrl+r>": {run: redo},
	"v":        {run: visual(vimVisual)},
	"V":        {run: visual(vimVisualLine)},
	":":        {run: func(m *model, _ int, _ string) { m.vim.mode, m.vim.cmdline = vimCommand, nil }},
	"<pgup>":   {run: func(m *model, _ int, _ string) { m.ed.PageUp(m.lay.editH) }},
	"<pgdown>": {run: func(m *model, _ int, _ string) { m.ed.PageDown(m.lay.editH) }},
}

func init() {
	// . replays keys through the parser that reads normalCommands, so it joins once that exists.
	normalCommands["."] = command{run: repeatChange}
}

var visualCommands = map[string]command{
	"o":        {run: swapEnds},
	"v":        {run: visual(vimVisual)},
	"V":        {run: visual(vimVisualLine)},
	"<esc>":    {run: func(m *model, _ int, _ string) { m.vim.mode = vimNormal }},
	":":        normalCommands[":"], // no '<,'> range: the command line leaves Visual mode
	"<pgup>":   normalCommands["<pgup>"],
	"<pgdown>": normalCommands["<pgdown>"],
}

// normalAliases are Normal mode keys that stand for an operator and a motion.
var normalAliases = map[string][]string{
	"x": {"d", "l"}, "<delete>": {"d", "l"}, "X": {"d", "h"}, "D": {"d", "$"}, "C": {"c", "$"},
	"s": {"c", "l"}, "S": {"c", "c"}, "Y": {"y", "y"},
}

func insertAt(col func(line []rune, col int) int) func(*model, int, string) {
	return func(m *model, _ int, _ string) {
		e := m.ed
		row, c := e.Cursor()
		e.SetCursor(pos{row, col(e.lines[row], c)})
		m.vim.mode = vimInsert
	}
}

func openBelow(m *model, _ int, _ string) {
	e := m.ed
	row, _ := e.Cursor()
	end := pos{row, len(e.lines[row])}
	e.Replace(end, end, "\n")
	m.vim.mode = vimInsert
}

func openAbove(m *model, _ int, _ string) {
	e := m.ed
	row, _ := e.Cursor()
	e.Replace(pos{row, 0}, pos{row, 0}, "\n")
	e.SetCursor(pos{row, 0})
	m.vim.mode = vimInsert
}

// put inserts the register count times after (p) or before (P) the cursor: whole lines below
// or above the cursor line, else text after or at the cursor.
func put(after bool) func(*model, int, string) {
	return func(m *model, n int, _ string) {
		e, reg := m.ed, m.vim.reg
		row, col := e.Cursor()
		if reg.linewise {
			body := strings.Repeat(reg.text+"\n", count1(n))
			if after {
				end := pos{row, len(e.lines[row])}
				e.Replace(end, end, "\n"+strings.TrimSuffix(body, "\n"))
				row++
			} else {
				e.Replace(pos{row, 0}, pos{row, 0}, body)
			}
			e.SetCursor(pos{row, firstNonBlank(e.lines[row])})
			return
		}
		if reg.text == "" {
			return
		}
		p := pos{row, col}
		if after {
			p.col = nextBoundary(e.lines[row], col)
		}
		text := strings.Repeat(reg.text, count1(n))
		e.Replace(p, p, text)
		if strings.Contains(text, "\n") {
			e.SetCursor(p)
			return
		}
		r, c := e.Cursor() // after the text: step back onto its last grapheme
		e.SetCursor(pos{r, prevBoundary(e.lines[r], c)})
	}
}

// toggleCase is ~: swap the case of count graphemes and move past them.
func toggleCase(m *model, n int, _ string) {
	e := m.ed
	row, col := e.Cursor()
	line := e.lines[row]
	end := col
	for range count1(n) {
		if end >= len(line) {
			break
		}
		end = nextBoundary(line, end)
	}
	rs := slices.Clone(line[col:end])
	for i, r := range rs {
		if unicode.IsUpper(r) {
			rs[i] = unicode.ToLower(r)
		} else {
			rs[i] = unicode.ToUpper(r)
		}
	}
	e.Replace(pos{row, col}, pos{row, end}, string(rs))
}

// joinLines is J: join count lines (at least two), dropping the next line's indent and putting
// one space between unless either side has none to separate.
func joinLines(m *model, n int, _ string) {
	e := m.ed
	for range max(count1(n)-1, 1) {
		row, _ := e.Cursor()
		if row == len(e.lines)-1 {
			return
		}
		line, next := e.lines[row], e.lines[row+1]
		indent := 0
		for indent < len(next) && unicode.IsSpace(next[indent]) {
			indent++
		}
		sep := " "
		if len(line) == 0 || unicode.IsSpace(line[len(line)-1]) || indent == len(next) || next[indent] == ')' {
			sep = ""
		}
		e.Replace(pos{row, len(line)}, pos{row + 1, indent}, sep)
		e.SetCursor(pos{row, len(line)})
	}
}

// replaceChars is r: replace count graphemes with ch, or nothing when fewer remain.
func replaceChars(m *model, n int, ch string) {
	e := m.ed
	row, col := e.Cursor()
	line := e.lines[row]
	end := col
	for range count1(n) {
		if end >= len(line) {
			return
		}
		end = nextBoundary(line, end)
	}
	e.Replace(pos{row, col}, pos{row, end}, strings.Repeat(ch, count1(n)))
	r, c := e.Cursor()
	e.SetCursor(pos{r, prevBoundary(e.lines[r], c)})
}

func undo(m *model, n int, _ string) {
	for range count1(n) {
		if !m.ed.Undo() {
			m.setFlash("already at oldest change")
			return
		}
	}
}

func redo(m *model, n int, _ string) {
	for range count1(n) {
		if !m.ed.Redo() {
			m.setFlash("already at newest change")
			return
		}
	}
}

// visual switches to Visual mode, or back to Normal from the same mode.
func visual(mode vimMode) func(*model, int, string) {
	return func(m *model, _ int, _ string) {
		v := m.vim
		switch v.mode {
		case mode:
			v.mode = vimNormal
		case vimNormal:
			row, col := m.ed.Cursor()
			v.anchor, v.mode = pos{row, col}, mode
		default:
			v.mode = mode
		}
	}
}

func swapEnds(m *model, _ int, _ string) {
	row, col := m.ed.Cursor()
	m.ed.SetCursor(m.vim.anchor)
	m.vim.anchor = pos{row, col}
}

// repeatChange is .: replay the last change, with count replacing the count it was typed with.
func repeatChange(m *model, n int, _ string) {
	v := m.vim
	keys := v.dot
	if n > 0 {
		i := 0
		for i < len(keys) && keys[i].Type == tea.KeyRunes && len(keys[i].Runes) == 1 && unicode.IsDigit(keys[i].Runes[0]) {
			i++
		}
		keys = slices.Concat(runeKeys(strconv.Itoa(n)), keys[i:])
	}
	v.replaying = true
	for _, k := range keys {
		m.vimKey(k)
	}
	v.replaying = false
}

func runeKeys(s string) []tea.KeyMsg {
	keys := make([]tea.KeyMsg, 0, len(s))
	for _, r := range s {
		keys = append(keys, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return keys
}

// ---- ":" commands ----

var exCommands = map[string]func(m *model) tea.Cmd{
	"w":        func(m *model) tea.Cmd { m.saveNow(); return nil },
	"q":        (*model).quit,
	"wq":       (*model).writeQuit,
	"x":        (*model).writeQuit,
	"q!":       func(*model) tea.Cmd { return tea.Quit },
	"rates":    (*model).refreshRates,
	"help":     func(m *model) tea.Cmd { m.openHelp(); return nil },
	"settings": func(m *model) tea.Cmd { m.openDrawer(); return nil },
	"set":      func(m *model) tea.Cmd { m.openDrawer(); return nil },
}

func (m *model) writeQuit() tea.Cmd {
	if err := m.save(); err != nil {
		m.setFlash("save failed: " + err.Error())
		return nil
	}
	return tea.Quit
}

// exCommand runs a ":" command line: a command name or a line number.
func (m *model) exCommand(line string) tea.Cmd {
	s := strings.TrimSpace(line)
	if s == "" {
		return nil
	}
	if n, err := strconv.Atoi(s); err == nil {
		e := m.ed
		r := clamp(n-1, 0, len(e.lines)-1)
		e.SetCursor(pos{r, firstNonBlank(e.lines[r])})
		return nil
	}
	if run, ok := exCommands[s]; ok {
		return run(m)
	}
	m.setFlash("not a command: " + s)
	return nil
}

// ---- key handling ----

// action is one parsed Normal or Visual mode command.
type action struct {
	count  int // 0 when none was typed
	cmd    *command
	op     string // d c y
	double bool   // dd cc yy
	lines  bool   // a Visual operator that takes whole lines
	obj    string // text object: iw aw iW aW ip ap
	key    string // motion
	arg    string // the character f F t T r read
	repeat bool   // ; or , repeating the last f F t T
}

func (a action) isChange() bool {
	return a.op == "d" || a.op == "c" || a.cmd != nil && a.cmd.change
}

type parseState uint8

const (
	parseMore parseState = iota // the keys so far start a command
	parseDone
	parseBad
)

const maxCount = 99999

// parse reads v.keys as one command:
//
//	[count] command [char]
//	[count] operator [count] (operator | motion [char] | text object)   (Normal mode)
//	[count] (operator | text object)                                    (Visual mode)
//	[count] motion [char]
func (v *vim) parse() (action, parseState) {
	keys, i := v.keys, 0
	visualMode := v.mode != vimNormal
	readCount := func() int {
		n := 0
		for i < len(keys) && len(keys[i]) == 1 && keys[i][0] >= '0' && keys[i][0] <= '9' && (n > 0 || keys[i] != "0") {
			n = min(n*10+int(keys[i][0]-'0'), maxCount)
			i++
		}
		return n
	}
	// readKey returns the next key, joined with the one after it for g (gg).
	readKey := func() (string, bool) {
		if i >= len(keys) {
			return "", false
		}
		k := keys[i]
		i++
		if k == "g" {
			if i >= len(keys) {
				return "", false
			}
			k += keys[i]
			i++
		}
		return k, true
	}
	readChar := func() (string, parseState) {
		if i >= len(keys) {
			return "", parseMore
		}
		k := keys[i]
		i++
		if isSpecialKey(k) {
			return "", parseBad
		}
		return k, parseDone
	}

	var a action
	a.count = readCount()
	k, ok := readKey()
	if !ok {
		return a, parseMore
	}
	if exp, ok := normalAliases[k]; ok && !visualMode {
		keys = slices.Concat(keys[:i-1], exp, keys[i:])
		k = exp[0]
	}
	cmds := normalCommands
	if visualMode {
		cmds = visualCommands
	}
	if c, ok := cmds[k]; ok {
		a.cmd = &c
		if c.needsChar {
			ch, st := readChar()
			a.arg = ch
			return a, st
		}
		return a, parseDone
	}
	if vo, ok := visualOperators[k]; ok && visualMode {
		a.op, a.lines = vo.op, vo.lines
		return a, parseDone
	}
	if _, ok := operators[k]; ok && !visualMode {
		a.op = k
		if n := readCount(); n > 0 {
			a.count = min(count1(a.count)*n, maxCount)
		}
		if k, ok = readKey(); !ok {
			return a, parseMore
		}
		if k == a.op {
			a.double = true
			return a, parseDone
		}
	}
	if (k == "i" || k == "a") && (visualMode || a.op != "") {
		ch, st := readChar()
		if st != parseDone {
			return a, st
		}
		if a.obj = k + ch; textObjects[a.obj] == nil {
			return a, parseBad
		}
		return a, parseDone
	}
	if k == ";" || k == "," {
		if v.find.key == "" {
			return a, parseBad
		}
		a.key, a.arg, a.repeat = v.find.key, v.find.ch, true
		if k == "," {
			a.key = swapCase(a.key)
		}
		return a, parseDone
	}
	mo, ok := motions[k]
	if !ok {
		return a, parseBad
	}
	a.key = k
	if mo.needsChar {
		ch, st := readChar()
		a.arg = ch
		return a, st
	}
	return a, parseDone
}

func swapCase(s string) string {
	if up := strings.ToUpper(s); up != s {
		return up
	}
	return strings.ToLower(s)
}

// keyToken names a key for the parser: the text of a character key, else "<name>".
func keyToken(k tea.KeyMsg) string {
	switch k.Type {
	case tea.KeyRunes:
		return string(k.Runes)
	case tea.KeySpace:
		return " "
	}
	return "<" + k.String() + ">"
}

// isSpecialKey reports whether a token names a key that types no character.
func isSpecialKey(tok string) bool { return len(tok) > 2 && tok[0] == '<' && tok[len(tok)-1] == '>' }

// vimKey handles a key with vim keys on.
//
// A terminal sends esc and a quickly following key in one read, which Bubble Tea reports as
// alt+key; like vim, that is esc, then the key. Bubble Tea also delivers a burst of typed
// characters ("yyp") as one message, so it is fed one grapheme at a time until a key enters
// Insert mode, which types the rest.
func (m *model) vimKey(k tea.KeyMsg) tea.Cmd {
	if k.Alt && (k.Type == tea.KeyRunes || k.Type == tea.KeySpace) && !k.Paste {
		esc := m.vimStep(tea.KeyMsg{Type: tea.KeyEscape})
		k.Alt = false
		return tea.Batch(esc, m.vimKey(k))
	}
	if k.Type != tea.KeyRunes || k.Paste || len(k.Runes) <= 1 {
		return m.vimStep(k)
	}
	var cmds []tea.Cmd
	rs := k.Runes
	for len(rs) > 0 && m.vim.mode != vimInsert {
		n := len(rs)
		for c := range clusters(rs) {
			n = c.end
			break
		}
		cmds = append(cmds, m.vimStep(tea.KeyMsg{Type: tea.KeyRunes, Runes: rs[:n]}))
		rs = rs[n:]
	}
	if len(rs) > 0 {
		cmds = append(cmds, m.vimStep(tea.KeyMsg{Type: tea.KeyRunes, Runes: rs}))
	}
	return tea.Batch(cmds...)
}

func (m *model) vimStep(k tea.KeyMsg) tea.Cmd {
	v, e := m.vim, m.ed
	switch {
	case v.mode == vimInsert:
		return m.insertKey(k)
	case v.mode == vimCommand:
		return m.commandLineKey(k)
	case k.Paste: // pasted text is text, not commands
		v.keys, v.rec, v.mode = nil, nil, vimNormal
		e.Paste(string(k.Runes))
		e.ontoChar()
		return nil
	}
	normal := v.mode == vimNormal
	if normal && !v.replaying {
		v.rec = append(v.rec, k)
	}
	v.keys = append(v.keys, keyToken(k))
	a, st := v.parse()
	if st == parseMore {
		return nil
	}
	v.keys = nil
	if st == parseBad {
		v.rec = nil
		return nil
	}
	e.BeginChange()
	if normal {
		m.runNormal(a)
	} else {
		m.runVisual(a)
	}
	if v.mode != vimInsert {
		e.EndChange()
		e.ontoChar()
	}
	if normal && !v.replaying {
		switch {
		case !a.isChange():
			v.rec = nil
		case v.mode != vimInsert:
			v.dot, v.rec = v.rec, nil
		} // a change that entered Insert mode records until esc
	}
	return nil
}

func (m *model) runNormal(a action) {
	e := m.ed
	row, col := e.Cursor()
	p := pos{row, col}
	switch {
	case a.cmd != nil:
		a.cmd.run(m, a.count, a.arg)
	case a.op != "":
		if s, ok := m.operatorSpan(a, p); ok {
			operators[a.op](m, s)
		}
	default:
		if mo, q, ok := m.runMotion(a, p); ok {
			m.moveCursor(mo, p, q)
		}
	}
}

func (m *model) runVisual(a action) {
	v, e := m.vim, m.ed
	row, col := e.Cursor()
	p := pos{row, col}
	switch {
	case a.cmd != nil:
		a.cmd.run(m, a.count, a.arg)
	case a.obj != "":
		s, ok := textObjects[a.obj](e, p, a.count)
		if !ok {
			return
		}
		if s.linewise {
			v.mode, v.anchor = vimVisualLine, pos{s.a.row, 0}
			e.SetCursor(pos{s.b.row, 0})
			return
		}
		v.anchor = s.a
		e.SetCursor(pos{s.b.row, prevBoundary(e.lines[s.b.row], s.b.col)})
	case a.op != "":
		s := m.selection(a.lines)
		v.mode = vimNormal
		operators[a.op](m, s)
	default:
		if mo, q, ok := m.runMotion(a, p); ok {
			m.moveCursor(mo, p, q)
		}
	}
}

// runMotion runs the motion of a from p, remembering an f F t T for ; and ,.
func (m *model) runMotion(a action, p pos) (motion, pos, bool) {
	mo := motions[a.key]
	if mo.needsChar && !a.repeat {
		m.vim.find.key, m.vim.find.ch = a.key, a.arg
	}
	q, ok := mo.fn(m.ed, p, motionArg{a.count, a.arg, a.repeat})
	return mo, q, ok
}

func (m *model) moveCursor(mo motion, p, q pos) {
	e := m.ed
	if mo.vertical {
		e.vmove(q.row - p.row)
	} else {
		e.SetCursor(q)
	}
	if mo.toEOL {
		e.want = math.MaxInt
	}
}

// operatorSpan is the text the operator of a takes from p.
func (m *model) operatorSpan(a action, p pos) (span, bool) {
	e := m.ed
	big := a.key == "W"
	switch {
	case a.double:
		last := min(p.row+count1(a.count)-1, len(e.lines)-1)
		return span{pos{p.row, 0}, pos{last, 0}, true}, true
	case a.obj != "":
		return textObjects[a.obj](e, p, a.count)
	case a.op == "c" && (a.key == "w" || big) && charClass(e.lines, p, big) != clsBlank:
		// cw changes to the end of the word like ce, starting with the word under the cursor
		q := wordEndFrom(e.lines, p, big, true)
		for range count1(a.count) - 1 {
			q = wordEndFrom(e.lines, q, big, false)
		}
		return motionSpan(e, p, q, inclusive), true
	}
	mo, q, ok := m.runMotion(a, p)
	if !ok {
		return span{}, false
	}
	if (a.key == "w" || big) && q.row > p.row {
		q = lastWordEnd(e.lines, p, q)
	}
	return motionSpan(e, p, q, mo.kind), true
}

// selection is the span of the Visual selection, inclusive of the grapheme under its end;
// lines makes it whole lines.
func (m *model) selection(lines bool) span {
	v, e := m.vim, m.ed
	row, col := e.Cursor()
	a, b := v.anchor, pos{row, col}
	if b.before(a) {
		a, b = b, a
	}
	if lines || v.mode == vimVisualLine {
		return span{a, b, true}
	}
	switch line := e.lines[b.row]; {
	case b.col < len(line):
		b.col = nextBoundary(line, b.col)
	case b.row < len(e.lines)-1: // an empty line: select its line break
		b = pos{b.row + 1, 0}
	}
	return span{a: a, b: b}
}

// visualSpan is the selection to highlight, or nil outside Visual mode.
func (m *model) visualSpan() *span {
	if m.vim == nil || (m.vim.mode != vimVisual && m.vim.mode != vimVisualLine) {
		return nil
	}
	s := m.selection(false)
	return &s
}

// insertKey edits like the editor without vim keys; esc goes back to Normal mode.
func (m *model) insertKey(k tea.KeyMsg) tea.Cmd {
	v, e := m.vim, m.ed
	record := v.rec != nil && !v.replaying
	if k.Type != tea.KeyEscape {
		if record {
			v.rec = append(v.rec, k)
		}
		return m.editKey(k)
	}
	if record {
		v.dot, v.rec = append(v.rec, k), nil
	}
	v.mode = vimNormal
	e.EndChange()
	if _, col := e.Cursor(); col > 0 {
		e.Left()
	}
	return nil
}

func (m *model) commandLineKey(k tea.KeyMsg) tea.Cmd {
	v := m.vim
	switch k.String() {
	case "esc":
		v.mode = vimNormal
	case "enter":
		line := string(v.cmdline)
		v.mode, v.cmdline = vimNormal, nil
		return m.exCommand(line)
	case "backspace", "ctrl+h":
		if len(v.cmdline) == 0 {
			v.mode = vimNormal
		} else {
			v.cmdline = v.cmdline[:prevBoundary(v.cmdline, len(v.cmdline))]
		}
	case " ":
		v.cmdline = append(v.cmdline, ' ')
	default:
		if k.Type == tea.KeyRunes {
			v.cmdline = append(v.cmdline, k.Runes...)
		}
	}
	return nil
}

// ---- status ----

var vimHints = map[vimMode][]hint{
	vimNormal:     {{"i insert", 3}, {"F2 settings", 1}, {"F1 help", 2}},
	vimInsert:     {{"esc normal", 3}, {"F2 settings", 1}, {"F1 help", 2}},
	vimVisual:     {{"d delete", 2}, {"y yank", 3}, {"c change", 4}, {"esc normal", 1}},
	vimVisualLine: {{"d delete", 2}, {"y yank", 3}, {"c change", 4}, {"esc normal", 1}},
	vimCommand:    {{"enter run", 1}, {"esc cancel", 2}},
}

// status is the mode and the keys of a command being typed, as the status row shows them.
func (v *vim) status() string {
	s := vimModeNames[v.mode]
	if len(v.keys) > 0 {
		s += " " + strings.Join(v.keys, "")
	}
	return s
}
