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
