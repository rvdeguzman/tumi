package tui

import (
	"encoding/base64"
	"os"
	"os/exec"
	"strings"
)

// clipboardCommands are tried in order; the first that runs successfully wins.
var clipboardCommands = [][]string{
	{"pbcopy"},
	{"wl-copy"},
	{"xclip", "-selection", "clipboard"},
	{"xsel", "--clipboard", "--input"},
}

// copyToClipboard puts text on the system clipboard, falling back to an OSC 52 escape that
// asks the terminal to do it.
func copyToClipboard(text string) error {
	for _, argv := range clipboardCommands {
		if _, err := exec.LookPath(argv[0]); err != nil {
			continue
		}
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Stdin = strings.NewReader(text)
		if cmd.Run() == nil {
			return nil
		}
	}
	_, err := os.Stdout.WriteString("\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\a")
	return err
}
