package tui

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// vimModel returns a model with vim keys on, holding text with the cursor where "|" is.
func vimModel(t *testing.T, text string) (*model, string) {
	t.Helper()
	i := strings.Index(text, "|")
	if i < 0 {
		t.Fatalf("start text %q has no | cursor", text)
	}
	before := text[:i]
	m, path := newTestModel(t, before+text[i+1:])
	m.vim = &vim{}
	row := strings.Count(before, "\n")
	col := utf8.RuneCountInString(before[strings.LastIndex(before, "\n")+1:])
	m.ed.SetCursor(pos{row, col})
	return m, path
}

var namedKeys = map[string]tea.KeyType{
	"<esc>": tea.KeyEscape, "<cr>": tea.KeyEnter, "<bs>": tea.KeyBackspace, "<c-r>": tea.KeyCtrlR,
	"<left>": tea.KeyLeft, "<right>": tea.KeyRight, "<up>": tea.KeyUp, "<down>": tea.KeyDown,
}

// keyMsgs turns vim notation ("ciwfoo<esc>") into key messages, one per key.
func keyMsgs(s string) []tea.Msg {
	var msgs []tea.Msg
	for s != "" {
		if j := strings.IndexByte(s, '>'); s[0] == '<' && j > 0 {
			if kt, ok := namedKeys[s[:j+1]]; ok {
				msgs = append(msgs, tea.KeyMsg{Type: kt})
				s = s[j+1:]
				continue
			}
		}
		r, n := utf8.DecodeRuneInString(s)
		if r == ' ' {
			msgs = append(msgs, tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
		} else {
			msgs = append(msgs, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		}
		s = s[n:]
	}
	return msgs
}

// showCursor returns the buffer with "|" before the cursor.
func showCursor(e *Editor) string {
	lines := e.Strings()
	r, c := e.Cursor()
	rs := []rune(lines[r])
	lines[r] = string(rs[:c]) + "|" + string(rs[c:])
	return strings.Join(lines, "\n")
}

func TestVimKeys(t *testing.T) {
	cases := []struct {
		name, start, keys, want string
		mode                    vimMode
	}{
		// motions
		{"h", "ab|cd", "h", "a|bcd", vimNormal},
		{"h stops at line start", "a|b", "5h", "|ab", vimNormal},
		{"l with count", "|abcd", "2l", "ab|cd", vimNormal},
		{"l stays on the last character", "abc|d", "5l", "abc|d", vimNormal},
		{"arrows", "|ab\ncd", "<right><down>", "ab\nc|d", vimNormal},
		{"j keeps the column", "abc|d\nx\nabcd", "jj", "abcd\nx\nabc|d", vimNormal},
		{"j onto a short line", "abc|d\nx", "j", "abcd\n|x", vimNormal},
		{"k with count", "ab\ncd\ne|f", "2k", "a|b\ncd\nef", vimNormal},
		{"w", "|foo bar.baz qux", "w", "foo |bar.baz qux", vimNormal},
		{"w with count stops at punctuation", "|foo bar.baz qux", "3w", "foo bar.|baz qux", vimNormal},
		{"w crosses lines", "foo |bar\nbaz", "w", "foo bar\n|baz", vimNormal},
		{"w stops on an empty line", "|foo\n\nbar", "w", "foo\n|\nbar", vimNormal},
		{"W", "|foo bar.baz qux", "2W", "foo bar.baz |qux", vimNormal},
		{"b", "foo bar.baz |qux", "b", "foo bar.|baz qux", vimNormal},
		{"b with count", "foo bar.baz |qux", "3b", "foo |bar.baz qux", vimNormal},
		{"b crosses lines", "foo\n|bar", "b", "|foo\nbar", vimNormal},
		{"B", "foo bar.baz |qux", "B", "foo |bar.baz qux", vimNormal},
		{"e", "|foo bar", "e", "fo|o bar", vimNormal},
		{"e with count", "|foo bar", "2e", "foo ba|r", vimNormal},
		{"E", "|a.b c", "E", "a.|b c", vimNormal},
		{"0", "  ab|c", "0", "|  abc", vimNormal},
		{"^", "|  abc", "^", "  |abc", vimNormal},
		{"$", "|  abc", "$", "  ab|c", vimNormal},
		{"$ then j stays at line ends", "|ab\nabcd", "$j", "ab\nabc|d", vimNormal},
		{"gg", "a\nb\n|c", "gg", "|a\nb\nc", vimNormal},
		{"G", "|a\nb\nc", "G", "a\nb\n|c", vimNormal},
		{"count G", "|a\nb\nc", "2G", "a\n|b\nc", vimNormal},
		{"count G past the end", "|a\nb\nc", "9G", "a\nb\n|c", vimNormal},
		{":n goes to a line", "|a\n  b\nc", ":2<cr>", "a\n  |b\nc", vimNormal},
		{"f", "|a-b-c-d", "f-", "a|-b-c-d", vimNormal},
		{"f with count", "|a-b-c-d", "2f-", "a-b|-c-d", vimNormal},
		{"f not found stays", "|a-b", "fz", "|a-b", vimNormal},
		{"t", "|a-b-c-d", "tc", "a-b|-c-d", vimNormal},
		{"F", "a-b-c-|d", "F-", "a-b-c|-d", vimNormal},
		{"T", "a-b-c-|d", "Tb", "a-b|-c-d", vimNormal},
		{"; repeats f", "|a-b-c-d", "f-;", "a-b|-c-d", vimNormal},
		{", reverses f", "|a-b-c-d", "f-;,", "a|-b-c-d", vimNormal},
		{"; after t moves past the adjacent match", "|a-b-c-d", "t-;", "a-|b-c-d", vimNormal},
		{"}", "|a\nb\n\nc\nd\n\ne", "}", "a\nb\n|\nc\nd\n\ne", vimNormal},
		{"} with count", "|a\nb\n\nc\nd\n\ne", "2}", "a\nb\n\nc\nd\n|\ne", vimNormal},
		{"} in the last block", "a\n\n|c\nd", "}", "a\n\nc\n|d", vimNormal},
		{"{", "a\nb\n\nc\n|d", "{", "a\nb\n|\nc\nd", vimNormal},

		// operators with motions
		{"dw", "|foo bar", "dw", "|bar", vimNormal},
		{"d2w", "|a b c", "d2w", "|c", vimNormal},
		{"2dw", "|a b c", "2dw", "|c", vimNormal},
		{"dw on the last word keeps the line break", "foo |bar\nbaz", "dw", "foo| \nbaz", vimNormal},
		{"de", "|foo bar", "de", "| bar", vimNormal},
		{"db", "foo |bar", "db", "|bar", vimNormal},
		{"d$", "fo|o bar", "d$", "f|o", vimNormal},
		{"d0", "foo b|ar", "d0", "|ar", vimNormal},
		{"dG", "a\n|b\nc", "dG", "|a", vimNormal},
		{"dgg", "a\n|b\nc", "dgg", "|c", vimNormal},
		{"dj", "|a\nb\nc", "dj", "|c", vimNormal},
		{"dk", "a\n|b\nc", "dk", "|c", vimNormal},
		{"df", "|abxcd", "dfx", "|cd", vimNormal},
		{"dt", "|abxcd", "dtx", "|xcd", vimNormal},
		{"d} takes whole lines", "|a\nb\n\nc", "d}", "|\nc", vimNormal},
		{"dd", "a\n|b\nc", "dd", "a\n|c", vimNormal},
		{"dd with count", "|a\nb\nc", "2dd", "|c", vimNormal},
		{"dd on the last line", "a\n|b", "dd", "|a", vimNormal},
		{"dd count past the end", "a\n|b\nc", "5dd", "|a", vimNormal},
		{"dd the only line", "|abc", "dd", "|", vimNormal},
		{"cc", "a\n|  bc\nd", "ccx<esc>", "a\n|x\nd", vimNormal},
		{"cw stops at the word end", "|foo bar", "cwX<esc>", "|X bar", vimNormal},
		{"cw on the last letter", "fo|o bar", "cwX<esc>", "fo|X bar", vimNormal},
		{"c2w", "|a b c", "c2wX<esc>", "|X c", vimNormal},
		{"yy p", "|a\nb", "yyp", "a\n|a\nb", vimNormal},
		{"2yy p", "|a\nb\nc", "2yyjp", "a\nb\n|a\nb\nc", vimNormal},
		{"yy P", "a\n|b", "yyP", "a\n|b\nb", vimNormal},
		{"yw P", "|foo bar", "ywP", "foo| foo bar", vimNormal},
		{"p with count", "|ab", "yl3p", "aaa|ab", vimNormal},
		{"yy p with count", "|a", "yy2p", "a\n|a\na", vimNormal},

		// text objects
		{"diw", "foo b|ar baz", "diw", "foo | baz", vimNormal},
		{"diw with count", "|a b c", "d3iw", "| c", vimNormal},
		{"daw takes trailing space", "foo b|ar baz", "daw", "foo |baz", vimNormal},
		{"daw at line end takes leading space", "foo b|ar", "daw", "fo|o", vimNormal},
		{"ciw", "foo b|ar baz", "ciwX<esc>", "foo |X baz", vimNormal},
		{"yiw", "foo b|ar", "yiw$p", "foo barba|r", vimNormal},
		{"dip", "a\nb\n\n|c\n\nd", "dip", "a\nb\n\n|\nd", vimNormal},
		{"dap", "a\nb\n\n|c\n\nd", "dap", "a\nb\n\n|d", vimNormal},
		{"yap P", "|a\n\nb", "yapGP", "a\n\n|a\n\nb", vimNormal},

		// commands
		{"x", "a|bc", "x", "a|c", vimNormal},
		{"x with count", "a|bcd", "2x", "a|d", vimNormal},
		{"x at line end", "ab|c", "x", "a|b", vimNormal},
		{"x on an empty line", "|\na", "x", "|\na", vimNormal},
		{"X", "ab|c", "X", "a|c", vimNormal},
		{"D", "a|bc", "D", "|a", vimNormal},
		{"C", "a|bc", "Cx<esc>", "a|x", vimNormal},
		{"s", "a|bc", "sx<esc>", "a|xc", vimNormal},
		{"S", "a\n|b\nc", "Sx<esc>", "a\n|x\nc", vimNormal},
		{"r", "|abc", "rx", "|xbc", vimNormal},
		{"r with count", "|abc", "2rx", "x|xc", vimNormal},
		{"r past the line end does nothing", "|abc", "5rx", "|abc", vimNormal},
		{"J", "|a\n  b\nc", "J", "a| b\nc", vimNormal},
		{"J with count", "|a\n  b\nc", "3J", "a b| c", vimNormal},
		{"o", "|a\nb", "ox<esc>", "a\n|x\nb", vimNormal},
		{"O", "|a\nb", "Ox<esc>", "|x\na\nb", vimNormal},
		{"i", "a|b", "ix<esc>", "a|xb", vimNormal},
		{"a", "a|b", "ax<esc>", "ab|x", vimNormal},
		{"I", "  a|b", "Ix<esc>", "  |xab", vimNormal},
		{"A", "|ab", "Ax<esc>", "ab|x", vimNormal},
		{"~", "|aBc", "~", "A|Bc", vimNormal},
		{"~ with count", "|aBc", "3~", "Ab|C", vimNormal},
		{"u", "|foo bar", "dwu", "|foo bar", vimNormal},
		{"u with count", "|abc", "xxx2u", "|bc", vimNormal},
		{"ctrl+r redoes", "|abc", "xxuu<c-r>", "|bc", vimNormal},

		// . repeats the last change
		{". repeats ciw and its text", "|foo foo", "ciwbar<esc>w.", "bar ba|r", vimNormal},
		{". repeats dd", "|a\nb\nc\nd", "dd.", "|c\nd", vimNormal},
		{". takes a new count", "|a\nb\nc\nd", "dd2.", "|d", vimNormal},
		{". repeats x", "|abcd", "x..", "|d", vimNormal},
		{". repeats A", "|a\nb", "A!<esc>j.", "a!\nb|!", vimNormal},
		{". ignores motions and yanks", "|abc", "xlyl.", "|b", vimNormal},

		// one undo step per change
		{"undo a change with its typing", "|foo bar", "ciwxyz<esc>u", "|foo bar", vimNormal},
		{"redo a change with its typing", "|foo bar", "ciwxyz<esc>u<c-r>", "xy|z bar", vimNormal},
		{"undo one insert of two", "|", "iab<esc>ixy<esc>u", "a|b", vimNormal},
		{"undo a dot repeat", "|a\nb\nc", "dd.u", "|b\nc", vimNormal},

		// Visual mode
		{"v d", "f|oo bar", "vlld", "f|bar", vimNormal},
		{"v x", "|abc", "vlx", "|c", vimNormal},
		{"v o swaps ends", "a|bcd", "vlohd", "|d", vimNormal},
		{"v without o", "a|bcd", "vlhd", "a|cd", vimNormal},
		{"v y P", "|foo bar", "veyP", "fo|ofoo bar", vimNormal},
		{"v c", "|foo bar", "vecX<esc>", "|X bar", vimNormal},
		{"v esc", "|abc", "vl<esc>", "a|bc", vimNormal},
		{"v extends by motion", "|ab\ncd", "vj", "ab\n|cd", vimVisual},
		{"V", "|ab", "V", "|ab", vimVisualLine},
		{"V d then p", "|a\nb\nc", "Vjdp", "c\n|a\nb", vimNormal},
		{"V y", "a\n|b", "VkyGp", "a\nb\n|a\nb", vimNormal},
		{"v then V", "|a\nb", "vjVd", "|", vimNormal},
		{"viw", "foo b|ar baz", "viwd", "foo | baz", vimNormal},
		{"vip turns linewise", "a\n|b\n\nc", "vipo", "|a\nb\n\nc", vimVisualLine},
		{"vip d", "a\n|b\n\nc", "vipd", "|\nc", vimNormal},

		// Insert mode edits like the plain editor
		{"insert backspace and arrows", "|ab", "A<bs>x<left>y<esc>", "a|yx", vimNormal},
		{"insert enter", "a|b", "i<cr><esc>", "a\n|b", vimNormal},
		{"esc at line start stays", "|ab", "i<esc>", "|ab", vimNormal},
		{"stays in insert", "|ab", "ix", "x|ab", vimInsert},

		// command line
		{": shows the command line", "|a", ":w", "|a", vimCommand},
		{": esc cancels", "|a", ":w<esc>", "|a", vimNormal},
		{": from Visual mode", "a\n|b", "vk:2<cr>", "a\n|b", vimNormal},
		{": backspace on empty leaves", "|a", ":<bs>", "|a", vimNormal},

		// pending keys and bad keys
		{"esc clears a pending operator", "|ab", "d<esc>x", "|b", vimNormal},
		{"unknown key is ignored", "|ab", "Qx", "|b", vimNormal},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, _ := vimModel(t, c.start)
			send(m, keyMsgs(c.keys)...)
			if got := showCursor(m.ed); got != c.want || m.vim.mode != c.mode {
				t.Errorf("%q on %q = %q in %s, want %q in %s",
					c.keys, c.start, got, vimModeNames[m.vim.mode], c.want, vimModeNames[c.mode])
			}
		})
	}
}

