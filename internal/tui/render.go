package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/rivo/uniseg"

	"tumi/internal/calc"
)

// Style slots of a row: one per calc.TokenKind, then unhighlighted text, the cursor cell and
// selected text.
const (
	nKinds   = int(calc.TokText) + 1
	stPlain  = nKinds
	stCursor = nKinds + 1
	stSelect = nKinds + 2
	nStyles  = nKinds + 3
)

type rowStyles [nStyles]lipgloss.Style

// theme holds every style the view uses. The cursor row has its own copies with a background.
type theme struct {
	row, curRow          rowStyles
	result, curResult    lipgloss.Style
	warn                 lipgloss.Style // ⚠ on the cursor row when its line failed
	status               lipgloss.Style
	helpBox, helpHeading lipgloss.Style
	helpResult           lipgloss.Style
}

func ac(light, dark string) lipgloss.AdaptiveColor {
	return lipgloss.AdaptiveColor{Light: light, Dark: dark}
}

func defaultTheme() *theme {
	cursorBg := ac("#EEF1F5", "#1F242C")
	accent := ac("#1A7F37", "#56D364")
	s := lipgloss.NewStyle
	var row rowStyles
	row[calc.TokNumber] = s().Foreground(ac("#1F2328", "#E6EDF3"))
	row[calc.TokUnit] = s().Foreground(ac("#0969DA", "#79C0FF"))
	row[calc.TokOperator] = s().Foreground(ac("#8250DF", "#D2A8FF"))
	row[calc.TokKeyword] = s().Foreground(ac("#BC4C00", "#FFA657"))
	row[calc.TokFunction] = s().Foreground(ac("#6639BA", "#BC8CFF"))
	row[calc.TokVariable] = s().Foreground(ac("#116329", "#7EE787"))
	row[calc.TokConstant] = s().Foreground(ac("#0550AE", "#A5D6FF"))
	row[calc.TokComment] = s().Foreground(ac("#8C959F", "#6E7681")).Italic(true)
	row[calc.TokHeader] = s().Foreground(ac("#1F2328", "#F0F6FC")).Bold(true)
	row[calc.TokLabel] = s().Foreground(ac("#57606A", "#8B949E"))
	row[calc.TokText] = s().Foreground(ac("#6E7781", "#7D8590"))
	row[stPlain] = s()
	row[stCursor] = s().Reverse(true)
	row[stSelect] = s().Background(ac("#B6D7FF", "#264F78"))

	var cur rowStyles
	for i, st := range row {
		cur[i] = st.Background(cursorBg)
	}
	cur[stCursor] = row[stCursor]
	cur[stSelect] = row[stSelect]

	return &theme{
		row:         row,
		curRow:      cur,
		result:      s().Foreground(accent),
		curResult:   s().Foreground(ac("#0E5A26", "#7EE787")).Bold(true).Background(cursorBg),
		warn:        s().Foreground(ac("#9A6700", "#D29922")).Faint(true).Background(cursorBg),
		status:      s().Foreground(ac("#24292F", "#ADBAC7")).Background(ac("#E1E4E8", "#2D333B")),
		helpBox:     s().Border(lipgloss.RoundedBorder()).BorderForeground(ac("#8C959F", "#545D68")).Padding(0, 1),
		helpHeading: s().Bold(true).Foreground(ac("#0969DA", "#79C0FF")),
		helpResult:  s().Foreground(accent),
	}
}

// layout splits the terminal into a text area, a results column and a status row.
type layout struct {
	width, height int
	textW, resW   int
	editH         int // rows available to the document
}

