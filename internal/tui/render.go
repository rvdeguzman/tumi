package tui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/rivo/uniseg"

	"tumi/internal/calc"
)

const (
	maxColumn       = 100 // widest the text and results column gets
	drawerWidth     = 36  // columns of the settings drawer
	drawerFullBelow = 70  // on terminals narrower than this the drawer takes the full width
)

// view is what the layout depends on besides the terminal size and the results.
type view struct {
	frame, lineNums, leaders, drawer bool
}

// layout places the document: an optional frame, then a centred column of text with results
// right-aligned at its right edge, then the status row. The settings drawer, when open, takes
// the columns right of the area.
type layout struct {
	width, height int // the terminal
	areaW         int // columns of the document area, left of the drawer
	border        int // 1 with the frame: its column at each side and its row above and below
	left          int // columns inside the frame before the text: padding, gutter, cursor bar
	gutterW       int // line-number columns, 0 when line numbers are off
	textW, resW   int
	editH         int // document rows
	leaders       bool
}

// innerW is the width inside the frame.
func (l layout) innerW() int { return l.areaW - 2*l.border }

// colW is the width of the text and results column.
func (l layout) colW() int { return l.textW + l.resW }

// right is the number of padding columns after the column, inside the frame.
func (l layout) right() int { return max(0, l.innerW()-l.left-l.colW()) }

// newLayout centres a column of at most maxColumn columns in the document area, with side
// padding of a twelfth of the width (1 to 8 columns). The results take
// min(widest result row + 2, 45% of the column), at least 12.
func newLayout(width, height int, results []calc.LineResult, v view) layout {
	lay := layout{width: width, height: height, areaW: width, leaders: v.leaders}
	if v.drawer {
		lay.areaW = max(0, width-drawerWidth)
		if width < drawerFullBelow {
			lay.areaW = 0
		}
	}
	if v.frame && lay.areaW >= 4 && height >= 4 {
		lay.border = 1
	}
	inner := lay.innerW()
	pad := clamp(inner/12, 1, 8)
	colW := clamp(inner-2*pad, 0, maxColumn)
	lay.left = (inner - colW) / 2
	if v.lineNums {
		lay.gutterW = max(2, len(strconv.Itoa(len(results))))
		if need := lay.gutterW + 3; lay.left < need {
			lay.left = min(need, inner)
			colW = clamp(inner-lay.left-pad, 0, colW)
		}
	}
	widest := 0
	for _, r := range results {
		w := 0
		for k := range lineHeight(r) {
			w = max(w, uniseg.StringWidth(resultRow(r, k)))
		}
		if r.Color != "" {
			w += swatchW
		}
		if r.Err != nil {
			w = max(w, 1) // room for ⚠
		}
		widest = max(widest, w)
	}
	lay.resW = min(max(12, min(widest+2, colW*45/100)), max(0, colW-1))
	lay.textW = colW - lay.resW
	lay.editH = max(0, height-1-2*lay.border)
	return lay
}

// lineHeight is how many screen rows a line with result r takes: one per grid row, else 1.
func lineHeight(r calc.LineResult) int { return max(1, len(r.Rows)) }

// resultRow is the text of screen row k of result r: grid row k, or the one-line text.
func resultRow(r calc.LineResult, k int) string {
	if len(r.Rows) > 0 {
		return r.Rows[k]
	}
	return r.Text
}

// rowHeights returns the lineHeight of every result, for Editor.SetRowHeights.
func rowHeights(results []calc.LineResult) []int {
	h := make([]int, len(results))
	for i, r := range results {
		h[i] = lineHeight(r)
	}
	return h
}

// fill writes n blank columns in style st.
func fill(b *strings.Builder, st lipgloss.Style, n int) {
	if n > 0 {
		b.WriteString(st.Render(strings.Repeat(" ", n)))
	}
}

// isHeader reports whether res is a "# Header" line.
func isHeader(res calc.LineResult) bool {
	return len(res.Spans) == 1 && res.Spans[0].Kind == calc.TokHeader
}

