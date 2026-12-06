package main

import (
	"os"
	"path/filepath"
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
