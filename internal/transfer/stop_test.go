package transfer

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/MawCeron/lazyftp/internal/model"
)

// stuckClient never returns from a transfer until release is closed, whatever
// its context says.
type stuckClient struct {
	dirClient
	release chan struct{}
}

func newStuckClient() *stuckClient { return &stuckClient{release: make(chan struct{})} }

func (c *stuckClient) Upload(context.Context, string, string, func(int64)) error {
	<-c.release
	return nil
}

func (c *stuckClient) Download(context.Context, string, string, func(int64)) error {
	<-c.release
	return nil
}

func bigUpload() Job {
	return Job{File: model.FileInfo{Name: "big.bin"}, LocalPath: "/nowhere", RemotePath: "/", Direction: Upload}
}

func TestLeftoversListsAPartWhileItsTransferRuns(t *testing.T) {
	c := newStuckClient()
	p, _ := startRecordingProgram(t)
	m := NewManager(c, func() *tea.Program { return p }, 5)

	enqueue(m, []Job{bigUpload()})
	until(t, func() bool { return len(m.Leftovers()) == 1 })
	if got := m.Leftovers(); got[0] != "/.big.bin.part (on the server)" {
		t.Fatalf("Leftovers = %q", got)
	}

	close(c.release)
	waitForIdle(t, m)
	if got := m.Leftovers(); len(got) != 0 {
		t.Fatalf("Leftovers after the transfer = %q", got)
	}
}

func TestALocalPartIsListedWithoutASuffix(t *testing.T) {
	c := newStuckClient()
	t.Cleanup(func() { close(c.release) })
	p, _ := startRecordingProgram(t)
	m := NewManager(c, func() *tea.Program { return p }, 5)
	dir := t.TempDir()

	enqueue(m, []Job{{File: model.FileInfo{Name: "big.bin"}, LocalPath: dir, RemotePath: "/", Direction: Download}})
	until(t, func() bool { return len(m.Leftovers()) == 1 })

	if got := m.Leftovers(); got[0] != filepath.Join(dir, ".big.bin.part") {
		t.Fatalf("Leftovers = %q", got)
	}
}

func TestStopCancelsEveryJobAndWaitsForTheirCleanup(t *testing.T) {
	c := &partialClient{}
	p, _ := startRecordingProgram(t)
	m := NewManager(c, func() *tea.Program { return p }, 5)
	enqueue(m, uploads("big.bin", "other.bin"))
	until(t, func() bool { return len(c.asked()) == 2 })

	if left := m.Stop(5 * time.Second); len(left) != 0 {
		t.Fatalf("Stop left %q", left)
	}

	if m.Active() != 0 {
		t.Fatalf("%d job(s) still active", m.Active())
	}
	c.dmu.Lock()
	defer c.dmu.Unlock()
	slices.Sort(c.deleted)
	if want := []string{".big.bin.part", ".other.bin.part"}; !slices.Equal(c.deleted, want) {
		t.Fatalf("deleted %q, want %q", c.deleted, want)
	}
}

func TestStopGivesUpAtTheTimeoutAndListsWhatIsLeft(t *testing.T) {
	c := newStuckClient()
	t.Cleanup(func() { close(c.release) })
	p, _ := startRecordingProgram(t)
	m := NewManager(c, func() *tea.Program { return p }, 5)
	enqueue(m, []Job{bigUpload()})
	until(t, func() bool { return len(m.Leftovers()) == 1 })

	start := time.Now()
	left := m.Stop(50 * time.Millisecond)

	if time.Since(start) > time.Second {
		t.Fatalf("Stop took %v", time.Since(start))
	}
	if !slices.Equal(left, []string{"/.big.bin.part (on the server)"}) {
		t.Fatalf("Stop left %q", left)
	}
}

func TestStopWithNothingRunningReturnsAtOnce(t *testing.T) {
	p, _ := startRecordingProgram(t)
	m := NewManager(&dirClient{}, func() *tea.Program { return p }, 5)

	start := time.Now()
	if left := m.Stop(5 * time.Second); len(left) != 0 || time.Since(start) > time.Second {
		t.Fatalf("Stop left %q after %v", left, time.Since(start))
	}
}

func TestStopEndsAJobWaitingOnAQuestion(t *testing.T) {
	m, job, msgs := existingDownload(t)
	enqueue(m, []Job{job})
	waitFor(t, msgs, func(msg tea.Msg) bool { _, ok := msg.(ConflictMsg); return ok })

	if left := m.Stop(5 * time.Second); len(left) != 0 {
		t.Fatalf("Stop left %q", left)
	}
	if m.Active() != 0 {
		t.Fatalf("%d job(s) still active", m.Active())
	}
}

func TestStopDropsJobsStillQueued(t *testing.T) {
	c := &partialClient{}
	p, _ := startRecordingProgram(t)
	m := NewManager(c, func() *tea.Program { return p }, 1)
	enqueue(m, uploads("first.bin", "second.bin"))
	until(t, func() bool { return len(c.asked()) == 1 })
	if m.Active() != 2 {
		t.Fatalf("Active = %d, want a running and a queued job", m.Active())
	}

	m.Stop(5 * time.Second)

	if m.Active() != 0 {
		t.Fatalf("%d job(s) still active", m.Active())
	}
}

func TestAUploadKeptAsAPartStaysListedAsLeftOver(t *testing.T) {
	denied := errors.New("permission denied")
	c := &renameClient{renameErr: []error{denied, denied}}
	m, job, msgs := uploading(t, c)

	m.run(job)
	waitFor(t, msgs, isLogWithPrefix("Could not move /srv/report.pdf into place"))

	if got := m.Leftovers(); !slices.Equal(got, []string{"/srv/.report.pdf.part (on the server)"}) {
		t.Fatalf("Leftovers = %q, want the kept part", got)
	}
}
