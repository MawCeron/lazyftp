package ui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/MawCeron/lazyftp/internal/config"
	"github.com/MawCeron/lazyftp/internal/transfer"
)

const (
	pendingContentWidth = 60
	pendingShown        = 5
)

// pendingDialog offers the transfers a past session left unfinished on the
// server just connected to.
type pendingDialog struct {
	jobs []config.PendingJob
}

func (d pendingDialog) View(maxWidth int) string {
	text := lipgloss.NewStyle().Width(modalContentWidth(pendingContentWidth, maxWidth))
	lines := []string{fmt.Sprintf("%s were left unfinished on this server:", plural(len(d.jobs), "transfer")), ""}
	if len(d.jobs) == 1 {
		lines[0] = "1 transfer was left unfinished on this server:"
	}
	for _, j := range d.jobs[:min(len(d.jobs), pendingShown)] {
		name := j.Name
		if j.Dir {
			name += "/"
		}
		lines = append(lines, fmt.Sprintf("%-9s %s", j.Direction, name))
	}
	if more := len(d.jobs) - pendingShown; more > 0 {
		lines = append(lines, fmt.Sprintf("...and %d more", more))
	}
	lines = append(lines, "", "Enter re-queue   d discard   Esc later")
	return modalBox("Pending transfers", text.Render(strings.Join(lines, "\n")), maxWidth)
}

// answerPending takes the keys while the dialog is open. Enter queues the
// entries as new transfers and d drops them; both remove them from the file,
// and Esc leaves them for the next connection to this server.
func (a App) answerPending(msg tea.KeyPressMsg) (App, tea.Cmd) {
	if a.tooSmall() && !key.Matches(msg, keyPendingLater) {
		return a, nil
	}
	entries := a.pending.jobs
	if a.manager == nil && !key.Matches(msg, keyPendingLater) {
		// Nothing could be queued, so nothing may be forgotten.
		a.pending = nil
		return a, nil
	}
	switch {
	case key.Matches(msg, keyPendingRequeue):
		a.pending = nil
		a = a.forgetPending()
		var jobs []transfer.Job
		for _, p := range entries {
			if j, ok := jobFrom(p); ok {
				jobs = append(jobs, j)
			} else {
				a.log = a.log.Add("Skipped a pending transfer with an unknown direction: "+p.Name, LogError)
			}
		}
		if len(jobs) > 0 && a.manager != nil {
			a.log = a.log.Add("Re-queued "+plural(len(jobs), "pending transfer"), LogInfo)
			a = a.enqueue(jobs)
		}
	case key.Matches(msg, keyPendingDiscard):
		a.pending = nil
		a = a.forgetPending()
		a.log = a.log.Add("Discarded "+plural(len(entries), "pending transfer"), LogInfo)
	case key.Matches(msg, keyPendingLater):
		a.pending = nil
	}
	return a, nil
}

// forgetPending removes the connected server's entries from the file. Entries
// of any other server stay.
func (a App) forgetPending() App {
	if a.pendingPath == "" {
		return a
	}
	all, err := config.LoadPending(a.pendingPath)
	if err != nil {
		a.log = a.log.Add("Ignoring pending transfers file: "+err.Error(), LogInfo)
		return a
	}
	kept := slices.DeleteFunc(all, func(p config.PendingJob) bool { return p.Server().SameServer(a.connServer) })
	if err := config.SavePending(a.pendingPath, kept); err != nil {
		a.log = a.log.Add("Could not update the pending transfers file: "+err.Error(), LogError)
	}
	return a
}
