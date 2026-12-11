// Command tumi is a live-calculating notepad for the terminal, after Numi.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"

	"tumi/internal/calc"
	"tumi/internal/config"
	"tumi/internal/rates"
	"tumi/internal/tui"
)

var version = "0.1.0"

// defaultVim turns vim keys on until the settings file exists; `make install VIM=1` sets it
// with -ldflags "-X main.defaultVim=true".
var defaultVim = "false"

const usage = `tumi - a calculator notepad that answers every line as you type

Usage:
  tumi                  open the scratch document ($TUMI_FILE or the user config dir), or
                        what the On launch setting picks: the last file or a blank page
  tumi --demo           open a throwaway tour of every feature
  tumi --vim [FILE]     edit with vim keys (works with --demo too)
  tumi FILE             open FILE (an existing file, or a new *.tumi, *.numi, *.txt)
  tumi EXPR...          evaluate EXPR and print the result
  tumi -e EXPR          evaluate EXPR; "\n" separates lines
  ... | tumi            evaluate stdin, printing one result line per input line

Examples:
  tumi 5 km in miles
  tumi -e 'rent = $1200\nrent * 12'
  tumi '$30 + 20 EUR in GBP'

Options:
  -h, --help            show this help
  --version             print the version
  --vim, --no-vim       vim keys on or off for this run: Normal, Insert and Visual modes, :w :q

Settings:
  F2 in the editor opens the settings drawer; changes apply at once and are saved to
  $TUMI_CONFIG or <user config dir>/tumi/config.json. --vim, --no-vim and TUMI_VIM override
  the saved vim keys for one run. Results printed here follow the math settings too.

Environment:
  TUMI_VIM=1            turn vim keys on without --vim (TUMI_VIM=0 turns them off)
  TUMI_CONFIG           the settings file
`

const cliRatesTimeout = 3 * time.Second

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	s := loadSettings()
	args, vim := vimKeys(args, os.Getenv("TUMI_VIM"), s.Vim)
	opts := s.CalcOptions()
	if len(args) == 0 {
		if stdinIsTerminal() {
			return launch(s, vim)
		}
		return evalStdin(opts)
	}
	switch args[0] {
	case "-h", "--help":
		fmt.Print(usage)
		return 0
	case "--version":
		fmt.Println("tumi", version)
		return 0
	case "--demo":
		return runThrowaway("demo.tumi", tui.Tour, s, vim)
	case "-e":
		if len(args) < 2 {
			fmt.Fprint(os.Stderr, usage)
			return 2
		}
		return evalExpr(strings.Join(args[1:], " "), opts)
	}
	if len(args) == 1 && isDocument(args[0]) {
		return openDoc(args[0], s, vim)
	}
	return evalExpr(strings.Join(args, " "), opts)
}

// loadSettings reads the saved settings. Until the settings file exists, vim keys follow the
// build default; a settings file that cannot be read gives the defaults and a warning.
func loadSettings() config.Settings {
	s, err := config.Load()
	switch {
	case errors.Is(err, fs.ErrNotExist):
		s.Vim = defaultVim == "true"
	case err != nil:
		fmt.Fprintln(os.Stderr, "tumi: settings:", err, "(using the defaults)")
	}
	return s
}

// vimKeys removes every --vim and --no-vim from args and reports whether vim keys are on. The
// last flag wins, else TUMI_VIM (env) when set ("0" is off), else saved, the saved setting.
func vimKeys(args []string, env string, saved bool) ([]string, bool) {
	on := saved
	if env != "" {
		on = env != "0"
	}
	rest := make([]string, 0, len(args))
	for _, a := range args {
		switch a {
		case "--vim":
			on = true
		case "--no-vim":
			on = false
		default:
			rest = append(rest, a)
		}
	}
	return rest, on
}

// launch opens what `tumi` without a file argument opens, by the On launch setting.
func launch(s config.Settings, vim bool) int {
	scratch, err := tui.ScratchPath()
	if err != nil {
		return fail(err)
	}
	path, blank := launchDoc(s, scratch)
	if blank {
		return runThrowaway("untitled.tumi", "", s, vim)
	}
	return openDoc(path, s, vim)
}

