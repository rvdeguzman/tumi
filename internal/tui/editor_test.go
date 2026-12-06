package tui

import (
	"slices"
	"testing"
	"time"
)

// newTestEditor returns an editor whose clock only moves when the test advances it.
func newTestEditor(text string) (*Editor, *time.Time) {
	e := NewEditor(text)
	now := time.Date(2026, 12, 6, 15, 4, 0, 0, time.UTC)
	e.now = func() time.Time { return now }
	return e, &now
}

func assertDoc(t *testing.T, e *Editor, want []string, row, col int) {
	t.Helper()
	if got := e.Strings(); !slices.Equal(got, want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
	if r, c := e.Cursor(); r != row || c != col {
		t.Fatalf("cursor = (%d,%d), want (%d,%d)", r, c, row, col)
	}
}

func TestEditorTypeAndSplit(t *testing.T) {
	e, _ := newTestEditor("")
	e.Type([]rune("12+3"))
	e.Left()
	e.Left()
	e.Newline()
	assertDoc(t, e, []string{"12", "+3"}, 1, 0)
	e.Tab()
	assertDoc(t, e, []string{"12", "  +3"}, 1, 2)
}

func TestEditorBackspaceAndDeleteJoinLines(t *testing.T) {
	e, _ := newTestEditor("ab\ncd")
	e.Down()
	e.Home()
	e.Backspace()
	assertDoc(t, e, []string{"abcd"}, 0, 2)
	e.Backspace()
	assertDoc(t, e, []string{"acd"}, 0, 1)

	e, _ = newTestEditor("ab\ncd")
	e.End()
	e.Delete()
	assertDoc(t, e, []string{"abcd"}, 0, 2)
	e.Delete()
	assertDoc(t, e, []string{"abd"}, 0, 2)

	e, _ = newTestEditor("x")
	e.Backspace() // at document start: nothing to do
	assertDoc(t, e, []string{"x"}, 0, 0)
	if e.Undo() {
		t.Fatal("a no-op backspace must not create an undo step")
	}
}

func TestEditorWordDelete(t *testing.T) {
	e, _ := newTestEditor("price = 40 km")
	e.End()
	e.DeleteWordBack()
	assertDoc(t, e, []string{"price = 40 "}, 0, 11)
	e.DeleteWordBack()
	assertDoc(t, e, []string{"price = "}, 0, 8)
	e.DeleteWordBack() // skips " = " then deletes "price"
	assertDoc(t, e, []string{""}, 0, 0)

	e, _ = newTestEditor("a\nb")
	e.Down()
	e.DeleteWordBack() // at column 0 joins like backspace
	assertDoc(t, e, []string{"ab"}, 0, 1)

	e, _ = newTestEditor("sqrt(16) + 2")
	e.WordRight()
	e.DeleteWordForward()
	assertDoc(t, e, []string{"sqrt) + 2"}, 0, 4)

	e, _ = newTestEditor("5 km in miles")
	e.WordRight()
	e.WordRight()
	e.KillToEOL()
	assertDoc(t, e, []string{"5 km"}, 0, 4)
	e.WordLeft()
	e.KillToBOL()
	assertDoc(t, e, []string{"km"}, 0, 0)
}

func TestEditorPasteMultiline(t *testing.T) {
	e, _ := newTestEditor("XY")
	e.Right()
	e.Paste("a\r\nb\tc\rd")
	assertDoc(t, e, []string{"Xa", "b  c", "dY"}, 2, 1)
	e.Undo()
	assertDoc(t, e, []string{"XY"}, 0, 1)
	e.Redo()
	assertDoc(t, e, []string{"Xa", "b  c", "dY"}, 2, 1)
}

func TestEditorUndoCoalescesTypingWithinASecond(t *testing.T) {
	e, now := newTestEditor("")
	for _, r := range "12" {
		e.Type([]rune{r})
		*now = now.Add(300 * time.Millisecond)
	}
	*now = now.Add(2 * time.Second) // pause: next typing is a new step
	e.Type([]rune("+3"))
	e.Left() // a move ends the group
	e.Right()
	e.Type([]rune("4"))
	assertDoc(t, e, []string{"12+34"}, 0, 5)

	e.Undo()
	assertDoc(t, e, []string{"12+3"}, 0, 4)
	e.Undo()
	assertDoc(t, e, []string{"12"}, 0, 2)
	e.Undo()
	assertDoc(t, e, []string{""}, 0, 0)
	if e.Undo() {
		t.Fatal("undo past the first edit reported a change")
	}
	e.Redo()
	e.Redo()
	assertDoc(t, e, []string{"12+3"}, 0, 4)

	e.Type([]rune("9")) // a new edit discards the redo branch
	if e.Redo() {
		t.Fatal("redo after a new edit reported a change")
	}
	assertDoc(t, e, []string{"12+39"}, 0, 5)
}

func TestEditorUndoSnapshotsAreIsolated(t *testing.T) {
	e, now := newTestEditor("abc\ndef")
	e.End()
	e.Type([]rune("1"))
	*now = now.Add(2 * time.Second)
	e.Down()
	e.Backspace()
	e.Undo()
	assertDoc(t, e, []string{"abc1", "def"}, 1, 3)
	e.Undo()
	assertDoc(t, e, []string{"abc", "def"}, 0, 3)
}

func TestEditorVerticalMoveKeepsPreferredColumn(t *testing.T) {
	e, _ := newTestEditor("long line here\nab\nanother long line")
	e.End()
	e.WordLeft() // col 10, start of "here"
	e.Down()
	assertDoc(t, e, []string{"long line here", "ab", "another long line"}, 1, 2)
	e.Down()
	if _, c := e.Cursor(); c != 10 {
		t.Fatalf("col after second down = %d, want preferred column 10", c)
	}
}

func TestEditorFollowHorizontalWindow(t *testing.T) {
	e, _ := newTestEditor("0123456789abcdefghijklmnopqrst") // 30 runes
	const width = 10

	e.End()
	e.Follow(5, width)
	if got := e.HScroll(); got != 21 { // cursor cell at column 30 is the window's last column
		t.Fatalf("left at end = %d, want 21", got)
	}
	for range 5 {
		e.Left()
	}
	e.Follow(5, width)
	if got := e.HScroll(); got != 21 {
		t.Fatalf("left after moving inside the window = %d, want 21", got)
	}
	e.Home()
	e.Follow(5, width)
	if got := e.HScroll(); got != 0 {
		t.Fatalf("left at home = %d, want 0", got)
	}
	for range 15 {
		e.Right()
	}
	e.Follow(5, width)
	if got := e.HScroll(); got != 6 {
		t.Fatalf("left at col 15 = %d, want 6", got)
	}

	short, _ := newTestEditor("short")
	short.End()
	short.Follow(5, width)
	if got := short.HScroll(); got != 0 {
		t.Fatalf("left for a line that fits = %d, want 0", got)
	}
}

func TestEditorFollowWideRunes(t *testing.T) {
	e, _ := newTestEditor("日本語テキスト") // 7 runes, 14 columns
	for range 5 {
		e.Right()
	}
	e.Follow(1, 6)
	// rune 5 spans columns 10-11; the window must show both cells
	if got := e.HScroll(); got != 6 {
		t.Fatalf("left = %d, want 6", got)
	}
	e.ClickAt(0, 1) // column 7 of the line is the second cell of rune 3
	if _, c := e.Cursor(); c != 3 {
		t.Fatalf("click col = %d, want 3", c)
	}
}

const (
	thumbs = "👍🏽"       // 2 runes, 2 columns
	family = "👨‍👩‍👧" // 5 runes, 2 columns
)

func TestEditorMovesAndDeletesWholeGraphemes(t *testing.T) {
	e, _ := newTestEditor("a" + thumbs + "b" + family + "c")
	var cols []int
	for range 6 {
		e.Right()
		_, c := e.Cursor()
		cols = append(cols, c)
	}
	if want := []int{1, 3, 4, 9, 10, 10}; !slices.Equal(cols, want) {
		t.Fatalf("right stops = %v, want %v", cols, want)
	}
	e.Left()
	e.Backspace() // the whole family, not its last member
	assertDoc(t, e, []string{"a" + thumbs + "bc"}, 0, 4)
	e.Left()
	e.Left()
	e.Delete() // the thumb with its skin tone
	assertDoc(t, e, []string{"abc"}, 0, 1)

	e, _ = newTestEditor("cafe\u0301 x") // decomposed é: the accent belongs to the word
	e.WordRight()
	assertDoc(t, e, []string{"cafe\u0301 x"}, 0, 5)
	e.Left()
	assertDoc(t, e, []string{"cafe\u0301 x"}, 0, 3)
}

func TestEditorCursorNeverSplitsAMergedGrapheme(t *testing.T) {
	// Deleting the x joins two regional indicators into one flag; the cursor goes past it.
	e, _ := newTestEditor("🇺x🇸")
	e.Right()
	e.Delete()
	assertDoc(t, e, []string{"🇺🇸"}, 0, 2)

	// Joining a line that starts with a combining accent merges it into the previous letter.
	e, _ = newTestEditor("e\n\u0301!")
	e.End()
	e.Delete()
	assertDoc(t, e, []string{"e\u0301!"}, 0, 2)
}

func TestEditorColumnsFollowGraphemeWidths(t *testing.T) {
	e, _ := newTestEditor("abcdef\n" + thumbs + thumbs + family + "x")
	e.Right()
	e.Right()
	e.Right()
	e.Down() // display column 3 is the second cell of the second thumb
	assertDoc(t, e, []string{"abcdef", thumbs + thumbs + family + "x"}, 1, 2)
	e.ClickAt(1, 5) // second cell of the family
	if _, c := e.Cursor(); c != 4 {
		t.Fatalf("click col = %d, want 4", c)
	}
	e.ClickAt(1, 6)
	if _, c := e.Cursor(); c != 9 {
		t.Fatalf("click col = %d, want 9 (the x)", c)
	}
	e.Follow(1, 4) // the cursor on the x (column 6) needs a 4-column window starting at 3
	if got := e.HScroll(); got != 3 {
		t.Fatalf("left = %d, want 3", got)
	}
}

func TestEditorFollowVertical(t *testing.T) {
	text := ""
	for i := range 100 {
		if i > 0 {
			text += "\n"
		}
		text += "x"
	}
	e, _ := newTestEditor(text)
	e.DocEnd()
	e.Follow(10, 20)
	if e.Top() != 90 {
		t.Fatalf("top at end = %d, want 90", e.Top())
	}
	e.PageUp(10)
	e.Follow(10, 20)
	if r, _ := e.Cursor(); r != 90 || e.Top() != 81 {
		t.Fatalf("after pgup row=%d top=%d, want 90 and 81", r, e.Top())
	}
	e.ScrollBy(-50, 10)
	e.Follow(10, 20)
	if r, _ := e.Cursor(); r != 40 || e.Top() != 31 {
		t.Fatalf("after wheel row=%d top=%d, want cursor dragged to 40 and top 31", r, e.Top())
	}
}