func TestVimBurstOfKeysInOneMessage(t *testing.T) {
	// Bubble Tea delivers fast typing (and tmux send-keys) as one message of many runes.
	m, _ := vimModel(t, "|")
	send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i2+2")}, tea.KeyMsg{Type: tea.KeyEscape},
		tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("yyp")})
	if got := showCursor(m.ed); got != "2+2\n|2+2" {
		t.Fatalf("buffer = %q, want %q", got, "2+2\n|2+2")
	}
}

func TestVimEscMergedWithTheNextKey(t *testing.T) {
	// esc and a fast next key arrive as one alt+key message (tmux send-keys Escape 2d does it).
	m, _ := vimModel(t, "|a\nb\nc")
	send(m, keyMsgs("Vj")...)
	send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2"), Alt: true}, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	if got := showCursor(m.ed); got != "a\n|b\nc" || m.vim.status() != "NORMAL 2d" {
		t.Fatalf("after V j esc+2 d: %q with status %q, want %q and a pending 2d", got, m.vim.status(), "a\n|b\nc")
	}
	send(m, keyMsgs("<esc>ix")...)
	send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x"), Alt: true})
	if got := showCursor(m.ed); got != "a\n|b\nc" || m.vim.mode != vimNormal {
		t.Fatalf("after i x esc+x: %q in %s, want %q in NORMAL", got, vimModeNames[m.vim.mode], "a\n|b\nc")
	}
}

