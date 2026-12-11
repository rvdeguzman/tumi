package tui

import (
	"github.com/charmbracelet/lipgloss"

	"tumi/internal/calc"
)

// palette is the colors of one theme. bg "" leaves the terminal's own background.
type palette struct {
	bg, fg, dim, faint, soft, header string
	result, resultDim                string // results: the cursor line's, and every other line's
	num, unit, op, kw, fn, vr, cmt   string
	label, text, warn                string
	panel, border, sel               string // drawer and help panel
}

// palettes holds every named theme of config.Themes but auto, which picks midnight or paper.
var palettes = map[string]palette{
	"midnight": {bg: "#0d1117", fg: "#c9d1d9", dim: "#6e7681", faint: "#30363d", soft: "#8b949e", header: "#d2a8ff",
		result: "#7ee787", resultDim: "#5ca765",
		num: "#ffa657", unit: "#79c0ff", op: "#ff7b72", kw: "#d2a8ff", fn: "#79c0ff", vr: "#e6edf3", cmt: "#6e7681",
		label: "#a5d6ff", text: "#8b949e", warn: "#d29922",
		panel: "#161b22", border: "#3d444d", sel: "#1f2d3d"},
	"paper": {bg: "#faf6ee", fg: "#2f2a24", dim: "#8f877a", faint: "#e2dacb", soft: "#7d7468", header: "#7b3fb2",
		result: "#2f7d32", resultDim: "#629b61",
		num: "#b55400", unit: "#1d63c9", op: "#c2352a", kw: "#7b3fb2", fn: "#1d63c9", vr: "#2f2a24", cmt: "#9c9385",
		label: "#7a5c2e", text: "#7d7468", warn: "#9a6700",
		panel: "#f3ede1", border: "#cfc4ae", sel: "#e6dcc7"},
	"nord": {bg: "#2e3440", fg: "#d8dee9", dim: "#7b88a1", faint: "#434c5e", soft: "#9aa5b8", header: "#88c0d0",
		result: "#a3be8c", resultDim: "#869b79",
		num: "#b48ead", unit: "#81a1c1", op: "#81a1c1", kw: "#8fbcbb", fn: "#88c0d0", vr: "#eceff4", cmt: "#616e88",
		label: "#ebcb8b", text: "#9aa5b8", warn: "#ebcb8b",
		panel: "#3b4252", border: "#4c566a", sel: "#434c5e"},
	"catppuccin": {bg: "#1e1e2e", fg: "#cdd6f4", dim: "#7f849c", faint: "#313244", soft: "#a6adc8", header: "#cba6f7",
		result: "#a6e3a1", resultDim: "#84b284",
		num: "#fab387", unit: "#89b4fa", op: "#89dceb", kw: "#f5c2e7", fn: "#89b4fa", vr: "#cdd6f4", cmt: "#6c7086",
		label: "#f9e2af", text: "#a6adc8", warn: "#f9e2af",
		panel: "#181825", border: "#45475a", sel: "#313244"},
}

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

// panelStyles are the styles of a drawer or help row, one set for the focused row.
type panelStyles struct {
	fill, label, value, on, off, accent lipgloss.Style
}

// theme holds every style the view uses. The zero theme renders plain text.
type theme struct {
	row                 rowStyles
	base                lipgloss.Style // blank cells of the document area
	bar                 lipgloss.Style // ▎ marking the cursor line
	gutter, gutterCur   lipgloss.Style
	rule, ruleTitle     lipgloss.Style // a header line drawn as a section rule
	leader              lipgloss.Style
	result, curResult   lipgloss.Style
	warn                lipgloss.Style // ⚠ on the cursor line when its line failed
	frame, frameTitle   lipgloss.Style
	status, statusWarn  lipgloss.Style
	panel               [2]panelStyles // [focused]
	panelTitle          lipgloss.Style
	panelGroup          lipgloss.Style
	panelDim, panelRule lipgloss.Style
	panelBorder         lipgloss.Style
	helpHeading         lipgloss.Style
	helpResult          lipgloss.Style
}

// newTheme builds the theme named name (one of config.Themes). auto picks midnight on a dark
// terminal and paper on a light one, keeping the terminal's background.
func newTheme(name string, dark bool) *theme {
	p, ok := palettes[name]
	if !ok { // config.ThemeAuto
		p = palettes["paper"]
		if dark {
			p = palettes["midnight"]
		}
		p.bg = ""
	}
	c := func(hex string) lipgloss.Color { return lipgloss.Color(hex) }
	base := lipgloss.NewStyle()
	if p.bg != "" {
		base = base.Background(c(p.bg))
	}
	fg := func(hex string) lipgloss.Style { return base.Foreground(c(hex)) }

	var row rowStyles
	row[calc.TokNumber] = fg(p.num)
	row[calc.TokUnit] = fg(p.unit)
	row[calc.TokOperator] = fg(p.op)
	row[calc.TokKeyword] = fg(p.kw)
	row[calc.TokFunction] = fg(p.fn)
	row[calc.TokVariable] = fg(p.vr)
	row[calc.TokConstant] = fg(p.num)
	row[calc.TokComment] = fg(p.cmt).Italic(true)
	row[calc.TokHeader] = fg(p.header).Bold(true)
	row[calc.TokLabel] = fg(p.label)
	row[calc.TokText] = fg(p.text)
	row[stPlain] = fg(p.fg)
	row[stCursor] = fg(p.fg).Reverse(true)
	row[stSelect] = fg(p.fg).Background(c(p.sel))

	panel := lipgloss.NewStyle().Background(c(p.panel))
	pfg := func(hex string) lipgloss.Style { return panel.Foreground(c(hex)) }
	sel := lipgloss.NewStyle().Background(c(p.sel))
	sfg := func(hex string) lipgloss.Style { return sel.Foreground(c(hex)) }

	return &theme{
		row:        row,
		base:       base,
		bar:        fg(p.result),
		gutter:     fg(p.faint),
		gutterCur:  fg(p.dim),
		rule:       fg(p.faint),
		ruleTitle:  fg(p.header).Bold(true),
		leader:     fg(p.faint),
		result:     fg(p.resultDim),
		curResult:  fg(p.result),
		warn:       fg(p.warn),
		frame:      fg(p.border),
		frameTitle: fg(p.dim),
		status:     fg(p.dim),
		statusWarn: fg(p.warn),
		panel: [2]panelStyles{
			{fill: panel, label: pfg(p.soft), value: pfg(p.fg), on: pfg(p.result), off: pfg(p.dim), accent: pfg(p.result)},
			{fill: sel, label: sfg(p.fg).Bold(true), value: sfg(p.result).Bold(true), on: sfg(p.result).Bold(true), off: sfg(p.dim), accent: sfg(p.result)},
		},
		panelTitle:  pfg(p.fg).Bold(true),
		panelGroup:  pfg(p.dim).Bold(true),
		panelDim:    pfg(p.dim),
		panelRule:   pfg(p.border),
		panelBorder: pfg(p.border),
		helpHeading: pfg(p.header).Bold(true),
		helpResult:  pfg(p.result),
	}
}
