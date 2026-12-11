package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"tumi/internal/calc"
)

// plainTheme renders no escape codes, so tests see only the layout.
func plainTheme() *theme { return &theme{} }

func res(text string) calc.LineResult { return calc.LineResult{Text: text} }

// Widths whose text and results column is a round number of columns wide.
const (
	w30 = 34 // 2 columns of padding each side
	w20 = 22 // 1 column of padding each side
)

func renderRows(t *testing.T, ed *Editor, results []calc.LineResult, width, height int) []string {
	t.Helper()
	return column(renderRowsView(t, ed, results, width, height, plainTheme(), view{}))
}

// renderRowsView renders the editor rows and checks each is exactly width columns as lipgloss
// (and so the terminal renderer) measures it.
func renderRowsView(t *testing.T, ed *Editor, results []calc.LineResult, width, height int, th *theme, v view) ([]string, layout) {
	t.Helper()
	lay := newLayout(width, height, results, v)
	ed.SetRowHeights(rowHeights(results))
	ed.Follow(lay.editH, lay.textW)
	rows := renderEditor(ed, results, lay, th, nil)
	for i, r := range rows {
		if w := lipgloss.Width(r); w != width {
			t.Fatalf("row %d %q is %d columns wide, want %d", i, r, w, width)
		}
	}
	return rows, lay
}

// column strips the padding (and gutter and cursor bar) from rendered rows, leaving the text
// and results column.
func column(rows []string, lay layout) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		rs := []rune(r)
		out[i] = string(rs[lay.left : len(rs)-lay.right()])
	}
	return out
}

func TestNewLayoutCentresAColumn(t *testing.T) {
	cases := []struct {
		width, left, colW int
	}{
		{200, 50, 100}, // the column stops growing at 100
		{80, 6, 68},
		{w30, 2, 30},
		{w20, 1, 20},
		{10, 1, 8}, // padding shrinks to 1 column
	}
	for _, c := range cases {
		lay := newLayout(c.width, 10, nil, view{})
		if lay.left != c.left || lay.colW() != c.colW || lay.left+lay.colW()+lay.right() != c.width {
			t.Errorf("width %d: left %d column %d right %d, want left %d column %d", c.width, lay.left, lay.colW(), lay.right(), c.left, c.colW)
		}
	}
}

func TestNewLayoutResultsColumnWidth(t *testing.T) {
	cases := []struct {
		name    string
		results []calc.LineResult
		resW    int
	}{
		{"minimum 12", []calc.LineResult{res("42")}, 12},
		{"widest + 2", []calc.LineResult{res("$1,234,567.89")}, 15},
		{"capped at 45%", []calc.LineResult{res(strings.Repeat("9", 50))}, 30},
		{"error reserves the warning sign", []calc.LineResult{{Err: errors.New("x")}}, 12},
		{"widest grid row, not the one-line text", []calc.LineResult{grid("[1000, 2000; 3000, 4000]", "⎡1000  2000⎤", "⎣3000  4000⎦")}, 14},
	}
	for _, c := range cases {
		lay := newLayout(80, 10, c.results, view{}) // a 68-column column
		if lay.resW != c.resW || lay.textW != 68-c.resW || lay.editH != 9 {
			t.Errorf("%s: resW=%d textW=%d editH=%d, want resW=%d textW=%d editH=9",
				c.name, lay.resW, lay.textW, lay.editH, c.resW, 68-c.resW)
		}
	}
}

func TestRenderEditorRightAlignsResults(t *testing.T) {
	ed := NewEditor("rent = $1,200\n\n2 + 2")
	results := []calc.LineResult{res("$1,200"), {}, res("4")}
	rows := renderRows(t, ed, results, w30, 5) // resW 12, textW 18

	want := []string{
		"rent = $1,200     " + "      $1,200",
		"                  " + "            ",
		"2 + 2             " + "           4",
		strings.Repeat(" ", 30),
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d = %q, want %q", i, rows[i], want[i])
		}
	}
}

func TestRenderEditorMarksOnlyTheCursorLine(t *testing.T) {
	ed := NewEditor("a\nb")
	ed.Down()
	rows, _ := renderRowsView(t, ed, []calc.LineResult{res("1"), res("1")}, w30, 4, plainTheme(), view{})
	// Two columns of padding: the bar, then a blank column before the text.
	if !strings.HasPrefix(rows[1], "▎ b") || strings.Contains(rows[0], "▎") {
		t.Errorf("rows = %q, want ▎ before line b only", rows[:2])
	}
}

