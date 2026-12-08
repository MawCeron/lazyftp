package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MawCeron/lazyftp/internal/transfer"
)

var (
	down = tea.KeyPressMsg{Code: tea.KeyDown}
	up   = tea.KeyPressMsg{Code: tea.KeyUp}
)

func activeJobs() []transfer.ActiveJob {
	return []transfer.ActiveJob{
		{ID: 1, Name: "report.pdf", Direction: transfer.Upload},
		{ID: 2, Name: "photos", Dir: true, Direction: transfer.Download},
		{ID: 3, Name: "notes.txt", Direction: transfer.Upload, Queued: true},
	}
}

func TestTheCancelDialogMovesBetweenJobs(t *testing.T) {
	d := newCancelDialog(activeJobs())
	if d.selected != 1 {
		t.Fatalf("selected %d on opening, want the first job", d.selected)
	}
	d, _ = d.Update(down)
	d, _ = d.Update(down)
	d, _ = d.Update(down)
	if d.selected != 3 {
		t.Fatalf("selected %d after moving past the end, want the last job", d.selected)
	}
	d, _ = d.Update(up)
	if d.selected != 2 {
		t.Fatalf("selected %d after moving up, want 2", d.selected)
	}
}

func TestEnterAsksBeforeCancelling(t *testing.T) {
	d, outcome := newCancelDialog(activeJobs()).Update(enter)
	if outcome != cancelStays {
		t.Fatalf("outcome %v on the first Enter, want the dialog to stay", outcome)
	}
	if d.confirm.ID != 1 {
		t.Fatalf("confirming job %d, want 1", d.confirm.ID)
	}
	if v := d.View(80); !strings.Contains(v, "Cancel report.pdf?") {
		t.Errorf("the confirmation does not ask about report.pdf:\n%s", v)
	}
}

func TestASecondEnterCancelsTheJobBeingConfirmed(t *testing.T) {
	d := newCancelDialog(activeJobs())
	d, _ = d.Update(down)
	d, _ = d.Update(enter)
	d, outcome := d.Update(enter)
	if outcome != cancelChosen || d.confirm.ID != 2 {
		t.Fatalf("outcome %v for job %d, want job 2 cancelled", outcome, d.confirm.ID)
	}
}

func TestEscFromTheConfirmationGoesBackToTheList(t *testing.T) {
	d, _ := newCancelDialog(activeJobs()).Update(enter)
	d, outcome := d.Update(esc)
	if outcome != cancelStays || d.confirm.ID != 0 {
		t.Fatalf("outcome %v, confirming %d: Esc did not go back to the list", outcome, d.confirm.ID)
	}
	if d.selected != 1 {
		t.Errorf("selected %d after going back, want the same job", d.selected)
	}
}

func TestEscFromTheListClosesTheDialog(t *testing.T) {
	if _, outcome := newCancelDialog(activeJobs()).Update(esc); outcome != cancelClosed {
		t.Fatalf("outcome %v, want the dialog closed", outcome)
	}
}

func TestTheSelectionFollowsItsJobWhenTheListChanges(t *testing.T) {
	d := newCancelDialog(activeJobs())
	d, _ = d.Update(down)

	jobs := activeJobs()
	d = d.withJobs(jobs[1:])
	if d.selected != 2 {
		t.Fatalf("selected %d after an earlier job ended, want it to stay on 2", d.selected)
	}

	d = d.withJobs(jobs[2:])
	if d.selected != 3 {
		t.Fatalf("selected %d after the selected job ended, want the one now in its place", d.selected)
	}
}

// The job being confirmed is what the second Enter cancels, even if it ends
// in between: Manager.Cancel then reports it was already gone.
func TestTheConfirmationKeepsItsJobWhenTheListChanges(t *testing.T) {
	d, _ := newCancelDialog(activeJobs()).Update(enter)
	d = d.withJobs(activeJobs()[1:])
	if _, outcome := d.Update(enter); outcome != cancelChosen || d.confirm.ID != 1 {
		t.Fatalf("outcome %v for job %d, want job 1", outcome, d.confirm.ID)
	}
}

func TestTheConfirmationNamesADirectoryAsSuch(t *testing.T) {
	d := newCancelDialog(activeJobs())
	d, _ = d.Update(down)
	d, _ = d.Update(enter)
	if v := d.View(80); !strings.Contains(v, "Cancel photos/ and the rest of its files?") {
		t.Errorf("the confirmation does not name photos/ as a directory:\n%s", v)
	}
}

func TestTheCancelDialogShowsWhichJobsWait(t *testing.T) {
	v := newCancelDialog(activeJobs()).View(80)
	for _, line := range strings.Split(v, "\n") {
		if strings.Contains(line, "queued") != strings.Contains(line, "notes.txt") {
			t.Errorf("only the waiting job is marked queued: %q", line)
		}
	}
}

func TestTheCancelDialogFitsItsBox(t *testing.T) {
	jobs := append(activeJobs(), transfer.ActiveJob{ID: 4, Name: strings.Repeat("a very long name ", 10), Queued: true})
	list := newCancelDialog(jobs)
	confirming := list
	for range 3 {
		confirming, _ = confirming.Update(down)
	}
	confirming, _ = confirming.Update(enter)
	for name, v := range map[string]string{"list": list.View(80), "confirm": confirming.View(80)} {
		for i, line := range strings.Split(v, "\n") {
			if w := lipgloss.Width(line); w != 56 {
				t.Errorf("%s line %d is %d wide, want 56: %q", name, i, w, line)
			}
		}
	}
}

func TestTheCancelDialogFitsTheMinimumTerminal(t *testing.T) {
	var jobs []transfer.ActiveJob
	for i := range 40 {
		jobs = append(jobs, transfer.ActiveJob{ID: int64(i + 1), Name: "file"})
	}
	v := newCancelDialog(jobs).View(minWidth)
	if h := lipgloss.Height(v); h > minHeight-2 {
		t.Fatalf("dialog is %d rows, the canvas has %d", h, minHeight-2)
	}
	if w := lipgloss.Width(v); w > minWidth {
		t.Fatalf("dialog is %d wide, the terminal has %d", w, minWidth)
	}
}
