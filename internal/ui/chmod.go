package ui

import (
	"fmt"
	"io/fs"
	"path"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/MawCeron/lazyftp/internal/client"
)

// chmodMsg asks the App to set Mode on each target, which are full paths.
type chmodMsg struct {
	Panel   string
	Targets []string
	Mode    fs.FileMode

	// Keep holds, per target, the setuid, setgid and sticky bits the item
	// already has: the input only takes 0777, so they ride along.
	Keep []fs.FileMode
}

const specialBits = fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky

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

// chmodDoneMsg carries what each target's chmod returned, in order.
type chmodDoneMsg struct {
	Panel      string
	ReloadPath string
	Mode       fs.FileMode
	Targets    []string
	Errs       []error
}

func (a App) handleChmod(msg chmodMsg) (App, tea.Cmd) {
	if !a.connected {
		a.log = a.log.Add("No active connection: cannot change permissions", LogError)
		return a, nil
	}
	return a, chmodRemote(a.client, msg, a.remote.path)
}

// chmodRemote tries every target: one refusal must not hide that the rest
// were changed.
func chmodRemote(c client.Client, msg chmodMsg, reloadPath string) tea.Cmd {
	return func() tea.Msg {
		errs := make([]error, len(msg.Targets))
		for i, target := range msg.Targets {
			mode := msg.Mode
			if i < len(msg.Keep) {
				mode |= msg.Keep[i]
			}
			errs[i] = c.Chmod(target, mode)
		}
		return chmodDoneMsg{Panel: msg.Panel, ReloadPath: reloadPath, Mode: msg.Mode, Targets: msg.Targets, Errs: errs}
	}
}

func (a App) handleChmodDone(msg chmodDoneMsg) (App, tea.Cmd) {
	for i, target := range msg.Targets {
		name := path.Base(target)
		if msg.Errs[i] != nil {
			a.log = a.log.Add(fmt.Sprintf("Error changing permissions of %s: %v", name, msg.Errs[i]), LogError)
			continue
		}
		a.log = a.log.Add(fmt.Sprintf("Changed permissions of %s to %03o", name, msg.Mode), LogSuccess)
	}
	return a.handleNavigate(NavigateMsg{Panel: msg.Panel, Path: msg.ReloadPath})
}
