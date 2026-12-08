package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MawCeron/lazyftp/internal/transfer"
	"github.com/mattn/go-runewidth"
)

type cancelOutcome int

const (
	cancelStays cancelOutcome = iota
	cancelClosed
	cancelChosen
)

// cancelDialog lists the jobs that are running or queued. confirm is the job
// the user picked, kept whole so the question and the cancellation still name
// it if it ends before the answer.
type cancelDialog struct {
	jobs     []transfer.ActiveJob
	selected int64
	confirm  transfer.ActiveJob
}

func newCancelDialog(jobs []transfer.ActiveJob) cancelDialog {
	return cancelDialog{}.withJobs(jobs)
}

// withJobs keeps the selection on its job, or on the one that took its place
// when it ended.
func (d cancelDialog) withJobs(jobs []transfer.ActiveJob) cancelDialog {
	i := max(0, d.index())
	d.jobs = jobs
	if d.index() >= 0 {
		return d
	}
	d.selected = 0
	if len(jobs) > 0 {
		d.selected = jobs[min(i, len(jobs)-1)].ID
	}
	return d
}

func (d cancelDialog) index() int {
	for i, j := range d.jobs {
		if j.ID == d.selected {
			return i
		}
	}
	return -1
}

func (d cancelDialog) Update(msg tea.KeyPressMsg) (cancelDialog, cancelOutcome) {
	if d.confirm.ID != 0 {
		switch {
		case key.Matches(msg, keyCancelConfirm):
			return d, cancelChosen
		case key.Matches(msg, keyEsc):
			d.confirm = transfer.ActiveJob{}
		}
		return d, cancelStays
	}

	i := d.index()
	switch {
	case key.Matches(msg, keyEsc):
		return d, cancelClosed
	case key.Matches(msg, keyCancelPick) && i >= 0:
		d.confirm = d.jobs[i]
	case key.Matches(msg, keyListUp) && i > 0:
		d.selected = d.jobs[i-1].ID
	case key.Matches(msg, keyListDown) && i >= 0 && i < len(d.jobs)-1:
		d.selected = d.jobs[i+1].ID
	}
	return d, cancelStays
}

func (d cancelDialog) View(maxWidth int) string {
	width := dialogWidth(maxWidth)
	inner := borderInteriorWidth(width)

	if d.confirm.ID != 0 {
		return dialogBox("Cancel Transfer", d.question(inner), width)
	}

	cursor := max(0, d.index())
	start := max(0, min(cursor-favoritesVisible+1, len(d.jobs)-favoritesVisible))
	end := min(len(d.jobs), start+favoritesVisible)

	muted := lipgloss.NewStyle().Foreground(colorMuted)
	rows := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		j := d.jobs[i]
		tag := ""
		if j.Queued {
			tag = "  queued"
		}
		arrow := iconUpload()
		if j.Direction == transfer.Download {
			arrow = iconDownload()
		}
		name := runewidth.Truncate(printable(jobName(j)), inner-4-len(tag), "...")
		line := arrow + " " + name
		if i == cursor {
			rows = append(rows, lipgloss.NewStyle().Foreground(colorAccent).Bold(true).Render("> "+line)+muted.Render(tag))
		} else {
			rows = append(rows, "  "+line+muted.Render(tag))
		}
	}
	return dialogBox("Cancel Transfer", strings.Join(rows, "\n"), width)
}

func (d cancelDialog) question(width int) string {
	format := "Cancel %s?"
	if d.confirm.Dir {
		format = "Cancel %s and the rest of its files?"
	}
	room := width - runewidth.StringWidth(fmt.Sprintf(format, ""))
	return fmt.Sprintf(format, runewidth.Truncate(printable(jobName(d.confirm)), room, "..."))
}

func jobName(j transfer.ActiveJob) string {
	if j.Dir {
		return j.Name + "/"
	}
	return j.Name
}