func TestRenderEditorLeaders(t *testing.T) {
	ed := NewEditor("rent = $1,200\n\n2 + 2")
	results := []calc.LineResult{res("$1,200"), {}, res("4")}
	off := renderRows(t, ed, results, w30, 4)
	if strings.Contains(strings.Join(off, "\n"), "·") {
		t.Errorf("leaders are off by default, got rows %q", off)
	}
	rows, lay := renderRowsView(t, ed, results, w30, 4, plainTheme(), view{leaders: true})
	want := []string{
		"rent = $1,200 " + strings.Repeat("·", 9) + " $1,200",
		strings.Repeat(" ", 30),
		"2 + 2 " + strings.Repeat("·", 22) + " 4",
	}
	for i, got := range column(rows, lay)[:3] {
		if got != want[i] {
			t.Errorf("row %d = %q, want %q", i, got, want[i])
		}
	}
}

func TestRenderEditorHeaderIsASectionRule(t *testing.T) {
	ed := NewEditor("# Trip budget\nx")
	header := calc.LineResult{Spans: []calc.Span{{Start: 0, End: 13, Kind: calc.TokHeader}}}
	results := []calc.LineResult{header, res("1")}
	ed.Down()
	rows := renderRows(t, ed, results, w30, 3)
	if want := "── Trip budget " + strings.Repeat("─", 15); rows[0] != want {
		t.Errorf("header row = %q, want %q", rows[0], want)
	}
	ed.Up() // the cursor shows the line as typed, so editing it stays honest
	rows = renderRows(t, ed, results, w30, 3)
	if !strings.HasPrefix(rows[0], "# Trip budget ") {
		t.Errorf("header row under the cursor = %q, want the # line", rows[0])
	}
}

func TestRenderEditorLineNumbers(t *testing.T) {
	ed := NewEditor("a\nb\nc")
	rows, lay := renderRowsView(t, ed, []calc.LineResult{res("1"), {}, res("1")}, w30, 4, plainTheme(), view{lineNums: true})
	want := []string{" 1 ▎ a", " 2   b", " 3   c"}
	for i := range want {
		if !strings.HasPrefix(rows[i], want[i]) {
			t.Errorf("row %d = %q, want prefix %q", i, rows[i], want[i])
		}
	}
	if lay.left+lay.colW()+lay.right() != w30 {
		t.Errorf("layout %+v does not add up to %d columns", lay, w30)
	}
}

func TestRenderEditorTruncatesLongResultOnTheLeft(t *testing.T) {
	ed := NewEditor("2^70")
	rows := renderRows(t, ed, []calc.LineResult{res("1,180,591,620,717,411,303,424")}, 46, 2)
	// A 40-column column: resW = 18 (45%), a gap column and 17 columns of result.
	if want := "2^70" + strings.Repeat(" ", 18) + " …,717,411,303,424"; rows[0] != want {
		t.Fatalf("row = %q, want %q", rows[0], want)
	}
}

// grid is a matrix result: its one-line text and its grid rows.
func grid(text string, rows ...string) calc.LineResult {
	return calc.LineResult{Text: text, Rows: rows}
}

func TestRenderEditorGridResultsTakeOneRowEach(t *testing.T) {
	ed := NewEditor("A = [1, 2; 3, 4]\n2 + 2\nB'")
	results := []calc.LineResult{
		grid("[1, 2; 3, 4]", "⎡1  2⎤", "⎣3  4⎦"),
		res("4"),
		grid("[1, 2.5; 3, -4; 5, 6]", "⎡1  2.5⎤", "⎢3   -4⎥", "⎣5    6⎦"),
	}
	rows := renderRows(t, ed, results, w30, 8) // resW 12, textW 18

	blank := strings.Repeat(" ", 18)
	want := []string{
		"A = [1, 2; 3, 4]  " + "      ⎡1  2⎤",
		blank + "      ⎣3  4⎦",
		"2 + 2             " + "           4",
		"B'                " + "    ⎡1  2.5⎤",
		blank + "    ⎢3   -4⎥",
		blank + "    ⎣5    6⎦",
		strings.Repeat(" ", 30),
	}
	if len(rows) != len(want) {
		t.Fatalf("got %d rows, want %d: %q", len(rows), len(want), rows)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d = %q, want %q", i, rows[i], want[i])
		}
	}
}

func TestRenderEditorTruncatesEveryGridRowAlike(t *testing.T) {
	ed := NewEditor("M")
	rows := renderRows(t, ed, []calc.LineResult{grid("[1000, 2000; 3000, 4000]", "⎡1000  2000⎤", "⎣3000  4000⎦")}, w20, 3)
	// resW 12 (the minimum; 45% of 20 is 9): a gap column and 11 columns of result.
	want := []string{"M       " + " …000  2000⎤", "        " + " …000  4000⎦"}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d = %q, want %q", i, rows[i], want[i])
		}
	}
}

func TestRenderEditorSwatchBeforeColorResult(t *testing.T) {
	ed := NewEditor("#f80\n#ff8800 in dec")
	results := []calc.LineResult{{Text: "#FF8800", Color: "#FF8800"}, res("16746496")}
	rows := renderRows(t, ed, results, w30, 3) // resW 12, textW 18
	want := []string{
		"#f80              " + "  ██ #FF8800",
		"#ff8800 in dec    " + "    16746496",
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d = %q, want %q", i, rows[i], want[i])
		}
	}
}

