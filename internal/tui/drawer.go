package tui

import (
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/rivo/uniseg"

	"tumi/internal/config"
)

// settingRow is one row of the settings drawer: a setting and the values it cycles through.
// get returns the current value, which may be missing from values (a hand-edited config);
// set applies v to the model and its saved settings.
type settingRow struct {
	group, label, desc string
	values             []string
	get                func(m *model) string
	set                func(m *model, v string)
}

var onOff = []string{"off", "on"}

func onOffValue(on bool) string { return onOff[boolInt(on)] }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

var launchLabels = map[config.Launch]string{
	config.LaunchScratch: "scratch", config.LaunchLast: "last file", config.LaunchBlank: "blank",
}

// toggle is a row that turns field on and off.
func toggle(group, label, desc string, field func(*config.Settings) *bool) settingRow {
	return settingRow{group: group, label: label, desc: desc, values: onOff,
		get: func(m *model) string { return onOffValue(*field(&m.settings)) },
		set: func(m *model, v string) { *field(&m.settings) = v == "on" },
	}
}

var settingRows = []settingRow{
	{group: "Editor", label: "On launch", desc: "What tumi opens when started without a file.",
		values: []string{"scratch", "last file", "blank"},
		get:    func(m *model) string { return launchLabels[m.settings.OnLaunch] },
		set: func(m *model, v string) {
			for l, s := range launchLabels {
				if s == v {
					m.settings.OnLaunch = l
				}
			}
		},
	},
	{group: "Editor", label: "Vim keys", desc: "Modal editing: esc for NORMAL, i to insert, :w :q.",
		values: onOff,
		get:    func(m *model) string { return onOffValue(m.vim != nil) },
		set: func(m *model, v string) {
			m.settings.Vim = v == "on"
			switch {
			case !m.settings.Vim:
				m.vim = nil
			case m.vim == nil:
				m.vim = &vim{}
			}
		},
	},
	toggle("Editor", "Line numbers", "A line-number gutter beside the text.",
		func(s *config.Settings) *bool { return &s.LineNums }),
	{group: "Math", label: "Angle", desc: "How sin, cos and tan read plain numbers. A deg or rad line still switches.",
		values: []string{"deg", "rad"},
		get:    func(m *model) string { return angleName(m.settings.Radians) },
		set:    func(m *model, v string) { m.settings.Radians = v == "rad" },
	},
	{group: "Math", label: "Decimals", desc: "Round every result to fixed places; auto keeps the digits that matter.",
		values: []string{"auto", "0", "2", "4"},
		get: func(m *model) string {
			if m.settings.Decimals == config.DecimalsAuto {
				return "auto"
			}
			return strconv.Itoa(m.settings.Decimals)
		},
		set: func(m *model, v string) {
			n, err := strconv.Atoi(v)
			if err != nil {
				n = config.DecimalsAuto
			}
			m.settings.Decimals = n
		},
	},
	toggle("Math", "Thousands separators", "Group digits as 1,234,567.",
		func(s *config.Settings) *bool { return &s.Thousands }),
	{group: "Appearance", label: "Theme", desc: "Colors of the editor and panels; auto follows the terminal.",
		values: config.Themes,
		get:    func(m *model) string { return m.settings.Theme },
		set: func(m *model, v string) {
			m.settings.Theme = v
			m.th = newTheme(v, m.dark)
		},
	},
	{group: "Appearance", label: "Frame", desc: "A rounded border with the file name and rates.",
		values: []string{"none", "rounded"},
		get:    func(m *model) string { return []string{"none", "rounded"}[boolInt(m.settings.Frame)] },
		set:    func(m *model, v string) { m.settings.Frame = v == "rounded" },
	},
	toggle("Appearance", "Leaders", "Dotted leaders from each line to its result.",
		func(s *config.Settings) *bool { return &s.Leaders }),
}

func angleName(radians bool) string {
	if radians {
		return "rad"
	}
	return "deg"
}

func (m *model) openDrawer() {
	m.help, m.drawer = false, true
}

// drawerKey handles a key while the settings drawer is open.
func (m *model) drawerKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "esc", "f2", "ctrl+o", "q":
		m.drawer = false
	case "up", "k", "shift+tab":
		m.drawerRow = max(0, m.drawerRow-1)
	case "down", "j", "tab":
		m.drawerRow = min(len(settingRows)-1, m.drawerRow+1)
	case " ", "enter", "right", "l":
		m.cycleSetting(1)
	case "left", "h":
		m.cycleSetting(-1)
	case "ctrl+s":
		m.saveNow()
	case "ctrl+q", "ctrl+c":
		return m.quit()
	}
	return nil
}

