// Package tui is the full-screen tumi editor: a centred document with live results on the
// right of each line, and a settings drawer that applies changes as they are made.
package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"tumi/internal/calc"
	"tumi/internal/config"
	"tumi/internal/rates"
)

const (
	autosaveDelay  = 500 * time.Millisecond
	flashDuration  = 2 * time.Second
	refreshTimeout = 10 * time.Second
	wheelStep      = 3
)

var statusHints = []hint{{"F2 settings", 1}, {"F1 help", 2}}

// evaluator is the part of *calc.Engine the model uses.
type evaluator interface {
	EvalDocument(lines []string, now time.Time) []calc.LineResult
	SetRates(r calc.Rates)
	SetOptions(o calc.Options)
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

	settings  config.Settings // as saved; a --vim flag shows only in vim
	dark      bool            // the terminal background is dark, for the auto theme
	drawer    bool            // the settings drawer is open
	drawerRow int             // the focused row of settingRows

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

// Run opens path in the full-screen editor with settings s, and vim keys when vimKeys is set
// (a flag may override s.Vim for this run). A missing file starts with seed and is created on
// the first save; with no seed it starts empty and unmodified. Changes in the settings drawer
// are saved with config.Save.
func Run(path, seed string, s config.Settings, vimKeys bool) error {
	text, exists, err := loadDoc(path)
	if err != nil {
		return err
	}
	saved := 0
	if !exists && seed != "" {
		text, saved = seed, -1
	}
	r, stale := rates.Cached()
	dark := guessDark(os.Getenv("COLORFGBG"))
	if s.Theme == config.ThemeAuto {
		// Only auto asks the terminal, and before Bubble Tea owns stdin: some terminals never
		// answer, which stalls startup.
		dark = lipgloss.HasDarkBackground()
	}
	m := newModel(NewEditor(text), calc.NewEngine(r), path, s, newTheme(s.Theme, dark), time.Now)
	m.dark = dark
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

// guessDark reads COLORFGBG ("15;0": foreground;background), which some terminals set, without
// querying the terminal; light backgrounds are colors 7 and 15. Unset means dark.
func guessDark(colorfgbg string) bool {
	bg, err := strconv.Atoi(colorfgbg[strings.LastIndexByte(colorfgbg, ';')+1:])
	return err != nil || bg != 7 && bg != 15
}

func newModel(ed *Editor, eng evaluator, path string, s config.Settings, th *theme, now func() time.Time) *model {
	m := &model{ed: ed, eng: eng, path: path, settings: s, th: th, now: now, dark: true}
	eng.SetOptions(s.CalcOptions())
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
	m.lay = newLayout(m.lay.width, m.lay.height, m.results, view{
		frame: m.settings.Frame, lineNums: m.settings.LineNums, leaders: m.settings.Leaders, drawer: m.drawer,
	})
	m.ed.Follow(m.lay.editH, m.lay.textW)
	return m, cmd
}

// handleKey routes a key to the settings drawer, the help overlay, the keys every mode
// shares, vim keys or plain editing.
func (m *model) handleKey(k tea.KeyMsg) tea.Cmd {
	switch {
	case m.drawer:
		return m.drawerKey(k)
	case m.help:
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
	case "f2", "ctrl+o":
		m.openDrawer()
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

// handleMouse scrolls the document or the help with the wheel, and moves the cursor to a
// click in the document. The settings drawer ignores the mouse.
func (m *model) handleMouse(e tea.MouseMsg) {
	lay := m.lay
	x, y := e.X-lay.border-lay.left, e.Y-lay.border
	switch {
	case e.X >= lay.areaW:
	case m.help && e.Button == tea.MouseButtonWheelUp:
		m.scrollHelp(-wheelStep)
	case m.help && e.Button == tea.MouseButtonWheelDown:
		m.scrollHelp(wheelStep)
	case m.help:
	case e.Button == tea.MouseButtonWheelUp:
		m.ed.ScrollBy(-wheelStep, lay.editH)
	case e.Button == tea.MouseButtonWheelDown:
		m.ed.ScrollBy(wheelStep, lay.editH)
	case e.Button == tea.MouseButtonLeft && e.Action == tea.MouseActionPress && y >= 0 && y < lay.editH:
		m.ed.ClickAt(m.ed.Top()+y, max(0, x))
	}
}

func (m *model) openHelp() {
	m.help, m.helpTop, m.drawer = true, 0, false
	m.helpResults = m.eng.EvalDocument(helpDoc(), m.now())
}

func (m *model) scrollHelp(n int) {
	total := len(helpLines(m.helpResults, helpWidth(m.lay), m.th, m.vim != nil))
	m.helpTop = clamp(m.helpTop+n, 0, max(0, total-helpVisible(m.lay)))
}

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

// statusLeft is the left of the status row: the vim mode and pending keys, the file with ●
// while unsaved, the rates and the angle mode. The frame shows the file and rates instead.
// While a ":" command is typed it is the command line.
func (m *model) statusLeft() string {
	if v := m.vim; v != nil && v.mode == vimCommand {
		return ":" + string(v.cmdline) + "█"
	}
	var parts []string
	if m.vim != nil {
		parts = append(parts, m.vim.status())
	}
	if !m.settings.Frame {
		parts = append(parts, m.fileStatus(), m.ratesStatus())
	}
	parts = append(parts, angleName(m.settings.Radians))
	return strings.Join(parts, " · ")
}

// fileStatus is the document's file name, with ● while it has unsaved changes.
func (m *model) fileStatus() string {
	if m.ed.Version() != m.savedVersion {
		return filepath.Base(m.path) + " ●"
	}
	return filepath.Base(m.path)
}

// statusMsg is a message that replaces the hints: a recent flash, else the cursor line's error.
func (m *model) statusMsg() string {
	row, _ := m.ed.Cursor()
	switch {
	case m.flash != "" && m.now().Before(m.flashUntil):
		return m.flash
	case m.results[row].Err != nil:
		return "⚠ " + m.results[row].Err.Error()
	}
	return ""
}

func (m *model) hints() []hint {
	if m.vim == nil {
		return statusHints
	}
	return vimHints[m.vim.mode]
}

// View draws the document area (frame, document or help, status row) and the settings drawer
// to its right, each row exactly the terminal width.
func (m *model) View() string {
	lay := m.lay
	if lay.width <= 0 || lay.height <= 0 {
		return ""
	}
	var rows []string
	if lay.areaW > 0 {
		if m.help {
			rows = renderHelp(helpLines(m.helpResults, helpWidth(lay), m.th, m.vim != nil), m.helpTop, lay, m.th)
		} else {
			rows = renderEditor(m.ed, m.results, lay, m.th, m.visualSpan())
		}
		if lay.border > 0 {
			rows = renderFrame(rows, "tumi · "+m.fileStatus(), m.ratesStatus(), lay, m.th)
		}
		rows = append(rows, renderStatus(m.statusLeft(), m.hints(), m.statusMsg(), lay, m.th))
	}
	if m.drawer {
		drawer := m.renderDrawer(lay.width-lay.areaW, lay.height)
		if rows == nil {
			rows = drawer
		} else {
			for y := range rows {
				rows[y] += drawer[y]
			}
		}
	}
	return strings.Join(rows, "\n")
}
