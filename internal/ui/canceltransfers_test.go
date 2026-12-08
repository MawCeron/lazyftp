package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/transfer"
)

// heldClient holds every upload until release is closed or the job is
// cancelled.
type heldClient struct {
	stubClient
	release chan struct{}
}

func (h *heldClient) Upload(ctx context.Context, _, _ string, _ func(int64)) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-h.release:
		return nil
	}
}

// withHeldUpload is a connected app with one upload of big.bin in flight.
func withHeldUpload(t *testing.T) (App, *heldClient, *transfer.Manager) {
	t.Helper()
	c := &heldClient{release: make(chan struct{})}
	p := headlessProgram(t)
	m := transfer.NewManager(c, func() *tea.Program { return p }, 5)
	m.Enqueue([]transfer.Job{{File: model.FileInfo{Name: "big.bin"}, LocalPath: t.TempDir(), RemotePath: "/", Direction: transfer.Upload}})
	t.Cleanup(func() {
		select {
		case <-c.release:
		default:
			close(c.release)
		}
		waitUntilIdle(t, m)
	})
	a := connectedTo(c, m)
	a.focus = focusLocal
	return a, c, m
}

func waitUntilIdle(t *testing.T, m *transfer.Manager) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for m.Active() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("%d job(s) still active", m.Active())
		}
		time.Sleep(time.Millisecond)
	}
}

func pressAll(a App, msgs ...tea.Msg) (App, tea.Cmd) {
	var cmd tea.Cmd
	for _, msg := range msgs {
		var m tea.Model
		m, cmd = a.Update(msg)
		a = m.(App)
	}
	return a, cmd
}

func TestCOpensTheListOfActiveJobs(t *testing.T) {
	a, _, _ := withHeldUpload(t)
	a, _ = pressAll(a, keyMsg("c"))
	if a.cancelling == nil {
		t.Fatal("c did not open the list")
	}
	a.width, a.height = 100, 30
	if !strings.Contains(a.render(), "big.bin") {
		t.Errorf("the list does not show big.bin:\n%s", a.render())
	}
}

func TestCDoesNothingWithNoActiveJobs(t *testing.T) {
	stub := &stubClient{}
	a := connectedTo(stub, transfer.NewManager(stub, func() *tea.Program { return nil }, 5))
	a.focus = focusLocal
	if a, _ = pressAll(a, keyMsg("c")); a.cancelling != nil {
		t.Fatal("c opened an empty list")
	}

	offline := NewApp(nil, false, nil, "dev", false)
	offline.focus = focusLocal
	if offline, _ = pressAll(offline, keyMsg("c")); offline.cancelling != nil {
		t.Fatal("c opened a list while offline")
	}
}

func TestConfirmingInTheDialogCancelsTheJob(t *testing.T) {
	a, _, m := withHeldUpload(t)
	a, _ = pressAll(a, keyMsg("c"), enter, enter)
	if a.cancelling != nil {
		t.Fatal("the dialog stayed open after the cancellation")
	}
	waitUntilIdle(t, m)
	if jobs := m.Jobs(); len(jobs) != 0 {
		t.Fatalf("jobs still active: %+v", jobs)
	}
}

func TestAJobThatEndedBeforeTheAnswerIsReportedAsFinished(t *testing.T) {
	a, c, m := withHeldUpload(t)
	a, _ = pressAll(a, keyMsg("c"), enter)
	close(c.release)
	waitUntilIdle(t, m)

	a, _ = pressAll(a, enter)
	if a.cancelling != nil {
		t.Fatal("the dialog stayed open")
	}
	if got := lastLog(a); got != "big.bin had already finished" {
		t.Errorf("log %q", got)
	}
}

func TestKeysDoNotLeakPastTheCancelDialog(t *testing.T) {
	a, _, _ := withHeldUpload(t)
	a, _ = pressAll(a, keyMsg("c"))
	before := len(a.log.entries)

	a, cmd := pressAll(a, keyMsg("q"), keyMsg("U"), tab)
	if cmd != nil || a.cancelling == nil {
		t.Fatal("a key reached past the dialog")
	}
	if a.focus != focusLocal || len(a.log.entries) != before {
		t.Errorf("focus %v, log %v: a key acted behind the dialog", a.focus, a.log.entries[before:])
	}
}

func TestTheCancelDialogClosesWhenItsLastJobEnds(t *testing.T) {
	a, c, m := withHeldUpload(t)
	a, _ = pressAll(a, keyMsg("c"))
	close(c.release)
	waitUntilIdle(t, m)

	if a, _ = pressAll(a, LogMsg{Message: "Uploaded: big.bin"}); a.cancelling != nil {
		t.Fatal("the dialog stayed open with nothing left to cancel")
	}
}

func TestTheFooterShowsTheCancelDialogKeys(t *testing.T) {
	a, _, _ := withHeldUpload(t)
	a.width = 120
	a, _ = pressAll(a, keyMsg("c"))
	if got := a.hintsView(); !strings.Contains(got, "cancel it") || !strings.Contains(got, "close") {
		t.Errorf("list footer %q", got)
	}
	a, _ = pressAll(a, enter)
	if got := a.hintsView(); !strings.Contains(got, "yes, cancel") || !strings.Contains(got, "back") {
		t.Errorf("confirmation footer %q", got)
	}
}

func TestTheHelpScreenListsTheCancelKey(t *testing.T) {
	if !strings.Contains(helpScreenView(120, 60, 0), "cancel transfer") {
		t.Error("the help screen does not list c")
	}
}
