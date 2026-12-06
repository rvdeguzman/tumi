// Package tui is the full-screen tumi editor: a document on the left, live results on the right.
package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"tumi/internal/calc"
	"tumi/internal/rates"
)

const (
	autosaveDelay  = 500 * time.Millisecond
	flashDuration  = 2 * time.Second
	refreshTimeout = 10 * time.Second
	wheelStep      = 3
)

var statusHints = []hint{
	{"^S save", 3}, {"^Y copy", 5}, {"^Z undo", 4}, {"^R rates", 6}, {"F1 help", 1}, {"^Q quit", 2},
}

// evaluator is the part of *calc.Engine the model uses.
type evaluator interface {
	EvalDocument(lines []string, now time.Time) []calc.LineResult
	SetRates(r calc.Rates)
}

type (
	tickMsg  struct{}
	saveMsg  struct{ version int }
	ratesMsg struct {
		rates calc.Rates
		err   error
	}
	copiedMsg struct{ err error }
)

type model struct {
	ed      *Editor
	eng     evaluator
	results []calc.LineResult
	th      *theme
	lay     layout
	now     func() time.Time

	path         string
	savedVersion int

	refresh      func(context.Context) (calc.Rates, error)
	ratesUpdated time.Time
	ratesBusy    bool
	ratesFailed  bool

	help        bool
	helpTop     int
	helpResults []calc.LineResult

	flash      string
	flashUntil time.Time
	quitArmed  bool // a save failed on quit; the next quit key leaves without saving

	vim *vim // nil unless vim keys are on
}

// Run opens path in the full-screen editor, with vim keys when vimKeys is set. A missing file
// starts with seed and is created on the first save; with no seed it starts empty and unmodified.
func Run(path, seed string, vimKeys bool) error {
	text, exists, err := loadDoc(path)
	if err != nil {
		return err
	}
	saved := 0
	if !exists && seed != "" {
		text, saved = seed, -1
	}
	r, stale := rates.Cached()
	lipgloss.HasDarkBackground() // query the terminal before Bubble Tea owns stdin
	m := newModel(NewEditor(text), calc.NewEngine(r), path, defaultTheme(), time.Now)
	m.savedVersion = saved
	m.ratesUpdated = r.Updated
	m.refresh = rates.Refresh
	m.ratesBusy = stale
	if vimKeys {
		m.vim = &vim{}
	}
	_, err = tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	return err
}

func newModel(ed *Editor, eng evaluator, path string, th *theme, now func() time.Time) *model {
	m := &model{ed: ed, eng: eng, path: path, th: th, now: now}
	m.eval()
	return m
}

func (m *model) Init() tea.Cmd {
	if m.ratesBusy {
		return tea.Batch(tick(), m.fetchRates())
	}
	return tick()
}

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *model) eval() {
	m.results = m.eng.EvalDocument(m.ed.Strings(), m.now())
	m.ed.SetRowHeights(rowHeights(m.results))
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	version := m.ed.Version()
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.lay.width, m.lay.height = msg.Width, msg.Height
	case tea.KeyMsg:
		cmd = m.handleKey(msg)
	case tea.MouseMsg:
		m.handleMouse(msg)
	case tickMsg:
		m.eval() // keeps now/today/time current
		cmd = tick()
	case saveMsg:
		if msg.version == m.ed.Version() {
			if err := m.save(); err != nil {
				m.setFlash("autosave failed: " + err.Error())
			}
		}
	case ratesMsg:
		m.ratesBusy = false
		m.ratesFailed = msg.err != nil
		if msg.err == nil {
			m.eng.SetRates(msg.rates)
			m.ratesUpdated = msg.rates.Updated
			m.eval()
		}
	case copiedMsg:
		if msg.err != nil {
			m.setFlash("copy failed: " + msg.err.Error())
		} else {
			m.setFlash("copied")
		}
	}
	if v := m.ed.Version(); v != version {
		m.eval() // live calculation: results change in the same frame as the edit
		save := tea.Tick(autosaveDelay, func(time.Time) tea.Msg { return saveMsg{v} })
		cmd = tea.Batch(cmd, save)
	}
	if m.vim != nil && m.vim.mode != vimInsert {
		m.ed.ontoChar() // Normal and Visual mode keep the cursor on a character
	}
	m.lay = newLayout(m.lay.width, m.lay.height, m.results)
	m.ed.Follow(m.lay.editH, m.lay.textW)
	return m, cmd
}

