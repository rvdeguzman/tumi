package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func useConfig(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tumi", "config.json")
	t.Setenv("TUMI_CONFIG", path)
	return path
}

func TestLoadMissingFileIsDefault(t *testing.T) {
	useConfig(t)
	s, err := Load()
	if s != Default() || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Load() = %+v, %v; want Default() and a not-exist error", s, err)
	}
}

func TestSaveThenLoadRoundTrips(t *testing.T) {
	useConfig(t)
	want := Settings{OnLaunch: LaunchLast, LastFile: "/tmp/notes.tumi", Vim: true, LineNums: true,
		Radians: true, Decimals: 4, Thousands: false, Theme: "nord", Frame: true, Leaders: true}
	if err := Save(want); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(); got != want || err != nil {
		t.Fatalf("Load() = %+v, %v; want %+v", got, err, want)
	}
}

func TestLoadCorruptFileIsDefault(t *testing.T) {
	path := useConfig(t)
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(`{"vim": tru`), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Load()
	if s != Default() || err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Load() = %+v, %v; want Default() and a parse error", s, err)
	}
}

func TestLoadKeepsDefaultsForBadFields(t *testing.T) {
	path := useConfig(t)
	os.MkdirAll(filepath.Dir(path), 0o755)
	data := `{"on_launch": "yesterday", "vim": "yes", "decimals": 42, "theme": "neon",
		"leaders": true, "frame": true, "unknown": 1}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	want := Default()
	want.Leaders, want.Frame = true, true
	if got, err := Load(); got != want || err != nil {
		t.Fatalf("Load() = %+v, %v; want %+v", got, err, want)
	}
}
