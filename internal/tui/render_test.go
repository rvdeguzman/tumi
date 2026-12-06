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

func renderRows(t *testing.T, ed *Editor, results []calc.LineResult, width, height int) []string {
	t.Helper()
	return renderRowsTheme(t, ed, results, width, height, plainTheme())
}

// renderRowsTheme renders the editor rows and checks each is exactly width columns as lipgloss
// (and so the terminal renderer) measures it.
func renderRowsTheme(t *testing.T, ed *Editor, results []calc.LineResult, width, height int, th *theme) []string {
	t.Helper()
	lay := newLayout(width, height, results)
	ed.SetRowHeights(rowHeights(results))
	ed.Follow(lay.editH, lay.textW)
	var b strings.Builder
	renderEditor(&b, ed, results, lay, th, nil)
	rows := strings.Split(b.String(), "\n")
	for i, r := range rows {
		if w := lipgloss.Width(r); w != width {
			t.Fatalf("row %d %q is %d columns wide, want %d", i, r, w, width)
		}
	}
	return rows
}

func TestNewLayoutResultsColumnWidth(t *testing.T) {
	cases := []struct {
		name    string
		width   int
		results []calc.LineResult
		resW    int
	}{
		{"minimum 12", 80, []calc.LineResult{res("42")}, 12},
		{"widest + 2", 80, []calc.LineResult{res("$1,234,567.89")}, 15},
		{"capped at 45%", 80, []calc.LineResult{res(strings.Repeat("9", 50))}, 36},
		{"error reserves the warning sign", 80, []calc.LineResult{{Err: errors.New("x")}}, 12},
		{"widest grid row, not the one-line text", 80, []calc.LineResult{grid("[1000, 2000; 3000, 4000]", "⎡1000  2000⎤", "⎣3000  4000⎦")}, 14},
	}
	for _, c := range cases {
		lay := newLayout(c.width, 10, c.results)
		if lay.resW != c.resW || lay.textW != c.width-c.resW || lay.editH != 9 {
			t.Errorf("%s: resW=%d textW=%d editH=%d, want resW=%d textW=%d editH=9",
				c.name, lay.resW, lay.textW, lay.editH, c.resW, c.width-c.resW)
		}
	}
}

func TestRenderEditorRightAlignsResults(t *testing.T) {
	ed := NewEditor("rent = $1,200\n\n2 + 2")
	results := []calc.LineResult{res("$1,200"), {}, res("4")}
	rows := renderRows(t, ed, results, 30, 5) // resW 12, textW 18

	want := []string{
		"rent = $1,200     " + "     $1,200 ",
		"                  " + "            ",
		"2 + 2             " + "          4 ",
		strings.Repeat(" ", 30),
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d = %q, want %q", i, rows[i], want[i])
		}
	}
}

func TestRenderEditorTruncatesLongResultOnTheLeft(t *testing.T) {
	ed := NewEditor("2^70")
	rows := renderRows(t, ed, []calc.LineResult{res("1,180,591,620,717,411,303,424")}, 40, 2)
	// resW = 18 (45% of 40): gap, 16 columns of result, margin.
	if want := "2^70" + strings.Repeat(" ", 18) + " …717,411,303,424 "; rows[0] != want {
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
	rows := renderRows(t, ed, results, 30, 8) // resW 12, textW 18

	blank := strings.Repeat(" ", 18)
	want := []string{
		"A = [1, 2; 3, 4]  " + "     ⎡1  2⎤ ",
		blank + "     ⎣3  4⎦ ",
		"2 + 2             " + "          4 ",
		"B'                " + "   ⎡1  2.5⎤ ",
		blank + "   ⎢3   -4⎥ ",
		blank + "   ⎣5    6⎦ ",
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

func TestRenderEditorGridRowsShareTheCursorLineBackground(t *testing.T) {
	ed := NewEditor("M\nN")
	results := []calc.LineResult{grid("[1; 2]", "⎡1⎤", "⎣2⎦"), grid("[3; 4]", "⎡3⎤", "⎣4⎦")}
	th := plainTheme()
	// dots marks every blank cell painted with the cursor line's background.
	dots := lipgloss.NewStyle().Transform(func(s string) string { return strings.ReplaceAll(s, " ", "·") })
	th.curRow[stPlain] = dots

	rows := renderRowsTheme(t, ed, results, 20, 5, th) // resW 12, textW 8
	want := []string{
		"M·······" + "········⎡1⎤·",
		"········" + "········⎣2⎦·",
		"N       " + "        ⎡3⎤ ",
		"        " + "        ⎣4⎦ ",
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d = %q, want %q", i, rows[i], want[i])
		}
	}
}

func TestRenderEditorTruncatesEveryGridRowAlike(t *testing.T) {
	ed := NewEditor("M")
	rows := renderRows(t, ed, []calc.LineResult{grid("[1000, 2000; 3000, 4000]", "⎡1000  2000⎤", "⎣3000  4000⎦")}, 20, 3)
	// resW 12 (the minimum; 45% of 20 is 9): gap, 10 columns of result, margin.
	want := []string{"M       " + " …00  2000⎤ ", "        " + " …00  4000⎦ "}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d = %q, want %q", i, rows[i], want[i])
		}
	}
}