// handleKey routes a key to the help overlay, the keys every mode shares, vim keys or plain
// editing.
func (m *model) handleKey(k tea.KeyMsg) tea.Cmd {
	if m.help {
		return m.handleHelpKey(k)
	}
	if cmd, ok := m.appKey(k.String()); ok {
		return cmd
	}
	if m.vim != nil {
		return m.vimKey(k)
	}
	return m.editKey(k)
}

// appKey runs the keys that work in every mode; it reports false for any other key.
func (m *model) appKey(key string) (tea.Cmd, bool) {
	switch key {
	case "ctrl+s":
		m.saveNow()
	case "ctrl+y":
		return m.copyResult(), true
	case "f1", "ctrl+_":
		m.openHelp()
	case "ctrl+q", "ctrl+c":
		return m.quit(), true
	default:
		return nil, false
	}
	return nil, true
}

// editKey maps keys to editor actions. Bubble Tea v1 reads legacy terminal input, so some
// combinations never arrive as such:
//   - ctrl+shift+z sends the same byte as ctrl+z; redo is alt+z (Option as Meta/Esc+) or ctrl+].
//   - macOS terminals send option+←/→ as ESC b / ESC f ("alt+b"/"alt+f") or as CSI 1;3D/C
//     ("alt+left"/"alt+right"); both are bound. ctrl+←/→ usually belongs to Mission Control.
func (m *model) editKey(k tea.KeyMsg) tea.Cmd {
	if k.Paste {
		m.ed.Paste(string(k.Runes))
		return nil
	}
	if (k.Type == tea.KeyRunes || k.Type == tea.KeySpace) && !k.Alt {
		m.ed.Type(k.Runes)
		return nil
	}
	ed := m.ed
	switch k.String() {
	case "enter", "ctrl+j":
		ed.Newline()
	case "tab":
		ed.Tab()
	case "backspace", "ctrl+h":
		ed.Backspace()
	case "delete", "ctrl+d":
		ed.Delete()
	case "alt+backspace", "alt+ctrl+h", "ctrl+w":
		ed.DeleteWordBack()
	case "alt+d", "alt+delete":
		ed.DeleteWordForward()
	case "ctrl+k":
		ed.KillToEOL()
	case "ctrl+u":
		ed.KillToBOL()
	case "left", "ctrl+b":
		ed.Left()
	case "right", "ctrl+f":
		ed.Right()
	case "up", "ctrl+p":
		ed.Up()
	case "down", "ctrl+n":
		ed.Down()
	case "alt+left", "ctrl+left", "alt+b":
		ed.WordLeft()
	case "alt+right", "ctrl+right", "alt+f":
		ed.WordRight()
	case "home", "ctrl+a":
		ed.Home()
	case "end", "ctrl+e":
		ed.End()
	case "ctrl+home", "alt+<":
		ed.DocStart()
	case "ctrl+end", "alt+>":
		ed.DocEnd()
	case "pgup":
		ed.PageUp(m.lay.editH)
	case "pgdown":
		ed.PageDown(m.lay.editH)
	case "ctrl+z":
		ed.Undo()
	case "alt+z", "alt+Z", "ctrl+]":
		ed.Redo()
	case "ctrl+r":
		return m.refreshRates()
	}
	return nil
}

func (m *model) saveNow() {
	if err := m.save(); err != nil {
		m.setFlash("save failed: " + err.Error())
	} else {
		m.setFlash("saved")
	}
}

func (m *model) refreshRates() tea.Cmd {
	if m.ratesBusy {
		return nil
	}
	return m.fetchRates()
}

func (m *model) handleHelpKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "esc", "f1", "ctrl+_", "q":
		m.help = false
	case "up", "k":
		m.scrollHelp(-1)
	case "down", "j":
		m.scrollHelp(1)
	case "pgup":
		m.scrollHelp(-helpVisible(m.lay))
	case "pgdown", " ":
		m.scrollHelp(helpVisible(m.lay))
	case "ctrl+q", "ctrl+c":
		return m.quit()
	}
	return nil
}

