package tui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"tumi/internal/calc"
)

// lenEngine stands in for calc.Engine: each non-blank line evaluates to its rune count.
type lenEngine struct{}

func (lenEngine) EvalDocument(lines []string, _ time.Time) []calc.LineResult {
	out := make([]calc.LineResult, len(lines))
	for i, l := range lines {
		if l != "" {
			out[i].Text = strconv.Itoa(len([]rune(l)))
		}
	}
	return out
}

func (lenEngine) SetRates(calc.Rates) {}

func newTestModel(t *testing.T, text string) (*model, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "doc.tumi")
	m := newModel(NewEditor(text), lenEngine{}, path, plainTheme(), time.Now)
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 6})
	return m, path
}

func send(m *model, msgs ...tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	for _, msg := range msgs {
		_, cmd = m.Update(msg)
	}
	return cmd
}

func TestTypingUpdatesResultsInTheSameFrame(t *testing.T) {
	m, _ := newTestModel(t, "")
	send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("12")})
	first := strings.Split(m.View(), "\n")[0]
	if !strings.HasSuffix(first, " 2 ") {
		t.Fatalf("row after typing = %q, want result 2", first)
	}
	send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("+3")}, tea.KeyMsg{Type: tea.KeyEnter})
	rows := strings.Split(m.View(), "\n")
	if !strings.HasSuffix(rows[0], " 4 ") || strings.TrimSpace(rows[1]) != "" {
		t.Fatalf("rows after enter = %q", rows[:2])
	}
	send(m, tea.KeyMsg{Type: tea.KeyCtrlZ})
	if row, col := m.ed.Cursor(); row != 0 || col != 4 || len(m.results) != 1 {
		t.Fatalf("after undo cursor=(%d,%d) results=%d, want (0,4) and 1", row, col, len(m.results))
	}
}

func TestAutosaveWritesOnlyTheLatestVersion(t *testing.T) {
	m, path := newTestModel(t, "")
	send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
	stale := m.ed.Version()
	send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})

	send(m, saveMsg{stale})
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a superseded autosave wrote the file (stat err %v)", err)
	}
	send(m, saveMsg{m.ed.Version()})
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "12\n" {
		t.Fatalf("file = %q, %v; want %q", got, err, "12\n")
	}
	if strings.Contains(m.statusLeft(), "●") {
		t.Fatalf("status %q still shows unsaved after autosave", m.statusLeft())
	}
}

func TestQuitSavesFirst(t *testing.T) {
	m, path := newTestModel(t, "a")
	send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("b")})
	if cmd := send(m, tea.KeyMsg{Type: tea.KeyCtrlQ}); cmd == nil {
		t.Fatal("ctrl+q returned no command")
	}
	if got, _ := os.ReadFile(path); string(got) != "ba\n" {
		t.Fatalf("file after quit = %q, want %q", got, "ba\n")
	}
}

// gridEngine is lenEngine, except a line "mN" evaluates to the column vector 1..N, which has
// one grid row per entry.
type gridEngine struct{ lenEngine }

func (g gridEngine) EvalDocument(lines []string, now time.Time) []calc.LineResult {
	out := g.lenEngine.EvalDocument(lines, now)
	for i, l := range lines {
		n, err := strconv.Atoi(strings.TrimPrefix(l, "m"))
		if !strings.HasPrefix(l, "m") || err != nil || n < 2 {
			continue
		}
		entries := make([]string, n)
		out[i].Rows = make([]string, n)
		for k := range n {
			entries[k] = strconv.Itoa(k + 1)
			left, right := "⎢", "⎥"
			switch k {
			case 0:
				left, right = "⎡", "⎤"
			case n - 1:
				left, right = "⎣", "⎦"
			}
			out[i].Rows[k] = left + entries[k] + right
		}
		out[i].Text = "[" + strings.Join(entries, "; ") + "]"
	}
	return out
}

// gridModel returns a 40-column model of the given height evaluating with gridEngine.
func gridModel(t *testing.T, text string, height int) *model {
	t.Helper()
	m := newModel(NewEditor(text), gridEngine{}, filepath.Join(t.TempDir(), "doc.tumi"), plainTheme(), time.Now)
	m.Update(tea.WindowSizeMsg{Width: 40, Height: height})
	return m
}

