package transfer

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/MawCeron/lazyftp/internal/model"
)

// writingClient downloads "new" into whatever local file it is given.
type writingClient struct{ dirClient }

func (c *writingClient) Download(_ context.Context, remotePath, localPath string, _ func(int64)) error {
	c.downloaded = append(c.downloaded, remotePath)
	return os.WriteFile(localPath, []byte("new"), 0o644)
}

func TestFreeNameAppendsTheFirstFreeNumber(t *testing.T) {
	taken := map[string]bool{"report.pdf": true}
	if got := FreeName("report.pdf", func(n string) bool { return taken[n] }); got != "report.pdf.1" {
		t.Errorf("FreeName = %q, want report.pdf.1", got)
	}
	taken["report.pdf.1"] = true
	if got := FreeName("report.pdf", func(n string) bool { return taken[n] }); got != "report.pdf.2" {
		t.Errorf("FreeName = %q, want report.pdf.2", got)
	}
}

// existingDownload is a download of report.pdf onto a local folder that
// already holds a report.pdf reading "old".
func existingDownload(t *testing.T) (*Manager, Job, <-chan tea.Msg) {
	t.Helper()
	local := t.TempDir()
	os.WriteFile(filepath.Join(local, "report.pdf"), []byte("old"), 0o644)
	p, msgs := startRecordingProgram(t)
	m := NewManager(&writingClient{}, func() *tea.Program { return p }, 5)
	return m, Job{
		File:       model.FileInfo{Name: "report.pdf"},
		LocalPath:  local,
		RemotePath: "/pub",
		Direction:  Download,
	}, msgs
}

func contents(t *testing.T, file string) string {
	t.Helper()
	b, _ := os.ReadFile(file)
	return string(b)
}

func TestSkipLeavesTheExistingFileUntouched(t *testing.T) {
	m, job, msgs := existingDownload(t)
	job.OnExisting = Skip
	m.run(job)
	if got := contents(t, filepath.Join(job.LocalPath, "report.pdf")); got != "old" {
		t.Errorf("report.pdf reads %q, want it untouched", got)
	}
	waitFor(t, msgs, isLog("Skipped (exists): "+filepath.Join(job.LocalPath, "report.pdf")))
}

func TestOverwriteReplacesTheExistingFile(t *testing.T) {
	m, job, _ := existingDownload(t)
	job.OnExisting = Overwrite
	m.run(job)
	if got := contents(t, filepath.Join(job.LocalPath, "report.pdf")); got != "new" {
		t.Errorf("report.pdf reads %q, want it replaced", got)
	}
}

// The panel the user decided from can be stale: a job nobody told to
// overwrite never does.
func TestAFileThatAppearedAfterListingIsNotOverwritten(t *testing.T) {
	m, job, _ := existingDownload(t)
	m.run(job)
	if got := contents(t, filepath.Join(job.LocalPath, "report.pdf")); got != "old" {
		t.Errorf("report.pdf reads %q, want it untouched", got)
	}
}

func TestADestNameWritesUnderThatName(t *testing.T) {
	m, job, _ := existingDownload(t)
	job.DestName = "report.pdf.1"
	m.run(job)
	if got := contents(t, filepath.Join(job.LocalPath, "report.pdf.1")); got != "new" {
		t.Errorf("report.pdf.1 reads %q", got)
	}
	if got := contents(t, filepath.Join(job.LocalPath, "report.pdf")); got != "old" {
		t.Errorf("report.pdf reads %q, want it untouched", got)
	}

	up := &dirClient{tree: map[string][]model.FileInfo{"/pub": {{Name: "report.pdf"}}}}
	m = NewManager(up, func() *tea.Program { return startHeadlessProgram(t) }, 5)
	m.run(Job{File: model.FileInfo{Name: "report.pdf"}, DestName: "report.pdf.1", LocalPath: t.TempDir(), RemotePath: "/pub", Direction: Upload})
	if !slices.Equal(up.uploaded, []string{"/pub/report.pdf.1"}) {
		t.Errorf("uploaded %v, want [/pub/report.pdf.1]", up.uploaded)
	}
}

func TestARenamedFolderIsCreatedUnderItsNewName(t *testing.T) {
	src := t.TempDir()
	os.Mkdir(filepath.Join(src, "photos"), 0o755)
	os.WriteFile(filepath.Join(src, "photos", "a.jpg"), []byte("x"), 0o644)
	up := &dirClient{tree: map[string][]model.FileInfo{}}
	m := NewManager(up, func() *tea.Program { return startHeadlessProgram(t) }, 5)
	m.runDir(Job{File: model.FileInfo{Name: "photos", Type: model.FileTypeDir}, DestName: "photos.1", LocalPath: src, RemotePath: "/pub", Direction: Upload})
	if !slices.Equal(up.uploaded, []string{"/pub/photos.1/a.jpg"}) {
		t.Errorf("uploaded %v, want [/pub/photos.1/a.jpg]", up.uploaded)
	}

	local := t.TempDir()
	down := &writingClient{dirClient{tree: map[string][]model.FileInfo{"/pub/photos": {{Name: "a.jpg"}}}}}
	m = NewManager(down, func() *tea.Program { return startHeadlessProgram(t) }, 5)
	m.runDirDownload(Job{File: model.FileInfo{Name: "photos", Type: model.FileTypeDir}, DestName: "photos.1", LocalPath: local, RemotePath: "/pub", Direction: Download})
	if got := contents(t, filepath.Join(local, "photos.1", "a.jpg")); got != "new" {
		t.Errorf("photos.1/a.jpg reads %q", got)
	}
}

func TestAFolderSkipsTheFilesThatExistInside(t *testing.T) {
	local := t.TempDir()
	os.Mkdir(filepath.Join(local, "photos"), 0o755)
	os.WriteFile(filepath.Join(local, "photos", "a.jpg"), []byte("old"), 0o644)
	down := &writingClient{dirClient{tree: map[string][]model.FileInfo{"/pub/photos": {{Name: "a.jpg"}, {Name: "b.jpg"}}}}}
	m := NewManager(down, func() *tea.Program { return startHeadlessProgram(t) }, 5)
	m.runDirDownload(Job{File: model.FileInfo{Name: "photos", Type: model.FileTypeDir}, LocalPath: local, RemotePath: "/pub", Direction: Download, OnExisting: Skip})
	if got := contents(t, filepath.Join(local, "photos", "a.jpg")); got != "old" {
		t.Errorf("a.jpg reads %q, want it untouched", got)
	}
	if got := contents(t, filepath.Join(local, "photos", "b.jpg")); got != "new" {
		t.Errorf("b.jpg reads %q, want it downloaded", got)
	}
}

func TestACancelledRenamedTransferRemovesItsOwnPartialFile(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	c := &partialClient{written: make(chan struct{})}
	m := NewManager(c, func() *tea.Program { return p }, 5)
	local := t.TempDir()
	os.WriteFile(filepath.Join(local, "big.iso"), []byte("old"), 0o644)

	id := enqueue(m, []Job{{
		File:       model.FileInfo{Name: "big.iso"},
		DestName:   "big.iso.1",
		LocalPath:  local,
		RemotePath: "/pub",
		Direction:  Download,
	}})[0]
	<-c.written
	m.Cancel(id)
	waitFor(t, msgs, isCancelled)

	if _, err := os.Stat(filepath.Join(local, "big.iso.1")); !os.IsNotExist(err) {
		t.Errorf("the partial big.iso.1 is still there: %v", err)
	}
	if got := contents(t, filepath.Join(local, "big.iso")); got != "old" {
		t.Errorf("big.iso reads %q, want it untouched", got)
	}
}