// launchDoc picks the document for `tumi` without a file argument: scratch, or for
// config.LaunchLast the last file opened while it still exists. blank is set for
// config.LaunchBlank, which opens a throwaway document instead.
func launchDoc(s config.Settings, scratch string) (path string, blank bool) {
	switch s.OnLaunch {
	case config.LaunchBlank:
		return "", true
	case config.LaunchLast:
		if fi, err := os.Stat(s.LastFile); s.LastFile != "" && err == nil && !fi.IsDir() {
			return s.LastFile, false
		}
	}
	return scratch, false
}

// openDoc edits path and records it as the last file opened.
func openDoc(path string, s config.Settings, vim bool) int {
	if abs, err := filepath.Abs(path); err == nil && abs != s.LastFile {
		s.LastFile = abs
		if err := config.Save(s); err != nil {
			fmt.Fprintln(os.Stderr, "tumi: settings:", err)
		}
	}
	return runTUI(path, "", s, vim)
}

func runTUI(path, seed string, s config.Settings, vim bool) int {
	if err := tui.Run(path, seed, s, vim); err != nil {
		return fail(err)
	}
	return 0
}

// runThrowaway edits a document named name, starting as seed, in a temporary directory removed
// on exit, so it never touches the scratch document or the last file.
func runThrowaway(name, seed string, s config.Settings, vim bool) int {
	dir, err := os.MkdirTemp("", "tumi")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(dir)
	return runTUI(filepath.Join(dir, name), seed, s, vim)
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "tumi:", err)
	return 1
}

// stdinIsTerminal reports whether stdin is a terminal; /dev/null and other character devices
// are not, so `tumi < /dev/null` reads an empty document.
func stdinIsTerminal() bool { return term.IsTerminal(os.Stdin.Fd()) }

// isDocument reports whether arg names a file to open rather than an expression.
func isDocument(arg string) bool {
	if fi, err := os.Stat(arg); err == nil && !fi.IsDir() {
		return true
	}
	switch strings.ToLower(filepath.Ext(arg)) {
	case ".tumi", ".numi", ".txt":
		return true
	}
	return false
}

// evalExpr prints one result per line of expr and fails when the last line has no value. On a
// terminal a matrix prints as its grid.
func evalExpr(expr string, opts calc.Options) int {
	lines := strings.Split(strings.ReplaceAll(expr, `\n`, "\n"), "\n")
	results := evaluate(lines, opts)
	printResults(os.Stdout, results, term.IsTerminal(os.Stdout.Fd()))
	switch last := results[len(results)-1]; {
	case last.Err != nil:
		return fail(last.Err)
	case last.Text == "":
		return fail(fmt.Errorf("no result for %q", lines[len(lines)-1]))
	}
	return 0
}

// evalStdin prints one line per input line, empty where a line has no value; a matrix prints
// in its one-line form so the output lines up with the input.
func evalStdin(opts calc.Options) int {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return fail(err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if text == "" {
		return 0
	}
	printResults(os.Stdout, evaluate(strings.Split(strings.TrimSuffix(text, "\n"), "\n"), opts), false)
	return 0
}

// printResults writes each result's text on its own line, or with grid set, a matrix's grid
// rows one per line.
func printResults(w io.Writer, results []calc.LineResult, grid bool) {
	var b strings.Builder
	for _, r := range results {
		if grid && len(r.Rows) > 0 {
			b.WriteString(strings.Join(r.Rows, "\n"))
		} else {
			b.WriteString(r.Text)
		}
		b.WriteByte('\n')
	}
	io.WriteString(w, b.String())
}

func evaluate(lines []string, opts calc.Options) []calc.LineResult {
	e := calc.NewEngine(cliRates())
	e.SetOptions(opts)
	return e.EvalDocument(lines, time.Now())
}

// cliRates returns cached rates, refreshing them first (briefly) when stale.
func cliRates() calc.Rates {
	r, stale := rates.Cached()
	if !stale {
		return r
	}
	ctx, cancel := context.WithTimeout(context.Background(), cliRatesTimeout)
	defer cancel()
	if fresh, err := rates.Refresh(ctx); err == nil {
		return fresh
	}
	return r
}
