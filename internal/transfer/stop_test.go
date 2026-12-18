package transfer

import (
	"context"
	"path/filepath"
	"testing"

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
