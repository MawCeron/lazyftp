package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/MawCeron/lazyftp/internal/shared"
)

func TestSameNamedTransfersAreTrackedSeparately(t *testing.T) {
	p := NewProcessesPanel()
	for _, id := range []int64{1, 2} {
		p, _ = p.Update(shared.TransferStartMsg{Transfer: shared.Transfer{ID: id, Filename: "index.html", Total: 100}})
	}

	p, _ = p.Update(shared.TransferProgressMsg{ID: 1, Filename: "index.html", Current: 40})
	p, _ = p.Update(shared.TransferErrorMsg{ID: 2, Filename: "index.html"})

	first, second := p.transfers[0], p.transfers[1]
	if first.Current != 40 || first.Status != shared.StatusInProgress {
		t.Errorf("first row = %d bytes, status %v; want 40 bytes, in progress", first.Current, first.Status)
	}
	if second.Current != 0 || second.Status != shared.StatusError {
		t.Errorf("second row = %d bytes, status %v; want 0 bytes, error", second.Current, second.Status)
	}
}

func TestACancelledTransferIsNotShownAsAnError(t *testing.T) {
	p := NewProcessesPanel()
	p, _ = p.Update(shared.TransferStartMsg{Transfer: shared.Transfer{ID: 1, Filename: "big.iso", Total: 100}})

	p = p.MarkCancelled(1)

	if got := p.transfers[0].Status; got != shared.StatusCancelled {
		t.Fatalf("status = %v, want StatusCancelled", got)
	}
	row := renderTransfer(p.transfers[0], nil, 60)
	if !strings.Contains(row, "cancelled") {
		t.Errorf("row %q does not say it was cancelled", row)
	}
	if strings.Contains(row, iconError()) {
		t.Errorf("row %q carries the error mark", row)
	}
}

func TestCancellingOneRowLeavesItsNamesakeAlone(t *testing.T) {
	p := NewProcessesPanel()
	for _, id := range []int64{1, 2} {
		p, _ = p.Update(shared.TransferStartMsg{Transfer: shared.Transfer{ID: id, Filename: "index.html", Total: 100}})
	}

	p = p.MarkCancelled(1)

	if p.transfers[0].Status != shared.StatusCancelled || p.transfers[1].Status != shared.StatusInProgress {
		t.Errorf("statuses = %v, %v; want cancelled, in progress", p.transfers[0].Status, p.transfers[1].Status)
	}
}

func TestACancelledTransferRefreshesBothPanels(t *testing.T) {
	a := NewApp(nil, false, nil, "dev", false)
	a.connected, a.client = true, &stubClient{}
	a.processes = a.processes.AddTransfer(shared.Transfer{ID: 1, Filename: "big.iso", Total: 100})

	model, cmd := a.Update(shared.TransferCancelledMsg{ID: 1, Filename: "big.iso"})

	if got := model.(App).processes.transfers[0].Status; got != shared.StatusCancelled {
		t.Errorf("status = %v, want StatusCancelled", got)
	}
	if cmd == nil {
		t.Fatal("no listing was reloaded, so the removed partial file would stay on screen")
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); !ok || len(batch) != 2 {
		t.Errorf("reload produced %T, want a batch of the local and the remote listing", msg)
	}
}

func TestAQueuedTransferBecomesInProgressOnItsFirstProgress(t *testing.T) {
	p := NewProcessesPanel()
	p, _ = p.Update(shared.TransferStartMsg{Transfer: shared.Transfer{ID: 1, Filename: "big.iso", Total: 100, Status: shared.StatusQueued}})

	p, _ = p.Update(shared.TransferProgressMsg{ID: 1, Filename: "big.iso", Current: 0})

	if got := p.transfers[0].Status; got != shared.StatusInProgress {
		t.Fatalf("status = %v, want StatusInProgress", got)
	}
}

func TestAQueuedTransferIsShownAsQueued(t *testing.T) {
	row := renderTransfer(shared.Transfer{ID: 1, Filename: "big.iso", Total: 100, Status: shared.StatusQueued}, nil, 60)

	if !strings.Contains(row, "queued") {
		t.Errorf("a queued transfer does not say so: %q", row)
	}
	if strings.Contains(row, "cancelled") || strings.Contains(row, iconError()) || strings.Contains(row, "0%") {
		t.Errorf("a queued transfer looks like something else: %q", row)
	}
}

func rows(status shared.TransferStatus, n int) []shared.Transfer {
	out := make([]shared.Transfer, n)
	for i := range out {
		out[i] = shared.Transfer{ID: int64(i + 1), Filename: "f", Total: 10, Status: status}
	}
	return out
}

func TestTheTitleCountsDoneOutOfTotal(t *testing.T) {
	if got := processesTitle(nil, 80); got != "Processes" {
		t.Errorf("no rows: %q, want Processes", got)
	}
	r := slices.Concat(rows(shared.StatusDone, 3), rows(shared.StatusInProgress, 1), rows(shared.StatusQueued, 1), rows(shared.StatusCancelled, 1))
	if got, want := processesTitle(r, 80), "Processes · 3/5 done"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	r = append(r, rows(shared.StatusError, 1)...)
	if got, want := processesTitle(r, 80), "Processes · 3/6 done · 1 failed"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
}

func TestTheTitleDropsWhatDoesNotFit(t *testing.T) {
	r := slices.Concat(rows(shared.StatusDone, 31), rows(shared.StatusQueued, 5), rows(shared.StatusError, 2))
	forms := []string{
		"Processes · 31/38 done · 2 failed",
		"Processes · 31/38 · 2 failed",
		"Processes · 31/38",
		"Processes",
	}
	for i, want := range forms {
		if got := processesTitle(r, lipgloss.Width(want)); got != want {
			t.Errorf("at width %d: %q, want %q", lipgloss.Width(want), got, want)
		}
		if i+1 < len(forms) {
			if got := processesTitle(r, lipgloss.Width(want)-1); got != forms[i+1] {
				t.Errorf("one cell short of %q: %q, want %q", want, got, forms[i+1])
			}
		}
	}
	if got := processesTitle(r, 0); got != "Processes" {
		t.Errorf("at width 0: %q, want Processes", got)
	}
}

func TestTheProcessesBorderShowsTheCounts(t *testing.T) {
	p := NewProcessesPanel().AddTransfer(shared.Transfer{ID: 1, Filename: "a", Total: 1, Status: shared.StatusDone})

	if view := p.View(60, 6, false); !strings.Contains(view, "Processes · 1/1 done") {
		t.Errorf("the border does not show the counts:\n%s", view)
	}
}