// renderEditor draws the screen rows of the document from ed.Top(), each lay.innerW() wide:
// highlighted text left, result right-aligned, a header line as a section rule unless the
// cursor is on it. A grid result goes on down the rows below its line, which have no text.
// sel is the Visual selection to highlight, or nil.
func renderEditor(ed *Editor, results []calc.LineResult, lay layout, th *theme, sel *span) []string {
	rows := make([]string, lay.editH)
	lines := ed.Lines()
	crow, ccol := ed.Cursor()
	i, sub := ed.lineAt(ed.Top())
	colW := lay.colW()
	var b strings.Builder
	for y := range rows {
		b.Reset()
		if i >= len(lines) {
			fill(&b, th.base, lay.innerW())
			rows[y] = b.String()
			continue
		}
		var res calc.LineResult
		if i < len(results) {
			res = results[i]
		}
		isCursor := i == crow
		renderPrefix(&b, lay, i, sub, isCursor, th)
		selFrom, selTo := sel.cols(i, lines[i])
		if sub == 0 && !isCursor && selFrom == selTo && isHeader(res) {
			renderRule(&b, lines[i], colW, th)
		} else {
			used := 0
			switch {
			case sub > 0:
			case isCursor:
				used = renderText(&b, lines[i], res.Spans, ed.HScroll(), lay.textW, ccol, selFrom, selTo, &th.row)
			default:
				used = renderText(&b, lines[i], res.Spans, 0, lay.textW, -1, selFrom, selTo, &th.row)
			}
			cell, cw := resultCell(res, sub, lay.resW, isCursor, th)
			gap := colW - used - cw
			if lay.leaders && sub == 0 && res.Text != "" && gap >= 3 {
				fill(&b, th.base, 1)
				b.WriteString(th.leader.Render(strings.Repeat("·", gap-2)))
				fill(&b, th.base, 1)
			} else {
				fill(&b, th.base, gap)
			}
			b.WriteString(cell)
		}
		fill(&b, th.base, lay.right())
		rows[y] = b.String()
		if sub++; sub == ed.height(i) {
			i, sub = i+1, 0
		}
	}
	return rows
}

// renderPrefix writes the lay.left columns before the text: padding, the line number when
// line numbers are on, and ▎ two columns before the text on the cursor line.
func renderPrefix(b *strings.Builder, lay layout, line, sub int, isCursor bool, th *theme) {
	if lay.left <= 0 {
		return
	}
	bar, x := max(0, lay.left-2), 0
	if lay.gutterW > 0 {
		g := lay.left - 3 - lay.gutterW
		num := ""
		if sub == 0 {
			num = strconv.Itoa(line + 1)
		}
		fill(b, th.base, g+lay.gutterW-len(num))
		if num != "" {
			st := th.gutter
			if isCursor {
				st = th.gutterCur
			}
			b.WriteString(st.Render(num))
		}
		x = g + lay.gutterW
	}
	fill(b, th.base, bar-x)
	if isCursor && sub == 0 {
		b.WriteString(th.bar.Render("▎"))
	} else {
		fill(b, th.base, 1)
	}
	fill(b, th.base, lay.left-bar-1)
}

// renderRule writes a header line as a section rule width columns wide: ── Title ─────.
func renderRule(b *strings.Builder, line []rune, width int, th *theme) {
	title := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(string(line)), "#"))
	title = truncateRight(title, width-5)
	if title == "" {
		b.WriteString(th.rule.Render(strings.Repeat("─", max(0, width))))
		return
	}
	b.WriteString(th.rule.Render("── "))
	b.WriteString(th.ruleTitle.Render(title))
	b.WriteString(th.rule.Render(" " + strings.Repeat("─", width-4-uniseg.StringWidth(title))))
}

// segments batches consecutive runes of one style into a single Render call.
type segments struct {
	b      *strings.Builder
	st     *rowStyles
	cur    strings.Builder
	style  int
	filled int // display columns written
}

func (s *segments) put(style int, text string, width int) {
	if style != s.style {
		s.flush()
		s.style = style
	}
	s.cur.WriteString(text)
	s.filled += width
}

func (s *segments) flush() {
	if s.cur.Len() > 0 {
		s.b.WriteString(s.st[s.style].Render(s.cur.String()))
		s.cur.Reset()
	}
}

// renderText writes at most width display columns of line starting at display column from,
// and returns how many it wrote. cursor is the cursor's rune index (a grapheme boundary), or
// -1 for a non-cursor line; a non-cursor line that does not fit ends with "…". Runes
// [selFrom, selTo) are selected, and a selTo past the line end selects the cell after it too.
func renderText(b *strings.Builder, line []rune, spans []calc.Span, from, width, cursor, selFrom, selTo int, st *rowStyles) int {
	if width <= 0 {
		return 0
	}
	seg := segments{b: b, st: st, style: stPlain}
	avail := width
	ellipsis := cursor < 0 && displayWidth(line) > width
	if ellipsis {
		avail = width - 1
	}
	x, si := 0, 0
	clipped := false
	for c := range clusters(line) {
		w := c.width
		style := stPlain
		for si < len(spans) && spans[si].End <= c.start {
			si++
		}
		if si < len(spans) && spans[si].Start <= c.start && int(spans[si].Kind) < nKinds {
			style = int(spans[si].Kind)
		}
		if selFrom <= c.start && c.start < selTo {
			style = stSelect
		}
		if c.start == cursor {
			style = stCursor
		}
		if x < from && x+w > from {
			// a wide grapheme cut by the left edge: blank its visible part
			seg.put(style, strings.Repeat(" ", x+w-from), x+w-from)
		} else if x >= from {
			if seg.filled+w > avail {
				clipped = true
				break
			}
			seg.put(style, string(line[c.start:c.end]), w)
		}
		x += w
	}
	switch {
	case clipped || seg.filled >= width:
	case cursor == len(line):
		seg.put(stCursor, " ", 1)
	case selTo > len(line):
		seg.put(stSelect, " ", 1)
	}
	if ellipsis {
		seg.put(stPlain, "…", 1)
	}
	seg.flush()
	return seg.filled
}