func TestRenderEditorSwatchBeforeColorResult(t *testing.T) {
	ed := NewEditor("#f80\n#ff8800 in dec")
	results := []calc.LineResult{{Text: "#FF8800", Color: "#FF8800"}, res("16746496")}
	rows := renderRows(t, ed, results, 30, 3) // resW 12, textW 18
	want := []string{
		"#f80              " + " ██ #FF8800 ",
		"#ff8800 in dec    " + "   16746496 ",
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

	rows := renderRows(t, ed, results, 30, 3) // textW 18
	if want := "this line is much…"; !strings.HasPrefix(rows[1], want) {
		t.Errorf("non-cursor row = %q, want prefix %q", rows[1], want)
	}
	if want := "this line is much "; !strings.HasPrefix(rows[0], want) {
		t.Errorf("cursor row at column 0 = %q, want prefix %q (no ellipsis)", rows[0], want)
	}

	ed.End()
	rows = renderRows(t, ed, results, 30, 3)
	// The cursor line scrolls so its end and the cursor cell after it are visible.
	if want := line[len(line)-17:] + " "; !strings.HasPrefix(rows[0], want) {
		t.Errorf("scrolled cursor row = %q, want prefix %q", rows[0], want)
	}
}

func TestRenderEditorErrorMarkerOnlyOnCursorLine(t *testing.T) {
	ed := NewEditor("1/0\n1/0")
	failed := calc.LineResult{Err: errors.New("division by zero")}
	rows := renderRows(t, ed, []calc.LineResult{failed, failed}, 30, 3)
	if !strings.HasSuffix(rows[0], "⚠ ") {
		t.Errorf("cursor row = %q, want a trailing ⚠", rows[0])
	}
	if strings.Contains(rows[1], "⚠") {
		t.Errorf("non-cursor row = %q, want no marker", rows[1])
	}
}

func TestRenderEditorWideRunes(t *testing.T) {
	ed := NewEditor("¥5000 日本\n日本日本日本日本日本日本")
	results := []calc.LineResult{res("¥5,000"), res("")}
	rows := renderRows(t, ed, results, 30, 3) // widths are asserted per row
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

	rows := renderRowsTheme(t, ed, results, 30, 4, th) // widths are asserted per row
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
	rows = renderRowsTheme(t, ed, results, 30, 4, th)
	// Scrolled by 7 columns: the thumb under the left edge is blanked, the rest stay whole.
	if want := " " + strings.Repeat(thumbs, 8) + " "; !strings.HasPrefix(rows[2], want) {
		t.Errorf("scrolled cursor row = %q, want prefix %q", rows[2], want)
	}
}

func TestRenderStatusDropsLeastImportantHints(t *testing.T) {
	const left = "scratch.tumi ● · rates 2h ago" // 30 columns with the leading space
	cases := []struct {
		width int
		want  string
	}{
		{100, " " + left + strings.Repeat(" ", 16) + "^S save  ^Y copy  ^Z undo  ^R rates  F1 help  ^Q quit "},
		{50, " " + left + "   F1 help  ^Q quit "},
		{36, " " + left + "      "},
		{20, " scratch.tumi ● · r…"},
	}
	for _, c := range cases {
		var b strings.Builder
		renderStatus(&b, left, statusHints, c.width, plainTheme())
		if got := b.String(); got != c.want {
			t.Errorf("width %d: status = %q, want %q", c.width, got, c.want)
		}
	}
}
