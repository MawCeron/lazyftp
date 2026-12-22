package ui

import (
	"fmt"
	"io/fs"
	"strconv"

	tea "charm.land/bubbletea/v2"
)

// chmodMsg asks the App to set Mode on each target, which are full paths.
type chmodMsg struct {
	Panel   string
	Targets []string
	Mode    fs.FileMode
}

// parseMode reads 3 or 4 octal digits, up to 0777.
func parseMode(s string) (fs.FileMode, error) {
	if len(s) != 3 && len(s) != 4 {
		return 0, fmt.Errorf("want 3 or 4 digits")
	}
	n, err := strconv.ParseUint(s, 8, 32)
	if err != nil || n > 0o777 {
		return 0, fmt.Errorf("not an octal mode up to 0777")
	}
	return fs.FileMode(n), nil
}

// logCmd sends one line to the Log.
func logCmd(message string, level LogLevel) tea.Cmd {
	return func() tea.Msg { return LogMsg{Message: message, Level: level} }
}
