package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/transfer"
)

func TestQueuedLineSaysHowManyFilesAndFolders(t *testing.T) {
	for _, c := range []struct {
		files, folders int
		want           string
	}{
		{12, 1, "Queued 12 files and 1 folder"},
		{1, 0, "Queued 1 file"},
		{0, 2, "Queued 2 folders"},
		{1, 1, "Queued 1 file and 1 folder"},
	} {
		if got := queuedLine(c.files, c.folders); got != c.want {
			t.Errorf("queuedLine(%d, %d) = %q, want %q", c.files, c.folders, got, c.want)
		}
	}
}

func appWithManager(t *testing.T) App {
	t.Helper()
	c := &stubClient{}
	p := headlessProgram(t)
	m := transfer.NewManager(c, func() *tea.Program { return p }, 5)
	t.Cleanup(func() { waitUntilIdle(t, m) })
	return connectedTo(c, m)
}

func job(name string, kind model.FileType) transfer.Job {
	return transfer.Job{File: model.FileInfo{Name: name, Type: kind}, LocalPath: "/nowhere", RemotePath: "/", Direction: transfer.Upload}
}

func TestEnqueuingABatchLogsHowManyWereQueued(t *testing.T) {
	a := appWithManager(t)

	a = a.enqueue([]transfer.Job{job("a.txt", model.FileTypeFile), job("photos", model.FileTypeDir)})

	last := a.log.entries[len(a.log.entries)-1]
	if last.Message != "Queued 1 file and 1 folder" || last.Level != LogInfo {
		t.Errorf("last log = %q at level %v", last.Message, last.Level)
	}
}

func TestEnqueuingOneJobLogsNothingExtra(t *testing.T) {
	a := appWithManager(t)
	before := len(a.log.entries)

	a = a.enqueue([]transfer.Job{job("a.txt", model.FileTypeFile)})

	if len(a.log.entries) != before {
		t.Errorf("a single job logged %q", a.log.entries[len(a.log.entries)-1].Message)
	}
}