// swatch is drawn in a color result's color in front of it; swatchW is its width.
const (
	swatch  = "██ "
	swatchW = 3
)

// resultCell renders screen row k of a result for a results column resW wide, which keeps
// one gap column before it, and returns it with its width. A color result has a swatch in
// front when it fits. Text wider than the column keeps its tail behind a leading "…".
func resultCell(res calc.LineResult, k, resW int, isCursor bool, th *theme) (string, int) {
	style := th.result
	if isCursor {
		style = th.curResult
	}
	text := resultRow(res, k)
	if text == "" && res.Err != nil && isCursor {
		text, style = "⚠", th.warn
	}
	inner := max(0, resW-1)
	text = truncateLeft(text, inner)
	if text == "" {
		return "", 0
	}
	tw := uniseg.StringWidth(text)
	var b strings.Builder
	if res.Color != "" && tw+swatchW <= inner {
		b.WriteString(th.base.Foreground(lipgloss.Color(res.Color)).Render(swatch))
		tw += swatchW
	}
	b.WriteString(style.Render(text))
	return b.String(), tw
}

// truncateLeft shortens s to at most width columns by replacing its head with "…".
func truncateLeft(s string, width int) string {
	w := uniseg.StringWidth(s)
	if w <= width {
		return s
	}
	if width <= 0 {
		return ""
	}
	rest, state := s, -1
	for w > width-1 {
		var cw int
		_, rest, cw, state = uniseg.FirstGraphemeClusterInString(rest, state)
		w -= cw
	}
	return "…" + rest
}

// truncateRight shortens s to at most width columns by replacing its tail with "…".
func truncateRight(s string, width int) string {
	if uniseg.StringWidth(s) <= width {
		return s
	}
	if width <= 0 {
		return ""
	}
	rest, state, w := s, -1, 0
	for {
		var cw int
		_, next, cw, nextState := uniseg.FirstGraphemeClusterInString(rest, state)
		if w+cw > width-1 {
			break
		}
		rest, state, w = next, nextState, w+cw
	}
	return s[:len(s)-len(rest)] + "…"
}

// hint is a key hint in the status row; when space runs out, higher ranks go first.
type hint struct {
	text string
	rank int
}

// fitHints joins, in display order, the most important hints that fit in width columns.
func fitHints(hints []hint, width int) string {
	for keep := len(hints); keep > 0; keep-- {
		var parts []string
		for _, h := range hints {
			if h.rank <= keep {
				parts = append(parts, h.text)
			}
		}
		if s := strings.Join(parts, " · "); uniseg.StringWidth(s) <= width {
			return s
		}
	}
	return ""
}

// renderStatus draws the status row across the document area, aligned with the text column:
// left text, then msg (a warning) or else the hints that fit, flush right.
func renderStatus(left string, hints []hint, msg string, lay layout, th *theme) string {
	x0, w := lay.border+lay.left, lay.colW()
	if w < 30 { // too narrow to align: use the whole row
		x0, w = min(1, lay.areaW), max(0, lay.areaW-2)
	}
	left = truncateRight(left, w)
	lw := uniseg.StringWidth(left)
	right, rst := fitHints(hints, w-lw-2), th.status
	if msg != "" {
		right, rst = truncateRight(msg, w-lw-2), th.statusWarn
	}
	rw := uniseg.StringWidth(right)
	var b strings.Builder
	fill(&b, th.base, x0)
	if left != "" {
		b.WriteString(th.status.Render(left))
	}
	fill(&b, th.base, w-lw-rw)
	if right != "" {
		b.WriteString(rst.Render(right))
	}
	fill(&b, th.base, lay.areaW-x0-w)
	return b.String()
}

// renderFrame wraps the document rows in a rounded border lay.areaW wide, with title on the
// left of its top edge and note on the right when both fit.
func renderFrame(rows []string, title, note string, lay layout, th *theme) []string {
	w := lay.areaW
	room := w - 6 // ╭─ title ─╮ less the title
	if uniseg.StringWidth(title)+uniseg.StringWidth(note)+3 > room {
		note = ""
	}
	title = truncateRight(title, room)
	var top strings.Builder
	top.WriteString(th.frame.Render("╭─ "))
	top.WriteString(th.frameTitle.Render(title))
	rest := w - 4 - uniseg.StringWidth(title) - 2 // after "╭─ title " and before "─╮"
	if note != "" {
		top.WriteString(th.frame.Render(" " + strings.Repeat("─", rest-uniseg.StringWidth(note)-2) + " "))
		top.WriteString(th.frameTitle.Render(note))
		top.WriteString(th.frame.Render(" ─╮"))
	} else {
		top.WriteString(th.frame.Render(" " + strings.Repeat("─", max(0, rest)) + "─╮"))
	}
	out := make([]string, 0, len(rows)+2)
	out = append(out, top.String())
	side := th.frame.Render("│")
	for _, r := range rows {
		out = append(out, side+r+side)
	}
	return append(out, th.frame.Render("╰"+strings.Repeat("─", w-2)+"╯"))
}
