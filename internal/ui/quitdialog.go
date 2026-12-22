package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MawCeron/lazyftp/internal/transfer"
)

const (
	quitContentWidth = 56
	// quitTimeout is how long quitting waits for transfers to clean up.
	quitTimeout = 5 * time.Second
)

// quitDialog asks before quitting with transfers in flight, and then shows
// that they are being stopped.
type quitDialog struct {
	n        int
	stopping bool
}

// quitReadyMsg ends the wait: every transfer has stopped, or the time ran out.
type quitReadyMsg struct{ leftover []string }

func (d quitDialog) View(maxWidth int) string {
	text := lipgloss.NewStyle().Width(modalContentWidth(quitContentWidth, maxWidth))
	if d.stopping {
		noun := "transfers"
		if d.n == 1 {
			noun = "transfer"
		}
		return modalBox("Quit", text.Render(fmt.Sprintf("Stopping %d %s...   (Ctrl+C quits now)", d.n, noun)), maxWidth)
	}
	if d.n == 0 {
		return modalBox("Quit", text.Render("No transfers are running.\n\nEnter quit   Esc stay"), maxWidth)
	}
	count, effect := fmt.Sprintf("%d transfers are running or queued.", d.n), "Quitting cancels them and deletes their partial files."
	if d.n == 1 {
		count, effect = "1 transfer is running or queued.", "Quitting cancels it and deletes its partial file."
	}
	return modalBox("Quit", text.Render(strings.Join([]string{count, effect, "", "Enter quit   Esc stay"}, "\n")), maxWidth)
}

// refreshQuitDialog keeps the count of the question on screen current, and
// drops a question about transfers whose connection is gone. A stop already
// under way is left alone.
func (a App) refreshQuitDialog() App {
	if a.quit == nil || a.quit.stopping {
		return a
	}
	if a.manager == nil {
		a.quit = nil
		return a
	}
	d := *a.quit
	d.n = a.manager.Active()
	a.quit = &d
	return a
}

// askToQuit quits at once when nothing is in flight, and otherwise asks.
func (a App) askToQuit() (App, tea.Cmd) {
	if n := a.transfersRunning(); n > 0 {
		a.quit = &quitDialog{n: n}
		return a, nil
	}
	return a.quitNow()
}

// Leftovers are the partial files quitting may have left behind.
func (a App) Leftovers() []string { return a.leftover }

func (a App) quitNow() (App, tea.Cmd) {
	if !a.pendingRecorded {
		a = a.recordPending()
	}
	if a.manager != nil {
		a.leftover = a.manager.Leftovers()
	}
	if a.client != nil {
		a.client.Disconnect()
	}
	return a, tea.Quit
}

func (a App) updateQuitDialog(msg tea.KeyPressMsg) (App, tea.Cmd) {
	if a.quit.stopping {
		return a, nil
	}
	if a.tooSmall() && !key.Matches(msg, keyQuitStay) {
		// The question is not on screen, so nothing may answer it.
		return a, nil
	}
	switch {
	case key.Matches(msg, keyQuitConfirm):
		if a.manager == nil {
			return a.quitNow()
		}
		a = a.recordPending()
		d := *a.quit
		d.stopping = true
		a.quit = &d
		return a, stopTransfers(a.manager)
	case key.Matches(msg, keyQuitStay):
		a.quit = nil
	}
	return a, nil
}

// stopTransfers runs in a command: it blocks until the transfers are gone.
func stopTransfers(m *transfer.Manager) tea.Cmd {
	return func() tea.Msg { return quitReadyMsg{leftover: m.Stop(quitTimeout)} }
}