func (m *model) handleMouse(e tea.MouseMsg) {
	switch {
	case m.help && e.Button == tea.MouseButtonWheelUp:
		m.scrollHelp(-wheelStep)
	case m.help && e.Button == tea.MouseButtonWheelDown:
		m.scrollHelp(wheelStep)
	case m.help:
	case e.Button == tea.MouseButtonWheelUp:
		m.ed.ScrollBy(-wheelStep, m.lay.editH)
	case e.Button == tea.MouseButtonWheelDown:
		m.ed.ScrollBy(wheelStep, m.lay.editH)
	case e.Button == tea.MouseButtonLeft && e.Action == tea.MouseActionPress && e.Y < m.lay.editH:
		m.ed.ClickAt(m.ed.Top()+e.Y, e.X)
	}
}

func (m *model) openHelp() {
	m.help, m.helpTop = true, 0
	m.helpResults = m.eng.EvalDocument(helpDoc(), m.now())
}

func (m *model) scrollHelp(n int) {
	total := len(helpLines(m.helpResults, m.helpWidth(), m.th, m.vim != nil))
	m.helpTop = clamp(m.helpTop+n, 0, max(0, total-helpVisible(m.lay)))
}

func (m *model) helpWidth() int { return max(0, m.lay.width-helpBoxChrome) }

func (m *model) setFlash(s string) {
	m.flash, m.flashUntil = s, m.now().Add(flashDuration)
}

// save writes the document when it changed since the last save.
func (m *model) save() error {
	v := m.ed.Version()
	if v == m.savedVersion {
		return nil
	}
	if err := saveDoc(m.path, m.ed.Text()); err != nil {
		return err
	}
	m.savedVersion = v
	return nil
}

func (m *model) quit() tea.Cmd {
	if err := m.save(); err != nil && !m.quitArmed {
		m.quitArmed = true
		m.flash, m.flashUntil = "save failed: "+err.Error()+" (quit again to discard)", m.now().Add(time.Hour)
		return nil
	}
	return tea.Quit
}

func (m *model) copyResult() tea.Cmd {
	row, _ := m.ed.Cursor()
	text := m.results[row].Text
	if text == "" {
		m.setFlash("nothing to copy")
		return nil
	}
	return func() tea.Msg { return copiedMsg{copyToClipboard(text)} }
}

func (m *model) fetchRates() tea.Cmd {
	m.ratesBusy = true
	refresh := m.refresh
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), refreshTimeout)
		defer cancel()
		r, err := refresh(ctx)
		return ratesMsg{r, err}
	}
}

func (m *model) ratesStatus() string {
	switch {
	case m.ratesBusy:
		return "updating…"
	case m.ratesFailed:
		return "offline"
	case m.ratesUpdated.IsZero():
		return "no rates"
	}
	return "rates " + ago(m.now().Sub(m.ratesUpdated))
}

func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	}
	return fmt.Sprintf("%dd ago", int(d/(24*time.Hour)))
}

func (m *model) statusLeft() string {
	if v := m.vim; v != nil && v.mode == vimCommand {
		return ":" + string(v.cmdline) + "█"
	}
	parts := []string{filepath.Base(m.path)}
	if m.ed.Version() != m.savedVersion {
		parts[0] += " ●"
	}
	if m.vim != nil {
		parts = append([]string{m.vim.status()}, parts...)
	}
	parts = append(parts, m.ratesStatus())
	row, _ := m.ed.Cursor()
	switch {
	case m.flash != "" && m.now().Before(m.flashUntil):
		parts = append(parts, m.flash)
	case m.results[row].Err != nil:
		parts = append(parts, "⚠ "+m.results[row].Err.Error())
	}
	return strings.Join(parts, " · ")
}

func (m *model) hints() []hint {
	if m.vim == nil {
		return statusHints
	}
	return vimHints[m.vim.mode]
}

func (m *model) View() string {
	if m.lay.width <= 0 || m.lay.height <= 0 {
		return ""
	}
	var b strings.Builder
	if m.help {
		renderHelp(&b, helpLines(m.helpResults, m.helpWidth(), m.th, m.vim != nil), m.helpTop, m.lay, m.th)
	} else {
		renderEditor(&b, m.ed, m.results, m.lay, m.th, m.visualSpan())
	}
	if m.lay.editH > 0 {
		b.WriteByte('\n')
	}
	renderStatus(&b, m.statusLeft(), m.hints(), m.lay.width, m.th)
	return b.String()
}
