package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/rivo/uniseg"

	"tumi/internal/calc"
)

// Tour is the document tumi --demo opens.
const Tour = `# Welcome to tumi
// Type anywhere: every line is calculated as you type. F1 shows the cheat sheet.

# Arithmetic
2 + 3 * 4
(1 + 2) ^ 3 / 9
I paid $20 for lunch and $5 tip

# Percentages
20% of 150
$80 + 15%
10% off $50
30 as a % of 120

# Units
5 km in miles
100 °F in °C
3 cups in ml
10 km/h * 30 min

# Currency
$30 + €20
100 EUR in GBP
5,000 JPY to USD

# Crypto
0.5 BTC in USD
2 ETH in EUR

# Dates and time zones
today + 3 weeks
now in Tokyo
3pm PST in Berlin
fromunix(1700000000)

# Variables and totals
rent = $1,200
utilities = $150
groceries = $400
sum
prev * 12

# Formats
255 in hex
0xFF + 0x10
#ff8800
#f00 + #00f
1e6 in sci

# Functions
sqrt 144
round(pi, 4)
sin(30)  // degrees; a line with just rad switches to radians
log(2, 1024)

# Linear algebra
A = [1, 2; 3, 4]
det(A)
inv(A)
A * [1; 1]
solve([2, 1; 1, 3], [3; 5])

# Functions and derivatives
f(x) = x^2 + 3x
f(2)
ddx(f(x), 2)
d2dx(x^3, 2)
`

// helpSection is one block of the F1 cheat sheet. Examples are evaluated live, in order,
// as one document, so later examples may use earlier variables.
type helpSection struct {
	title    string
	examples []string
}

var helpSections = []helpSection{
	{"Arithmetic", []string{"2 + 3 * 4", "(1 + 2) ^ 3", "-2^2", "17 mod 5", "5!", "2pi", "1,000,000 / 3"}},
	{"Words and prose", []string{"8 times 9", "100 divided by 4", "Rent 1200 + utilities 150", "I paid $20 for lunch and $5 tip"}},
	{"Percentages", []string{"20% of 150", "$80 + 15%", "10% off $50", "5% on $200", "30 as a % of 120", "20% of what is 30"}},
	{"Units", []string{"5 km in miles", "100 °F in °C", "3 cups in ml", "60 mph in km/h", "1 GiB in MB", "10 km/h * 30 min", "30 sq ft in m²"}},
	{"Currency", []string{"$30 + €20", "100 EUR in GBP", "5,000 JPY to USD", "20 euros in dollars"}},
	{"Crypto", []string{"0.5 BTC in USD", "1 ETH in EUR", "1000 DOGE in USD"}},
	{"Dates and time zones", []string{"today + 3 weeks", "tomorrow - 1 month", "now in Tokyo", "London time", "3pm PST in Berlin", "fromunix(1700000000)", "now in unix"}},
	{"Variables and totals", []string{"price = $40", "qty = 3", "price * qty", "prev + 10%", "sum", "avg"}},
	{"Formats", []string{"255 in hex", "0xFF + 0x10", "0b1010 + 0xF", "12 in binary", "1e6 in sci", "0x1F << 2"}},
	{"Colors", []string{"#ff8800", "#f80", "#f00 + #00f", "#ff8800 in dec", "16746496 in color"}},
	{"Functions and constants", []string{"sqrt 144", "round(pi, 4)", "log(2, 1024)", "max(3, 7)", "gcd(12, 18)", "pi", "e"}},
	{"Trigonometry (degrees by default)", []string{"sin(30)", "tan 45", "cos(pi rad)", "asin(0.5)", "atan2(1, 1)", "sinh(1)", "rad", "sin(pi/2)", "asin(1)", "deg"}},
	{"Linear algebra", []string{"A = [1, 2; 3, 4]", "det(A)", "inv(A)", "A * [1; 1]", "A'", "rref([1, 2, 3; 4, 5, 6])", "solve([2, 1; 1, 3], [3; 5])", "eig([2, 0; 0, 3])", "cross([1,0,0],[0,1,0])"}},
	{"Vectors and statistics", []string{"v = [1 2 3]", "exp(v)", "sum(v)", "mean(v)", "argmax([0.1 0.7 0.2])", "softmax([1 2 3])", "entropy(9, 5)", "gain([9 5], [6 2], [3 3])", "ncr(5, 2)", "f1(0.8, 0.6)"}},
	{"Functions and derivatives", []string{"f(x) = x^2 + 3x", "f(2)", "ddx(f(x), 2)", "d2dx(x^3, 2)", "ddx(sin(x), 0)"}},
	{"Notation", []string{"# Header line", "Rent: $1,200", "2 + 2 // comment", `"quoted text" 5 + 5`}},
}

// helpKeys documents key bindings. Redo has several bindings because bubbletea v1 cannot tell
// ctrl+shift+z from ctrl+z (see model.editKey).
var helpKeys = [][2]string{
	{"^S", "save now (autosaves after 0.5s)"},
	{"^Y", "copy the current line's result"},
	{"^Z / alt+z  ^]", "undo / redo"},
	{"^R", "refresh exchange rates"},
	{"alt+← →  alt+b f", "move by word"},
	{"alt+⌫  ^W  alt+d", "delete word back / forward"},
	{"^K  ^U", "delete to end / start of line"},
	{"^A ^E  home end", "line start / end"},
	{"pgup pgdn", "page"},
	{"F1  ^_  esc", "toggle this help"},
	{"F2  ^O", "settings: vim keys, theme, decimals..."},
	{"^Q  ^C", "save and quit"},
}

