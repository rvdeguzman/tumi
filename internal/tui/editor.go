package tui

import (
	"iter"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// Editor is a line buffer with a cursor, a viewport and undo history.
//
// A line's rune slice is never mutated once stored in lines: edits build a new slice for the
// line they change. Undo snapshots therefore copy only the outer slice and share the rest.
type Editor struct {
	lines    [][]rune
	row, col int // col is a rune index into lines[row], 0..len, always on a grapheme boundary
	want     int // preferred display column for vertical moves; -1 when unset
	top      int // first visible screen row
	left     int // first visible display column of the cursor line

	heights []int // screen rows each line takes (SetRowHeights); lines past its end take 1

	undo, redo []snapshot
	group      editGroup // kind of the last edit, for coalescing
	groupAt    time.Time
	changing   bool // a change is open (BeginChange): all its edits undo as one step
	changed    bool // the open change has pushed its undo point
	version    int  // bumped by every change to the text
	now        func() time.Time
}

// pos is a buffer position: a row and a rune column on a grapheme boundary of that row.
type pos struct{ row, col int }

// before reports whether p comes before q in the buffer.
func (p pos) before(q pos) bool { return p.row < q.row || p.row == q.row && p.col < q.col }

type snapshot struct {
	lines    [][]rune
	row, col int
}

// editGroup classifies edits so a burst of the same kind becomes one undo step.
type editGroup int

const (
	groupNone   editGroup = iota // never coalesces
	groupType                    // typed characters
	groupDelete                  // single-character deletes
)

const (
	coalesceWindow = time.Second
	undoLimit      = 1000
	tabText        = "  "
)

// NewEditor returns an editor holding text with the cursor at the start.
func NewEditor(text string) *Editor {
	return &Editor{lines: splitLines(sanitize(text)), want: -1, now: time.Now}
}

// splitLines splits sanitized text on '\n'; the result always has at least one line.
func splitLines(text []rune) [][]rune {
	var lines [][]rune
	for {
		i := slices.Index(text, '\n')
		if i < 0 {
			return append(lines, text)
		}
		lines = append(lines, text[:i:i])
		text = text[i+1:]
	}
}

// sanitize normalizes line endings to '\n', expands tabs and drops other control characters.
func sanitize(s string) []rune {
	out := make([]rune, 0, len(s))
	prevCR := false
	for _, r := range s {
		switch {
		case r == '\r':
			out = append(out, '\n')
		case r == '\n':
			if !prevCR {
				out = append(out, '\n')
			}
		case r == '\t':
			out = append(out, []rune(tabText)...)
		case unicode.IsControl(r):
		default:
			out = append(out, r)
		}
		prevCR = r == '\r'
	}
	return out
}

// Lines returns the buffer. Callers must not modify it.
func (e *Editor) Lines() [][]rune { return e.lines }

// Strings returns the lines as strings.
func (e *Editor) Strings() []string {
	out := make([]string, len(e.lines))
	for i, l := range e.lines {
		out[i] = string(l)
	}
	return out
}

// Text returns the buffer joined with '\n'.
func (e *Editor) Text() string { return strings.Join(e.Strings(), "\n") }

// Cursor returns the cursor row and rune column; the column is always a grapheme boundary.
func (e *Editor) Cursor() (row, col int) { return e.row, e.col }

// Top returns the first visible row.
func (e *Editor) Top() int { return e.top }

// HScroll returns the first visible display column of the cursor line.
func (e *Editor) HScroll() int { return e.left }

// Version changes whenever the text changes (edits, undo, redo).
func (e *Editor) Version() int { return e.version }

// SetRowHeights sets how many screen rows each line takes: 1, or more for a line whose result
// is drawn as a grid. The view scrolls, pages and takes clicks in screen rows; editing still
// moves by lines.
func (e *Editor) SetRowHeights(h []int) { e.heights = h }

// height returns how many screen rows line i takes.
func (e *Editor) height(i int) int {
	if i < len(e.heights) {
		return e.heights[i]
	}
	return 1
}

// screenRow returns the first screen row of line i; screenRow(len(lines)) counts every row.
func (e *Editor) screenRow(i int) int {
	s := i
	for _, h := range e.heights[:min(i, len(e.heights))] {
		s += h - 1
	}
	return s
}

// lineAt returns the line drawn on screen row s and how far below the line's first row s is.
// A row past the document gives len(lines).
func (e *Editor) lineAt(s int) (line, sub int) {
	for i := range e.lines {
		h := e.height(i)
		if s < h {
			return i, s
		}
		s -= h
	}
	return len(e.lines), s
}

// ---- editing ----

// begin records an undo point before a change, unless the change continues a burst of the
// same group within coalesceWindow.
func (e *Editor) begin(g editGroup) {
	now := e.now()
	switch {
	case e.changing:
		if !e.changed {
			e.undo = pushSnapshot(e.undo, e.snap())
			e.redo = nil
			e.changed = true
		}
	case g == groupNone || g != e.group || now.Sub(e.groupAt) >= coalesceWindow:
		e.undo = pushSnapshot(e.undo, e.snap())
		e.redo = nil
	}
	e.group, e.groupAt = g, now
	e.version++
	e.want = -1
}

// BeginChange opens a change: every edit until EndChange undoes as one step. The undo point
// is taken at the first edit, so a change that edits nothing leaves no step behind.
func (e *Editor) BeginChange() { e.changing, e.changed = true, false }

// EndChange closes the change BeginChange opened.
func (e *Editor) EndChange() {
	e.changing = false
	e.group = groupNone
}

func pushSnapshot(stack []snapshot, s snapshot) []snapshot {
	if len(stack) >= undoLimit {
		stack = slices.Delete(stack, 0, 1)
	}
	return append(stack, s)
}

func (e *Editor) snap() snapshot {
	return snapshot{lines: slices.Clone(e.lines), row: e.row, col: e.col}
}

// Type inserts typed text; consecutive typing within a second undoes as one step.
func (e *Editor) Type(rs []rune) {
	text := sanitize(string(rs))
	if len(text) == 0 {
		return
	}
	e.begin(groupType)
	e.insert(text)
}

// Paste inserts text (possibly multi-line) as one undo step.
func (e *Editor) Paste(s string) {
	text := sanitize(s)
	if len(text) == 0 {
		return
	}
	e.begin(groupNone)
	e.insert(text)
}

// Newline splits the line at the cursor.
func (e *Editor) Newline() {
	e.begin(groupNone)
	e.insert([]rune{'\n'})
}

// Tab inserts two spaces.
func (e *Editor) Tab() { e.Type([]rune(tabText)) }

func (e *Editor) insert(text []rune) {
	line := e.lines[e.row]
	head, tail := line[:e.col], line[e.col:]
	parts := splitLines(text)
	last := len(parts) - 1
	if last == 0 {
		e.lines[e.row] = concat(head, text, tail)
		e.col = snapCol(e.lines[e.row], e.col+len(text))
		return
	}
	repl := make([][]rune, len(parts))
	repl[0] = concat(head, parts[0])
	copy(repl[1:last], parts[1:last])
	repl[last] = concat(parts[last], tail)
	e.lines = slices.Replace(e.lines, e.row, e.row+1, repl...)
	e.row += last
	e.col = snapCol(e.lines[e.row], len(parts[last]))
}

// Backspace deletes the grapheme before the cursor, joining lines at column 0.
func (e *Editor) Backspace() {
	switch {
	case e.col > 0:
		e.begin(groupDelete)
		e.cut(prevBoundary(e.lines[e.row], e.col), e.col)
	case e.row > 0:
		e.begin(groupNone)
		e.row--
		e.col = len(e.lines[e.row])
		e.joinNext()
	}
}

// Delete deletes the grapheme under the cursor, joining lines at end of line.
func (e *Editor) Delete() {
	switch {
	case e.col < len(e.lines[e.row]):
		e.begin(groupDelete)
		e.cut(e.col, nextBoundary(e.lines[e.row], e.col))
	case e.row < len(e.lines)-1:
		e.begin(groupNone)
		e.joinNext()
	}
}

// DeleteWordBack deletes back to the previous word start (backspace at column 0).
func (e *Editor) DeleteWordBack() {
	if e.col == 0 {
		e.Backspace()
		return
	}
	start := wordLeft(e.lines[e.row], e.col)
	e.begin(groupNone)
	e.cut(start, e.col)
}

// DeleteWordForward deletes to the next word end (delete at end of line).
func (e *Editor) DeleteWordForward() {
	line := e.lines[e.row]
	if e.col == len(line) {
		e.Delete()
		return
	}
	end := wordRight(line, e.col)
	e.begin(groupNone)
	e.cut(e.col, end)
}

// KillToEOL deletes to end of line; at end of line it joins the next line.
func (e *Editor) KillToEOL() {
	line := e.lines[e.row]
	if e.col == len(line) {
		e.Delete()
		return
	}
	e.begin(groupNone)
	e.cut(e.col, len(line))
}

// KillToBOL deletes from the start of the line to the cursor.
func (e *Editor) KillToBOL() {
	if e.col == 0 {
		return
	}
	e.begin(groupNone)
	e.cut(0, e.col)
}

// cut removes runes [a, b) of the cursor line and puts the cursor at a, or past the grapheme
// the removal merged a into.
func (e *Editor) cut(a, b int) {
	line := e.lines[e.row]
	e.lines[e.row] = concat(line[:a], line[b:])
	e.col = snapCol(e.lines[e.row], a)
}

// joinNext appends the next line to the cursor line.
func (e *Editor) joinNext() {
	e.lines[e.row] = concat(e.lines[e.row], e.lines[e.row+1])
	e.lines = slices.Delete(e.lines, e.row+1, e.row+2)
	e.col = snapCol(e.lines[e.row], e.col)
}

func concat(parts ...[]rune) []rune {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	out := make([]rune, 0, n)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// Slice returns the text from a up to b (a at or before b), lines joined with '\n'.
func (e *Editor) Slice(a, b pos) string {
	if a.row == b.row {
		return string(e.lines[a.row][a.col:b.col])
	}
	var sb strings.Builder
	sb.WriteString(string(e.lines[a.row][a.col:]))
	for r := a.row + 1; r < b.row; r++ {
		sb.WriteByte('\n')
		sb.WriteString(string(e.lines[r]))
	}
	sb.WriteByte('\n')
	sb.WriteString(string(e.lines[b.row][:b.col]))
	return sb.String()
}

// Replace replaces the text from a up to b (a at or before b) with text, as one edit, and
// leaves the cursor after the inserted text.
func (e *Editor) Replace(a, b pos, text string) {
	rs := sanitize(text)
	if a == b && len(rs) == 0 {
		return
	}
	e.begin(groupNone)
	merged := concat(e.lines[a.row][:a.col], e.lines[b.row][b.col:])
	e.lines = slices.Replace(e.lines, a.row, b.row+1, merged)
	e.row = a.row
	if len(rs) == 0 {
		e.col = snapCol(merged, a.col)
		return
	}
	e.col = a.col
	e.insert(rs)
}

// Undo restores the state before the last edit group. It reports whether anything changed.
func (e *Editor) Undo() bool { return e.travel(&e.undo, &e.redo) }

// Redo reapplies the last undone edit group. It reports whether anything changed.
func (e *Editor) Redo() bool { return e.travel(&e.redo, &e.undo) }

func (e *Editor) travel(from, to *[]snapshot) bool {
	n := len(*from)
	if n == 0 {
		return false
	}
	s := (*from)[n-1]
	*from = (*from)[:n-1]
	*to = pushSnapshot(*to, e.snap())
	e.lines, e.row, e.col = s.lines, s.row, s.col
	e.version++
	e.changed = false // an edit after this starts a new undo step, even inside an open change
	e.moved()
	return true
}

// ---- movement ----

// moved ends the current undo group and the preferred column after a non-vertical move.
func (e *Editor) moved() {
	e.group = groupNone
	e.want = -1
}

// Left moves one grapheme left, wrapping to the previous line end.
func (e *Editor) Left() {
	if e.col > 0 {
		e.col = prevBoundary(e.lines[e.row], e.col)
	} else if e.row > 0 {
		e.row--
		e.col = len(e.lines[e.row])
	}
	e.moved()
}

// Right moves one grapheme right, wrapping to the next line start.
func (e *Editor) Right() {
	if e.col < len(e.lines[e.row]) {
		e.col = nextBoundary(e.lines[e.row], e.col)
	} else if e.row < len(e.lines)-1 {
		e.row++
		e.col = 0
	}
	e.moved()
}

// WordLeft moves to the previous word start, wrapping at column 0.
func (e *Editor) WordLeft() {
	if e.col == 0 {
		e.Left()
		return
	}
	e.col = wordLeft(e.lines[e.row], e.col)
	e.moved()
}

// WordRight moves to the next word end, wrapping at end of line.
func (e *Editor) WordRight() {
	line := e.lines[e.row]
	if e.col == len(line) {
		e.Right()
		return
	}
	e.col = wordRight(line, e.col)
	e.moved()
}

// Home moves to the start of the line.
func (e *Editor) Home() { e.col = 0; e.moved() }

// End moves to the end of the line.
func (e *Editor) End() { e.col = len(e.lines[e.row]); e.moved() }

// DocStart moves to the start of the document.
func (e *Editor) DocStart() { e.row, e.col = 0, 0; e.moved() }

// DocEnd moves to the end of the document.
func (e *Editor) DocEnd() {
	e.row = len(e.lines) - 1
	e.col = len(e.lines[e.row])
	e.moved()
}

// SetCursor moves the cursor to p, clamped into the buffer and onto a grapheme boundary.
func (e *Editor) SetCursor(p pos) {
	e.row = clamp(p.row, 0, len(e.lines)-1)
	line := e.lines[e.row]
	e.col = snapCol(line, clamp(p.col, 0, len(line)))
	e.moved()
}

// ontoChar moves a cursor past the end of a non-empty line back onto its last grapheme, where
// vim's Normal mode keeps it. The preferred column survives, so j and k still remember it.
func (e *Editor) ontoChar() {
	if line := e.lines[e.row]; e.col == len(line) && e.col > 0 {
		e.col = prevBoundary(line, e.col)
	}
}

// Up moves one line up, keeping the preferred display column.
func (e *Editor) Up() { e.vmove(-1) }

// Down moves one line down, keeping the preferred display column.
func (e *Editor) Down() { e.vmove(1) }

// PageUp moves the view up by a page of height screen rows, and the cursor to the line that
// many rows above it.
func (e *Editor) PageUp(height int) {
	step := max(1, height-1)
	e.top = max(0, e.top-step)
	e.pageTo(e.screenRow(e.row)-step, -1)
}

// PageDown moves the view down by a page of height screen rows, and the cursor to the line
// that many rows below it.
func (e *Editor) PageDown(height int) {
	step := max(1, height-1)
	e.top = min(max(0, e.screenRow(len(e.lines))-height), e.top+step)
	e.pageTo(e.screenRow(e.row)+step, 1)
}

// pageTo moves the cursor to the line on screen row s, at least one line in direction dir so
// a grid taller than the page cannot hold it.
func (e *Editor) pageTo(s, dir int) {
	line, _ := e.lineAt(max(0, s))
	if line == e.row {
		line += dir
	}
	e.vmove(line - e.row)
}

func (e *Editor) vmove(d int) {
	if e.want < 0 {
		e.want = displayWidth(e.lines[e.row][:e.col])
	}
	e.row = clamp(e.row+d, 0, len(e.lines)-1)
	e.col = colAt(e.lines[e.row], e.want)
	e.group = groupNone
}

// ScrollBy scrolls the view by n screen rows within a viewport of height rows, dragging the
// cursor along when its line would leave the view: to the first line starting in view, or to
// the last whose rows fit in it.
func (e *Editor) ScrollBy(n, height int) {
	e.top = clamp(e.top+n, 0, max(0, e.screenRow(len(e.lines))-height))
	bottom := e.top + height
	s := e.screenRow(e.row)
	switch {
	case s < e.top:
		line, sub := e.lineAt(e.top)
		if sub > 0 {
			line++
		}
		e.vmove(line - e.row)
	case s+min(e.height(e.row), height) > bottom:
		line, _ := e.lineAt(bottom - 1)
		for start := e.screenRow(line); line > 0 && start+min(e.height(line), height) > bottom; {
			line--
			start -= e.height(line)
		}
		e.vmove(line - e.row)
	}
}

// ClickAt puts the cursor on screen row row at display column x of the rendered view. A click
// on a grid's lower rows puts it at the end of the grid's line.
func (e *Editor) ClickAt(row, x int) {
	line, sub := e.lineAt(max(0, row))
	switch {
	case line >= len(e.lines):
		e.DocEnd()
		return
	case sub > 0:
		e.col = len(e.lines[line])
	default:
		if line == e.row {
			x += e.left
		}
		e.col = colAt(e.lines[line], x)
	}
	e.row = line
	e.moved()
}

// Follow scrolls the view so the cursor is visible in a text area of height screen rows and
// width display columns, with all the rows of the cursor line when they fit.
func (e *Editor) Follow(height, width int) {
	height, width = max(1, height), max(1, width)
	s, total := e.screenRow(e.row), e.screenRow(len(e.lines))
	lastFit := s + min(e.height(e.row), height) - height // top that just shows the line's rows
	e.top = clamp(e.top, max(0, lastFit), min(s, max(0, total-height)))

	line := e.lines[e.row]
	x := displayWidth(line[:e.col])
	cw := 1
	if e.col < len(line) {
		for c := range clusters(line[e.col:]) {
			cw = max(1, c.width)
			break
		}
	}
	if displayWidth(line)+1 <= width {
		e.left = 0
		return
	}
	e.left = clamp(e.left, x+cw-width, x)
	e.left = max(0, e.left)
}

// ---- helpers ----

// cluster is one grapheme cluster of a line: runes [start, end), occupying width display
// columns as lipgloss measures them.
type cluster struct{ start, end, width int }

// clusters yields the grapheme clusters of line in order.
func clusters(line []rune) iter.Seq[cluster] {
	return func(yield func(cluster) bool) {
		s, state, start := string(line), -1, 0
		for s != "" {
			var c string
			var w int
			c, s, w, state = uniseg.FirstGraphemeClusterInString(s, state)
			end := start + utf8.RuneCountInString(c)
			if !yield(cluster{start, end, w}) {
				return
			}
			start = end
		}
	}
}

// prevBoundary returns the start of the grapheme that ends at or contains col (0 at col 0).
func prevBoundary(line []rune, col int) int {
	for c := range clusters(line) {
		if c.end >= col {
			return c.start
		}
	}
	return len(line)
}

// nextBoundary returns the end of the grapheme that starts at or contains col.
func nextBoundary(line []rune, col int) int {
	for c := range clusters(line) {
		if c.end > col {
			return c.end
		}
	}
	return len(line)
}

// snapCol returns col when it is a grapheme boundary, else the end of the grapheme holding it.
func snapCol(line []rune, col int) int {
	for c := range clusters(line) {
		if c.start >= col {
			return c.start
		}
		if c.end > col {
			return c.end
		}
	}
	return len(line)
}

func isWordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// isWord reports whether a grapheme belongs to a word, judged by its first rune.
func isWord(line []rune, c cluster) bool { return isWordRune(line[c.start]) }

// wordLeft returns the start of the last word that begins before col (0 when there is none).
func wordLeft(line []rune, col int) int {
	start, runStart, prevWord := 0, 0, false
	for c := range clusters(line) {
		if c.end > col {
			break
		}
		w := isWord(line, c)
		if w && !prevWord {
			runStart = c.start
		}
		if w {
			start = runStart
		}
		prevWord = w
	}
	return start
}

// wordRight returns the end of the first word that ends after col (len(line) when there is none).
func wordRight(line []rune, col int) int {
	end, seen := len(line), false
	for c := range clusters(line) {
		if c.start < col {
			continue
		}
		if isWord(line, c) {
			end, seen = c.end, true
		} else if seen {
			break
		}
	}
	return end
}

// displayWidth returns the columns rs occupies, measured per grapheme like lipgloss.
func displayWidth(rs []rune) int {
	w := 0
	for c := range clusters(rs) {
		w += c.width
	}
	return w
}

// colAt returns the start of the grapheme whose cells cover display column x (len(line) past
// the end).
func colAt(line []rune, x int) int {
	w := 0
	for c := range clusters(line) {
		w += c.width
		if w > x {
			return c.start
		}
	}
	return len(line)
}

func clamp(v, lo, hi int) int {
	if hi < lo {
		hi = lo
	}
	return min(max(v, lo), hi)
}
