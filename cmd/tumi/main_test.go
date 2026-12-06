package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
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
	// Keep a regression away from the user's scratch file.
	t.Setenv("TUMI_FILE", filepath.Join(t.TempDir(), "scratch.tumi"))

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
		rest []string
		on   bool
	}{
		{[]string{"--vim"}, "", []string{}, true},
		{[]string{"--vim", "notes.tumi"}, "", []string{"notes.tumi"}, true},
		{[]string{"--demo", "--vim"}, "", []string{"--demo"}, true},
		{[]string{"notes.tumi"}, "1", []string{"notes.tumi"}, true},
		{[]string{"notes.tumi"}, "0", []string{"notes.tumi"}, false},
		{[]string{"5", "km"}, "", []string{"5", "km"}, false},
	}
	for _, c := range cases {
		rest, on := vimKeys(c.args, c.env)
		if !slices.Equal(rest, c.rest) || on != c.on {
			t.Errorf("vimKeys(%q, TUMI_VIM=%q) = %q, %v; want %q, %v", c.args, c.env, rest, on, c.rest, c.on)
		}
	}
}