// newLayout sizes the results column to min(widest result row + 2, 45% of width), at least 12.
func newLayout(width, height int, results []calc.LineResult) layout {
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
	resW := max(12, min(widest+2, width*45/100))
	resW = min(resW, max(0, width-1))
	return layout{
		width:  width,
		height: height,
		textW:  width - resW,
		resW:   resW,
		editH:  max(0, height-1),
	}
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

// renderEditor draws the screen rows of the document from ed.Top(): highlighted text left,
// result right-aligned. A grid result goes on down the rows below its line, which have no
// text. sel is the Visual selection to highlight, or nil.
func renderEditor(b *strings.Builder, ed *Editor, results []calc.LineResult, lay layout, th *theme, sel *span) {
	lines := ed.Lines()
	crow, ccol := ed.Cursor()
	i, sub := ed.lineAt(ed.Top())
	for y := range lay.editH {
		if y > 0 {
			b.WriteByte('\n')
		}
		if i >= len(lines) {
			b.WriteString(strings.Repeat(" ", lay.width))
			continue
		}
		var res calc.LineResult
		if i < len(results) {
			res = results[i]
		}
		isCursor, st := i == crow, &th.row
		if isCursor {
			st = &th.curRow
		}
		switch selFrom, selTo := sel.cols(i, lines[i]); {
		case sub > 0:
			renderText(b, nil, nil, 0, lay.textW, -1, 0, 0, st)
		case isCursor:
			renderText(b, lines[i], res.Spans, ed.HScroll(), lay.textW, ccol, selFrom, selTo, st)
		default:
			renderText(b, lines[i], res.Spans, 0, lay.textW, -1, selFrom, selTo, st)
		}
		renderResult(b, res, sub, lay.resW, isCursor, th)
		if sub++; sub == ed.height(i) {
			i, sub = i+1, 0
		}
	}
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

// renderText writes exactly width display columns of line starting at display column from.
// cursor is the cursor's rune index (a grapheme boundary), or -1 for a non-cursor line; a
// non-cursor line that does not fit ends with "…". Runes [selFrom, selTo) are selected, and
// a selTo past the line end selects the cell after it too.
func renderText(b *strings.Builder, line []rune, spans []calc.Span, from, width, cursor, selFrom, selTo int, st *rowStyles) {
	if width <= 0 {
		return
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
	if seg.filled < width {
		seg.put(stPlain, strings.Repeat(" ", width-seg.filled), width-seg.filled)
	}
	seg.flush()
}

// swatch is drawn in a color result's color in front of it; swatchW is its width.
const (
	swatch  = "██ "
	swatchW = 3
)

// renderResult writes screen row k of a result in the results column: one gap column, the
// right-aligned text, one margin column. A color result has a swatch in front when it fits.
// Text wider than the column keeps its tail behind a leading "…".
func renderResult(b *strings.Builder, res calc.LineResult, k, resW int, isCursor bool, th *theme) {
	if resW <= 0 {
		return
	}
	fill, style := th.row[stPlain], th.result
	if isCursor {
		fill, style = th.curRow[stPlain], th.curResult
	}
	text := resultRow(res, k)
	if text == "" && res.Err != nil && isCursor {
		text, style = "⚠", th.warn
	}
	inner := max(0, resW-2)
	text = truncateLeft(text, inner)
	tw := uniseg.StringWidth(text)
	sw := 0
	if res.Color != "" && tw+swatchW <= inner {
		sw = swatchW
	}
	b.WriteString(fill.Render(strings.Repeat(" ", resW-1-tw-sw)))
	if sw > 0 {
		b.WriteString(fill.Foreground(lipgloss.Color(res.Color)).Render(swatch))
	}
	if text != "" {
		b.WriteString(style.Render(text))
	}
	b.WriteString(fill.Render(" "))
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
		if s := strings.Join(parts, "  "); uniseg.StringWidth(s) <= width {
			return s
		}
	}
	return ""
}

// renderStatus draws the status row: left text, then right-aligned hints that still fit.
func renderStatus(b *strings.Builder, left string, hints []hint, width int, th *theme) {
	left = truncateRight(" "+left, width)
	lw := uniseg.StringWidth(left)
	line := left
	if h := fitHints(hints, width-lw-2); h != "" {
		line += strings.Repeat(" ", width-lw-uniseg.StringWidth(h)-1) + h + " "
	} else {
		line += strings.Repeat(" ", width-lw)
	}
	b.WriteString(th.status.Render(line))
}