// editRows returns the document rows of the view, without the status row.
func editRows(m *model) []string {
	rows := strings.Split(m.View(), "\n")
	return rows[:len(rows)-1]
}

func assertCursorRow(t *testing.T, m *model, want int) {
	t.Helper()
	if row, _ := m.ed.Cursor(); row != want {
		t.Fatalf("cursor on line %d, want %d", row, want)
	}
}

func TestCursorOnAGridKeepsAllItsRowsInView(t *testing.T) {
	m := gridModel(t, "a\nb\nc\nm3\nd", 5) // 4 document rows
	send(m, tea.KeyMsg{Type: tea.KeyDown}, tea.KeyMsg{Type: tea.KeyDown}, tea.KeyMsg{Type: tea.KeyDown})
	assertCursorRow(t, m, 3)
	rows := editRows(m)
	if !strings.HasPrefix(rows[0], "c ") || !strings.HasPrefix(rows[1], "m3 ") {
		t.Fatalf("view starts %q, %q; want lines c and m3", rows[0], rows[1])
	}
	for i, want := range []string{"⎡1⎤", "⎢2⎥", "⎣3⎦"} {
		if !strings.HasSuffix(rows[1+i], " "+want+" ") {
			t.Errorf("row %d = %q, want grid row %q", 1+i, rows[1+i], want)
		}
	}
	if got := strings.TrimSpace(rows[2]); got != "⎢2⎥" {
		t.Errorf("a grid's lower row shows %q, want only the grid row", got)
	}
}

func TestClickOnAGridRowLandsOnItsLine(t *testing.T) {
	m := gridModel(t, "m2\nxyz\nq", 6)
	click := func(x, y int) tea.MouseMsg {
		return tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}
	}
	cases := []struct {
		x, y, row, col int
	}{
		{0, 1, 0, 2}, // the grid's second row: end of its line
		{1, 2, 1, 1}, // the line after the grid
		{0, 3, 2, 0},
		{0, 4, 2, 1}, // past the document: its end
	}
	for _, c := range cases {
		send(m, click(c.x, c.y))
		if row, col := m.ed.Cursor(); row != c.row || col != c.col {
			t.Errorf("click at (%d,%d): cursor (%d,%d), want (%d,%d)", c.x, c.y, row, col, c.row, c.col)
		}
	}
}

func TestPageKeysCountScreenRows(t *testing.T) {
	m := gridModel(t, "m3\na\nb\nc\nd\ne\nf\ng\nh", 5) // 4 document rows: a page is 3
	send(m, tea.KeyMsg{Type: tea.KeyPgDown})
	assertCursorRow(t, m, 1) // three rows below the grid's first row is line a
	if rows := editRows(m); !strings.HasPrefix(rows[0], "a ") {
		t.Fatalf("after pgdown the view starts %q, want line a", rows[0])
	}
	send(m, tea.KeyMsg{Type: tea.KeyPgDown})
	assertCursorRow(t, m, 4)
	send(m, tea.KeyMsg{Type: tea.KeyPgUp})
	assertCursorRow(t, m, 1)
	send(m, tea.KeyMsg{Type: tea.KeyPgUp})
	assertCursorRow(t, m, 0)
	if rows := editRows(m); !strings.HasSuffix(rows[2], " ⎣3⎦ ") {
		t.Fatalf("back at the top row 2 = %q, want the grid's last row", rows[2])
	}
}

func TestWheelScrollsScreenRowsPastAGrid(t *testing.T) {
	m := gridModel(t, "a\nb\nc\nd\ne\nm3", 4) // 3 document rows
	send(m, tea.KeyMsg{Type: tea.KeyCtrlEnd})
	if rows := editRows(m); !strings.HasPrefix(rows[0], "m3 ") {
		t.Fatalf("at the end the view starts %q, want the grid line", rows[0])
	}
	send(m, tea.MouseMsg{Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress})
	// The grid no longer fits, so the cursor moves to the last line that does: e.
	assertCursorRow(t, m, 4)
	if rows := editRows(m); !strings.HasPrefix(rows[0], "c ") || !strings.HasPrefix(rows[2], "e ") {
		t.Fatalf("after wheel up the view is %q, want lines c to e", rows)
	}
}
