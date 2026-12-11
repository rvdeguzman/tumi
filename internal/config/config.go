// Package config loads and saves tumi's settings, a JSON file the settings drawer writes.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"tumi/internal/calc"
)

// Launch is what `tumi` with no file opens.
type Launch string

const (
	LaunchScratch Launch = "scratch" // the scratch document
	LaunchLast    Launch = "last"    // the last file opened, else the scratch document
	LaunchBlank   Launch = "blank"   // a fresh empty document, removed on exit
)

// Launches lists every Launch in the order the settings drawer cycles them.
var Launches = []Launch{LaunchScratch, LaunchLast, LaunchBlank}

// Themes lists every theme name in drawer order; ThemeAuto follows the terminal background.
var Themes = []string{ThemeAuto, "midnight", "paper", "nord", "catppuccin"}

const ThemeAuto = "auto"

// DecimalsAuto keeps each result's own precision instead of rounding to fixed places.
const DecimalsAuto = -1

// maxDecimals is the most fixed decimal places a config may ask for.
const maxDecimals = 10

// Settings are the user's saved preferences.
type Settings struct {
	OnLaunch  Launch `json:"on_launch"`
	LastFile  string `json:"last_file,omitempty"`
	Vim       bool   `json:"vim"`
	LineNums  bool   `json:"line_numbers"`
	Radians   bool   `json:"radians"`
	Decimals  int    `json:"decimals"` // DecimalsAuto or 0..10
	Thousands bool   `json:"thousands"`
	Theme     string `json:"theme"` // one of Themes
	Frame     bool   `json:"frame"`
	Leaders   bool   `json:"leaders"`
}

// Default is the settings of a fresh install: the scratch document, plain keys, degrees, auto
// decimals with thousands separators, the terminal's own theme, no frame and no leaders.
func Default() Settings {
	return Settings{OnLaunch: LaunchScratch, Decimals: DecimalsAuto, Thousands: true, Theme: ThemeAuto}
}

// CalcOptions are the evaluation options the settings ask for.
func (s Settings) CalcOptions() calc.Options {
	return calc.Options{Radians: s.Radians, Decimals: s.Decimals, Thousands: s.Thousands}
}

// Path is the settings file: $TUMI_CONFIG, else <user config dir>/tumi/config.json.
func Path() (string, error) {
	if p := os.Getenv("TUMI_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tumi", "config.json"), nil
}

// Load reads the settings file. It always returns usable settings: a missing file gives
// Default() with an error that matches fs.ErrNotExist, an unreadable or malformed file gives
// Default() with that error, and a field that is unknown, mistyped or out of range keeps its
// default.
func Load() (Settings, error) {
	path, err := Path()
	if err != nil {
		return Default(), err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Default(), err
	}
	s, err := parse(data)
	if err != nil {
		return Default(), fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

func parse(data []byte) (Settings, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return Settings{}, err
	}
	s := Default()
	field(raw, "on_launch", &s.OnLaunch, func(l Launch) bool { return slices.Contains(Launches, l) })
	field(raw, "last_file", &s.LastFile, nil)
	field(raw, "vim", &s.Vim, nil)
	field(raw, "line_numbers", &s.LineNums, nil)
	field(raw, "radians", &s.Radians, nil)
	field(raw, "decimals", &s.Decimals, func(d int) bool { return d == DecimalsAuto || 0 <= d && d <= maxDecimals })
	field(raw, "thousands", &s.Thousands, nil)
	field(raw, "theme", &s.Theme, func(t string) bool { return slices.Contains(Themes, t) })
	field(raw, "frame", &s.Frame, nil)
	field(raw, "leaders", &s.Leaders, nil)
	return s, nil
}

// field sets *dst from raw[key] when the key is present, decodes as T and passes valid (nil
// accepts any value); otherwise *dst keeps its default.
func field[T any](raw map[string]json.RawMessage, key string, dst *T, valid func(T) bool) {
	b, ok := raw[key]
	if !ok {
		return
	}
	var v T
	if json.Unmarshal(b, &v) != nil || valid != nil && !valid(v) {
		return
	}
	*dst = v
}

// Save writes s to the settings file atomically, creating its directory.
func Save(s Settings) error {
	path, err := Path()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".config.json.*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(append(data, '\n'))
	err = errors.Join(err, f.Close())
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}