func TestRenderEditorLongLines(t *testing.T) {
	line := "this line is much too long for the text area"
	ed := NewEditor(line + "\n" + line)
	results := []calc.LineResult{{}, {}}

	rows := renderRows(t, ed, results, w30, 3) // textW 18
	if want := "this line is much…"; !strings.HasPrefix(rows[1], want) {
		t.Errorf("non-cursor row = %q, want prefix %q", rows[1], want)
	}
	if want := "this line is much "; !strings.HasPrefix(rows[0], want) {
		t.Errorf("cursor row at column 0 = %q, want prefix %q (no ellipsis)", rows[0], want)
	}

	ed.End()
	rows = renderRows(t, ed, results, w30, 3)
	// The cursor line scrolls so its end and the cursor cell after it are visible.
	if want := line[len(line)-17:] + " "; !strings.HasPrefix(rows[0], want) {
		t.Errorf("scrolled cursor row = %q, want prefix %q", rows[0], want)
	}
}

func TestRenderEditorErrorMarkerOnlyOnCursorLine(t *testing.T) {
	ed := NewEditor("1/0\n1/0")
	failed := calc.LineResult{Err: errors.New("division by zero")}
	rows := renderRows(t, ed, []calc.LineResult{failed, failed}, w30, 3)
	if !strings.HasSuffix(rows[0], " ⚠") {
		t.Errorf("cursor row = %q, want a trailing ⚠", rows[0])
	}
	if strings.Contains(rows[1], "⚠") {
		t.Errorf("non-cursor row = %q, want no marker", rows[1])
	}
}

func TestRenderEditorWideRunes(t *testing.T) {
	ed := NewEditor("¥5000 日本\n日本日本日本日本日本日本")
	results := []calc.LineResult{res("¥5,000"), res("")}
	rows := renderRows(t, ed, results, w30, 3) // widths are asserted per row
	if !strings.HasPrefix(rows[1], "日本日本日本日本… ") {
		t.Errorf("wide non-cursor row = %q, want 8 wide runes, … and a pad column", rows[1])
	}
}

func TestRenderEditorGraphemeClusters(t *testing.T) {
	long := strings.Repeat(thumbs, 12) // 24 columns in an 18-column text area
	ed := NewEditor(thumbs + thumbs + thumbs + "\n" + family + " x\n" + long)
	results := []calc.LineResult{
		res("3"),
		{Text: "1", Spans: []calc.Span{{Start: 6, End: 7, Kind: calc.TokVariable}}}, // the x
		res(""),
	}
	th := plainTheme()
	th.row[calc.TokVariable] = lipgloss.NewStyle().Transform(strings.ToUpper)

	rows := column(renderRowsView(t, ed, results, w30, 4, th, view{})) // widths are asserted per row
	if want := thumbs + thumbs + thumbs + strings.Repeat(" ", 12); !strings.HasPrefix(rows[0], want) {
		t.Errorf("cursor row = %q, want prefix %q", rows[0], want)
	}
	if want := family + " X "; !strings.HasPrefix(rows[1], want) {
		t.Errorf("highlighted row = %q, want prefix %q", rows[1], want)
	}
	if want := strings.Repeat(thumbs, 8) + "… "; !strings.HasPrefix(rows[2], want) {
		t.Errorf("clipped row = %q, want prefix %q", rows[2], want)
	}

	ed.DocEnd()
	rows = column(renderRowsView(t, ed, results, w30, 4, th, view{}))
	// Scrolled by 7 columns: the thumb under the left edge is blanked, the rest stay whole.
	if want := " " + strings.Repeat(thumbs, 8) + " "; !strings.HasPrefix(rows[2], want) {
		t.Errorf("scrolled cursor row = %q, want prefix %q", rows[2], want)
	}
}

func TestRenderStatusDropsLeastImportantHints(t *testing.T) {
	const left = "scratch.tumi ● · rates 2h ago" // 29 columns
	cases := []struct {
		width int
		msg   string
		want  string
	}{
		{100, "", pad(8) + left + pad(34) + "F2 settings · F1 help" + pad(8)},
		{60, "", pad(5) + left + pad(10) + "F2 settings" + pad(5)},
		{40, "", pad(3) + left + pad(5) + pad(3)},
		{60, "⚠ division by zero", pad(5) + left + pad(3) + "⚠ division by zero" + pad(5)},
		{40, "⚠ division by zero", pad(3) + left + "  ⚠ …" + pad(3)},
		{20, "", " scratch.tumi ● · … "}, // too narrow to align: the whole row
	}
	for _, c := range cases {
		lay := newLayout(c.width, 10, nil, view{})
		if got := renderStatus(left, statusHints, c.msg, lay, plainTheme()); got != c.want {
			t.Errorf("width %d: status = %q, want %q", c.width, got, c.want)
		}
	}
}

func pad(n int) string { return strings.Repeat(" ", n) }
