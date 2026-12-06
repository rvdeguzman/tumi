package tui

import (
	"os"
	"path/filepath"
	"testing"
)

func assertFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("%s = %q, want %q", path, got, want)
	}
}

func assertLink(t *testing.T, path, target string) {
	t.Helper()
	got, err := os.Readlink(path)
	if err != nil {
		t.Fatalf("%s is no longer a symlink: %v", path, err)
	}
	if got != target {
		t.Fatalf("%s points to %q, want %q", path, got, target)
	}
}

func TestSaveDocWritesThroughSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "notes", "real.tumi")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "doc.tumi")
	if err := os.Symlink("notes/real.tumi", link); err != nil {
		t.Fatal(err)
	}

	if err := saveDoc(link, "1 + 1"); err != nil {
		t.Fatal(err)
	}
	assertLink(t, link, "notes/real.tumi")
	assertFile(t, target, "1 + 1\n")
	if fi, err := os.Stat(target); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("target mode = %v (%v), want 0600 kept", fi.Mode().Perm(), err)
	}
}

func TestSaveDocCreatesDanglingSymlinkTarget(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "doc.tumi")
	if err := os.Symlink("new.tumi", link); err != nil {
		t.Fatal(err)
	}
	if err := saveDoc(link, "2"); err != nil {
		t.Fatal(err)
	}
	assertLink(t, link, "new.tumi")
	assertFile(t, filepath.Join(dir, "new.tumi"), "2\n")
}

func TestSaveDocCreatesNewFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "b", "doc.tumi")
	if err := saveDoc(path, "3"); err != nil {
		t.Fatal(err)
	}
	assertFile(t, path, "3\n")
}