// cycleSetting moves the focused setting dir values on, applies it live and saves it.
func (m *model) cycleSetting(dir int) {
	r := settingRows[m.drawerRow]
	n := len(r.values)
	i := slices.Index(r.values, r.get(m))
	if i < 0 && dir < 0 {
		i = 0
	}
	r.set(m, r.values[((i+dir)%n+n)%n])
	m.eng.SetOptions(m.settings.CalcOptions())
	m.eval()
	if err := config.Save(m.settings); err != nil {
		m.setFlash("settings not saved: " + err.Error())
	}
}

// renderDrawer draws the settings drawer w columns wide and h rows high: the settings by
// group, then the focused setting's description and the keys, as far as they fit.
func (m *model) renderDrawer(w, h int) []string {
	rows := make([]string, h)
	if w < 8 {
		var b strings.Builder
		fill(&b, m.th.panel[0].fill, w)
		for y := range rows {
			rows[y] = b.String()
		}
		return rows
	}
	th := m.th
	plain := th.panel[0]
	blank := drawerLine(w, plain, false, "", plain.label, "", plain.label, th)

	top := []string{blank, drawerLine(w, plain, false, "Settings", th.panelTitle, "esc", th.panelDim, th), blank}
	focusLine, group := 0, ""
	for i, r := range settingRows {
		if r.group != group {
			if group != "" {
				top = append(top, blank)
			}
			group = r.group
			top = append(top, drawerLine(w, plain, false, strings.ToUpper(group), th.panelGroup, "", plain.label, th))
		}
		focused := i == m.drawerRow
		st := th.panel[boolInt(focused)]
		v, vs := r.get(m), st.value
		switch {
		case slices.Equal(r.values, onOff) && v == "on":
			v, vs = "● on", st.on
		case slices.Equal(r.values, onOff):
			v, vs = "○ off", st.off
		case focused:
			v = "‹ " + v + " ›"
		}
		if focused {
			focusLine = len(top)
		}
		top = append(top, drawerLine(w, st, focused, r.label, st.label, v, vs, th))
	}

	var desc []string
	for _, l := range wrap(settingRows[m.drawerRow].desc, w-6) {
		desc = append(desc, drawerLine(w, plain, false, l, plain.label, "", plain.label, th))
	}
	rule := drawerLine(w, plain, false, strings.Repeat("─", w-6), th.panelRule, "", plain.label, th)
	keys := drawerLine(w, plain, false, "↑↓ move  space change  esc", th.panelDim, "", plain.label, th)
	var bottom []string
	switch room := h - len(top) - 1; {
	case room >= len(desc)+3:
		bottom = slices.Concat([]string{rule}, desc, []string{blank, keys})
	case room >= len(desc)+1:
		bottom = append([]string{rule}, desc...)
	}

	off := clamp(focusLine-h+2, 0, max(0, len(top)-h))
	for y := range rows {
		switch k := y + off; {
		case k < len(top):
			rows[y] = top[k]
		case len(bottom) > 0 && y >= h-1-len(bottom) && y < h-1:
			rows[y] = bottom[y-(h-1-len(bottom))]
		default:
			rows[y] = blank
		}
	}
	return rows
}

// drawerLine draws one drawer row w columns wide: the drawer's left border, ▌ when marked,
// left text from column 3 and right text ending two columns before the edge.
func drawerLine(w int, st panelStyles, marked bool, left string, ls lipgloss.Style, right string, rs lipgloss.Style, th *theme) string {
	var b strings.Builder
	b.WriteString(th.panelBorder.Render("▏"))
	if marked {
		b.WriteString(st.accent.Render("▌"))
	} else {
		fill(&b, st.fill, 1)
	}
	fill(&b, st.fill, 1)
	avail := w - 5
	right = truncateRight(right, avail)
	rw := uniseg.StringWidth(right)
	if right != "" {
		left = truncateRight(left, avail-rw-1)
	} else {
		left = truncateRight(left, avail)
	}
	lw := uniseg.StringWidth(left)
	if left != "" {
		b.WriteString(ls.Render(left))
	}
	fill(&b, st.fill, avail-lw-rw)
	if right != "" {
		b.WriteString(rs.Render(right))
	}
	fill(&b, st.fill, 2)
	return b.String()
}

// wrap breaks s into lines of at most width columns at spaces.
func wrap(s string, width int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		if line != "" && uniseg.StringWidth(line)+1+uniseg.StringWidth(word) > width {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}