// helpVimKeys documents vim keys; the cheat sheet shows them when vim keys are on.
var helpVimKeys = [][2]string{
	{"i a I A o O", "insert; esc or ^[ back to normal"},
	{"h j k l  w b e  W B E", "move; a count repeats: 3w"},
	{"0 ^ $  gg G  { }", "line start / end, top / bottom, block"},
	{"f F t T  ; ,", "find a character in the line"},
	{"d c y + motion", "dd cc yy, diw ciw yap, d3w"},
	{"x X D C s S r J ~", "edit at the cursor"},
	{"p P  u ^R  .", "put, undo / redo, repeat change"},
	{"v V  o", "select characters / lines, other end"},
	{":w :q :wq :x :q!", "save, quit (q! without saving)"},
	{":12  :rates  :help", "go to line, refresh rates, this help"},
	{":settings  :set", "open the settings drawer"},
}

// helpDoc is the document of all cheat sheet examples, one header line per section.
func helpDoc() []string {
	var doc []string
	for _, s := range helpSections {
		doc = append(doc, "# "+s.title)
		doc = append(doc, s.examples...)
	}
	return doc
}

// helpLines lays out the cheat sheet body at most width columns wide; results holds the
// evaluation of helpDoc(). vimKeys adds the vim keys section.
func helpLines(results []calc.LineResult, width int, th *theme, vimKeys bool) []string {
	exprW := 0
	for _, s := range helpSections {
		for _, ex := range s.examples {
			exprW = max(exprW, uniseg.StringWidth(ex))
		}
	}
	for _, keys := range [][][2]string{helpKeys, helpVimKeys} {
		for _, k := range keys {
			exprW = max(exprW, uniseg.StringWidth(k[0]))
		}
	}

	text := th.panel[0].value
	row := func(left, right string, accent bool) string {
		head := "  " + left + strings.Repeat(" ", max(0, exprW-uniseg.StringWidth(left))) + "  "
		if !accent || right == "" || uniseg.StringWidth(head+right) > width {
			return text.Render(truncateRight(head+right, width))
		}
		return text.Render(head) + th.helpResult.Render(right)
	}
	heading := func(s string) string { return th.helpHeading.Render(truncateRight(s, width)) }

	lines := []string{th.panelTitle.Render(truncateRight("Cheat sheet · ↑↓ scroll · esc closes", width)), ""}
	i := 0
	for _, s := range helpSections {
		lines = append(lines, heading(s.title))
		i++ // the section's header line in helpDoc
		for _, ex := range s.examples {
			line := row(ex, results[i].Text, true)
			if c := results[i].Color; c != "" && lipgloss.Width(line)+swatchW <= width {
				line += th.panel[0].fill.Foreground(lipgloss.Color(c)).Render(" ██")
			}
			lines = append(lines, line)
			i++
		}
		lines = append(lines, "")
	}
	lines = append(lines, heading("Keys"))
	for _, k := range helpKeys {
		lines = append(lines, row(k[0], k[1], false))
	}
	if vimKeys {
		lines = append(lines, "", heading("Vim keys"))
		for _, k := range helpVimKeys {
			lines = append(lines, row(k[0], k[1], false))
		}
	}
	return lines
}

// helpPanelChrome is the number of columns the help panel's borders and padding add.
const helpPanelChrome = 6

// helpWidth is the width of the cheat sheet text: the area inside the frame, less the panel
// chrome and a margin column at each side, at most 96.
func helpWidth(lay layout) int { return clamp(lay.innerW()-helpPanelChrome-2, 0, 96) }

// helpVisible is how many cheat sheet lines fit in the document area.
func helpVisible(lay layout) int { return max(0, lay.editH-2) }

// renderHelp draws the cheat sheet from line top in a panel centred in the document area,
// styled like the settings drawer, and returns lay.editH rows lay.innerW() wide.
func renderHelp(lines []string, top int, lay layout, th *theme) []string {
	rows := make([]string, lay.editH)
	w, cw := lay.innerW(), helpWidth(lay)
	visible := helpVisible(lay)
	if visible == 0 || cw == 0 {
		var b strings.Builder
		fill(&b, th.base, w)
		for y := range rows {
			rows[y] = b.String()
		}
		return rows
	}
	top = clamp(top, 0, max(0, len(lines)-visible))
	x0 := (w - cw - helpPanelChrome) / 2
	st := th.panel[0]
	var b strings.Builder
	for y := range rows {
		b.Reset()
		fill(&b, th.base, x0)
		b.WriteString(th.panelBorder.Render("▏"))
		fill(&b, st.fill, 2)
		line := ""
		if k := top + y - 1; y > 0 && y <= visible && k < len(lines) {
			line = lines[k]
		}
		b.WriteString(line)
		fill(&b, st.fill, cw-lipgloss.Width(line)+2)
		b.WriteString(th.panelBorder.Render("▕"))
		fill(&b, th.base, w-x0-cw-helpPanelChrome)
		rows[y] = b.String()
	}
	return rows
}
