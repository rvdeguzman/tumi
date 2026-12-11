package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"tumi/internal/calc"
	"tumi/internal/config"
)

func TestDevNullStdinIsEvaluatedNotEdited(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	stdin := os.Stdin
	os.Stdin = null
	defer func() { os.Stdin = stdin }()
	// Keep a regression away from the user's scratch file and settings.
	t.Setenv("TUMI_FILE", filepath.Join(t.TempDir(), "scratch.tumi"))
	t.Setenv("TUMI_CONFIG", filepath.Join(t.TempDir(), "config.json"))

	if stdinIsTerminal() {
		t.Fatalf("%s counted as a terminal", os.DevNull)
	}
	if code := run(nil); code != 0 {
		t.Fatalf("tumi < %s exited %d, want 0", os.DevNull, code)
	}
}

func TestVimKeysFlagAndEnv(t *testing.T) {
	cases := []struct {
		args []string
		env  string
		def  bool
		rest []string
		on   bool
	}{
		{[]string{"--vim"}, "", false, []string{}, true},
		{[]string{"--vim", "notes.tumi"}, "", false, []string{"notes.tumi"}, true},
		{[]string{"--demo", "--vim"}, "", false, []string{"--demo"}, true},
		{[]string{"notes.tumi"}, "1", false, []string{"notes.tumi"}, true},
		{[]string{"notes.tumi"}, "0", false, []string{"notes.tumi"}, false},
		{[]string{"5", "km"}, "", false, []string{"5", "km"}, false},
		{[]string{}, "", true, []string{}, true},
		{[]string{}, "0", true, []string{}, false},
		{[]string{"--no-vim"}, "", true, []string{}, false},
		{[]string{"--no-vim"}, "1", false, []string{}, false},
		{[]string{"--no-vim", "--vim"}, "", false, []string{}, true},
	}
	for _, c := range cases {
		rest, on := vimKeys(c.args, c.env, c.def)
		if !slices.Equal(rest, c.rest) || on != c.on {
			t.Errorf("vimKeys(%q, TUMI_VIM=%q, default %v) = %q, %v; want %q, %v", c.args, c.env, c.def, rest, on, c.rest, c.on)
		}
	}
}

func TestPrintResultsGridOnlyOnATerminal(t *testing.T) {
	results := []calc.LineResult{
		{Text: "[1, 2; 3, 4]", Rows: []string{"⎡1  2⎤", "⎣3  4⎦"}},
		{},
		{Text: "[1, 0, 2]"},
	}
	cases := []struct {
		grid bool
		want string
	}{
		{true, "⎡1  2⎤\n⎣3  4⎦\n\n[1, 0, 2]\n"},
		{false, "[1, 2; 3, 4]\n\n[1, 0, 2]\n"},
	}
	for _, c := range cases {
		var b strings.Builder
		printResults(&b, results, c.grid)
		if b.String() != c.want {
			t.Errorf("grid=%v printed %q, want %q", c.grid, b.String(), c.want)
		}
	}
}

func TestLaunchDoc(t *testing.T) {
	dir := t.TempDir()
	last := filepath.Join(dir, "last.tumi")
	if err := os.WriteFile(last, []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	scratch := filepath.Join(dir, "scratch.tumi")
	cases := []struct {
		launch         config.Launch
		lastFile, path string
		blank          bool
	}{
		{config.LaunchScratch, last, scratch, false},
		{config.LaunchLast, last, last, false},
		{config.LaunchLast, filepath.Join(dir, "deleted.tumi"), scratch, false},
		{config.LaunchLast, "", scratch, false},
		{config.LaunchLast, dir, scratch, false}, // a directory is not a document
		{config.LaunchBlank, last, "", true},
	}
	for _, c := range cases {
		s := config.Default()
		s.OnLaunch, s.LastFile = c.launch, c.lastFile
		if path, blank := launchDoc(s, scratch); path != c.path || blank != c.blank {
			t.Errorf("%s with last file %q: %q, blank %v; want %q, blank %v", c.launch, c.lastFile, path, blank, c.path, c.blank)
		}
	}
}

// stdout runs f and returns what it printed to os.Stdout.
func stdout(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stdout
	os.Stdout = w
	f()
	os.Stdout = saved
	w.Close()
	out, _ := io.ReadAll(r)
	return string(out)
}

func TestPrintedResultsFollowTheMathSettings(t *testing.T) {
	t.Setenv("TUMI_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	cache := t.TempDir() // fresh rates, so nothing is fetched
	t.Setenv("TUMI_CACHE_DIR", cache)
	fresh := `{"updated": "` + time.Now().Format(time.RFC3339) + `", "usd_per": {"EUR": 1.1}}`
	if err := os.WriteFile(filepath.Join(cache, "rates.json"), []byte(fresh), 0o644); err != nil {
		t.Fatal(err)
	}
	s := config.Default()
	s.Decimals, s.Thousands, s.Radians = 2, false, true
	if err := config.Save(s); err != nil {
		t.Fatal(err)
	}
	got := stdout(t, func() { run([]string{"-e", `1234567 / 3\nsin(pi/2)`}) })
	if want := "411522.33\n1.00\n"; got != want {
		t.Errorf("printed %q, want %q", got, want)
	}
}