func TestVimWriteQuitSaves(t *testing.T) {
	m, path := vimModel(t, "|a")
	send(m, keyMsgs("x")...)
	cmd := send(m, keyMsgs(":wq<cr>")...)
	if cmd == nil {
		t.Fatal(":wq returned no command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf(":wq command = %T, want tea.QuitMsg", cmd())
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "\n" {
		t.Fatalf("file after :wq = %q, %v; want %q", got, err, "\n")
	}
}

func TestVimQuitBangDiscards(t *testing.T) {
	m, path := vimModel(t, "|a")
	send(m, keyMsgs("x")...)
	cmd := send(m, keyMsgs(":q!<cr>")...)
	if cmd == nil {
		t.Fatal(":q! returned no command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf(":q! command = %T, want tea.QuitMsg", cmd())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf(":q! wrote the file (stat err %v)", err)
	}
}

func TestVimUnknownCommandFlashes(t *testing.T) {
	m, _ := vimModel(t, "|a")
	send(m, keyMsgs(":nope<cr>")...)
	if s := m.statusLeft(); !strings.Contains(s, "not a command: nope") {
		t.Fatalf("status = %q, want the unknown command reported", s)
	}
}

func TestVimStatusShowsModeAndPendingKeys(t *testing.T) {
	m, _ := vimModel(t, "|a")
	cases := []struct{ keys, want string }{
		{"", "NORMAL"},
		{"2d", "NORMAL 2d"},
		{"<esc>i", "INSERT"},
		{"<esc>v", "VISUAL"},
		{"V", "V-LINE"},
		{"<esc>:wq", ":wq█"},
	}
	for _, c := range cases {
		send(m, keyMsgs(c.keys)...)
		if s := m.statusLeft(); !strings.HasPrefix(s, c.want) {
			t.Errorf("after %q status = %q, want prefix %q", c.keys, s, c.want)
		}
	}
}

func TestVimTypingInInsertModeUpdatesResultsInTheSameFrame(t *testing.T) {
	m, _ := vimModel(t, "|")
	send(m, keyMsgs("i12")...)
	if first := strings.Split(m.View(), "\n")[0]; !strings.HasSuffix(first, " 2 ") {
		t.Fatalf("row after typing = %q, want result 2", first)
	}
	send(m, keyMsgs("<esc>yyp")...)
	rows := strings.Split(m.View(), "\n")
	if !strings.HasSuffix(rows[1], " 2 ") {
		t.Fatalf("row after yyp = %q, want result 2", rows[1])
	}
}

func TestVimSelectionIsHighlighted(t *testing.T) {
	m, _ := vimModel(t, "|abc def\nghi")
	m.th.row[stSelect] = lipgloss.NewStyle().Transform(strings.ToUpper)
	m.th.curRow[stSelect] = m.th.row[stSelect]
	send(m, keyMsgs("vee")...) // the cursor cell itself is drawn as the cursor
	if row := strings.Split(m.View(), "\n")[0]; !strings.HasPrefix(row, "ABC DEf") {
		t.Fatalf("selected row = %q, want prefix %q", row, "ABC DEf")
	}
	send(m, keyMsgs("<esc>Vj")...) // the cursor sits on the i
	rows := strings.Split(m.View(), "\n")
	if !strings.HasPrefix(rows[0], "ABC DEF") || !strings.HasPrefix(rows[1], "GHi") {
		t.Fatalf("V-LINE rows = %q, want both lines selected", rows[:2])
	}
}

func TestVimGlobalKeysWorkInEveryMode(t *testing.T) {
	m, path := vimModel(t, "|a")
	send(m, keyMsgs("ix")...)
	send(m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if got, _ := os.ReadFile(path); string(got) != "xa\n" {
		t.Fatalf("file after ^S in Insert mode = %q, want %q", got, "xa\n")
	}
	send(m, keyMsgs("<esc>v")...)
	send(m, tea.KeyMsg{Type: tea.KeyF1})
	if !m.help {
		t.Fatal("F1 in Visual mode did not open help")
	}
}

func TestVimFlagOffKeepsPlainEditing(t *testing.T) {
	m, _ := newTestModel(t, "")
	send(m, keyMsgs("dd")...)
	if got := m.ed.Text(); got != "dd" {
		t.Fatalf("without vim keys typing dd gave %q", got)
	}
}

func TestVimLineMotionsSkipGridRows(t *testing.T) {
	m := gridModel(t, "m3\nab\ncd\nef", 10)
	m.vim = &vim{}
	for _, c := range []struct {
		keys string
		row  int
	}{{"j", 1}, {"k", 0}, {"2j", 2}, {"G", 3}, {"gg", 0}, {"3G", 2}} {
		send(m, keyMsgs(c.keys)...)
		assertCursorRow(t, m, c.row)
	}
}
