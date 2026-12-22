package transfer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/MawCeron/lazyftp/internal/client"
	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/shared"
)

// halfClient writes part of a download and then loses the connection.
type halfClient struct{ dirClient }

func (c *halfClient) Download(_ context.Context, _, localPath string, _ func(int64)) error {
	os.WriteFile(localPath, []byte("half"), 0o644)
	return errors.New("connection reset")
}

func gone(t *testing.T, file string) {
	t.Helper()
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("%s is still there: %v", filepath.Base(file), err)
	}
}

func overwriting(t *testing.T, c client.Client) (*Manager, Job) {
	t.Helper()
	m, job, _ := existingDownload(t)
	p := m.program
	m = NewManager(c, p, 5)
	job.OnExisting = Overwrite
	return m, job
}

func TestAnInterruptedDownloadKeepsTheOriginal(t *testing.T) {
	m, job := overwriting(t, &halfClient{})
	m.run(job)
	if got := contents(t, filepath.Join(job.LocalPath, "report.pdf")); got != "old" {
		t.Errorf("report.pdf reads %q, want the old contents", got)
	}
	gone(t, filepath.Join(job.LocalPath, ".report.pdf.part"))
}

func TestADownloadLandsUnderItsFinalName(t *testing.T) {
	c := &writingClient{}
	m, job := overwriting(t, c)
	m.run(job)
	if got := contents(t, filepath.Join(job.LocalPath, "report.pdf")); got != "new" {
		t.Errorf("report.pdf reads %q, want the new contents", got)
	}
	gone(t, filepath.Join(job.LocalPath, ".report.pdf.part"))
	if want := filepath.Join(job.LocalPath, ".report.pdf.part"); len(c.wrote) != 1 || c.wrote[0] != want {
		t.Errorf("wrote to %v, want [%s]", c.wrote, want)
	}
}

func TestACancelledOverwriteKeepsTheOriginal(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	c := &partialClient{written: make(chan struct{})}
	m := NewManager(c, func() *tea.Program { return p }, 5)
	local := t.TempDir()
	os.WriteFile(filepath.Join(local, "big.iso"), []byte("old"), 0o644)

	id := enqueue(m, []Job{{File: model.FileInfo{Name: "big.iso"}, LocalPath: local, RemotePath: "/pub", Direction: Download, OnExisting: Overwrite}})[0]
	<-c.written
	m.Cancel(id)
	waitFor(t, msgs, isCancelled)

	if got := contents(t, filepath.Join(local, "big.iso")); got != "old" {
		t.Errorf("big.iso reads %q, want the old contents", got)
	}
	gone(t, filepath.Join(local, ".big.iso.part"))
}

func TestARenamedDownloadUsesItsNewNameForThePart(t *testing.T) {
	c := &writingClient{}
	m, job := overwriting(t, c)
	job.DestName = "report.pdf.1"
	m.run(job)
	if want := filepath.Join(job.LocalPath, ".report.pdf.1.part"); len(c.wrote) != 1 || c.wrote[0] != want {
		t.Errorf("wrote to %v, want [%s]", c.wrote, want)
	}
	if got := contents(t, filepath.Join(job.LocalPath, "report.pdf")); got != "old" {
		t.Errorf("report.pdf reads %q, want it untouched", got)
	}
	if got := contents(t, filepath.Join(job.LocalPath, "report.pdf.1")); got != "new" {
		t.Errorf("report.pdf.1 reads %q", got)
	}
}

func TestADotFileDownloadLandsUnderItsName(t *testing.T) {
	m, job := overwriting(t, &writingClient{})
	job.File.Name = ".bashrc"
	m.run(job)
	if got := contents(t, filepath.Join(job.LocalPath, ".bashrc")); got != "new" {
		t.Errorf(".bashrc reads %q", got)
	}
	gone(t, filepath.Join(job.LocalPath, "..bashrc.part"))
}

func TestAReplacedFileKeepsItsPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows files have no 0600 mode to keep")
	}
	m, job := overwriting(t, &writingClient{})
	file := filepath.Join(job.LocalPath, "report.pdf")
	os.Chmod(file, 0o600)
	m.run(job)
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("report.pdf mode %v (%v), want 0600", info.Mode().Perm(), err)
	}
}

// renameClient records uploads, renames and deletes; each Rename takes the
// next of renameErr, nil once they run out.
type renameClient struct {
	dirClient
	renamed   [][2]string
	deleted   []string
	renameErr []error
	onDelete  func()
	calls     []string
}

func (c *renameClient) KeepMode(original, replacement string) error {
	c.calls = append(c.calls, "keep "+original+" on "+replacement)
	return nil
}

func (c *renameClient) Rename(from, to string) error {
	c.renamed = append(c.renamed, [2]string{from, to})
	c.calls = append(c.calls, "rename "+from)
	if len(c.renameErr) == 0 {
		return nil
	}
	err := c.renameErr[0]
	c.renameErr = c.renameErr[1:]
	return err
}

func (c *renameClient) Delete(p string, _ bool) error {
	c.deleted = append(c.deleted, p)
	if c.onDelete != nil {
		c.onDelete()
	}
	return nil
}

func uploading(t *testing.T, c *renameClient) (*Manager, Job, <-chan tea.Msg) {
	t.Helper()
	p, msgs := startRecordingProgram(t)
	m := NewManager(c, func() *tea.Program { return p }, 5)
	return m, Job{File: model.FileInfo{Name: "report.pdf"}, LocalPath: t.TempDir(), RemotePath: "/srv", Direction: Upload}, msgs
}

func TestAnUploadGoesToAPartThenIsRenamed(t *testing.T) {
	c := &renameClient{}
	m, job, msgs := uploading(t, c)
	m.run(job)
	waitFor(t, msgs, isDone)
	if len(c.uploaded) != 1 || c.uploaded[0] != "/srv/.report.pdf.part" {
		t.Errorf("uploaded %v, want [/srv/.report.pdf.part]", c.uploaded)
	}
	if len(c.renamed) != 1 || c.renamed[0] != [2]string{"/srv/.report.pdf.part", "/srv/report.pdf"} {
		t.Errorf("renamed %v", c.renamed)
	}
	if len(c.deleted) != 0 {
		t.Errorf("deleted %v, want nothing", c.deleted)
	}
}

func TestAnUploadReplacesAFileTheServerWillNotRenameOver(t *testing.T) {
	c := &renameClient{renameErr: []error{errors.New("550 file exists"), nil}}
	m, job, msgs := uploading(t, c)
	m.run(job)
	waitFor(t, msgs, isDone)
	if len(c.deleted) != 1 || c.deleted[0] != "/srv/report.pdf" {
		t.Errorf("deleted %v, want [/srv/report.pdf]", c.deleted)
	}
	if len(c.renamed) != 2 {
		t.Errorf("renamed %v, want two attempts", c.renamed)
	}
}

func TestAFailedMoveKeepsTheUploadedPart(t *testing.T) {
	denied := errors.New("permission denied")
	c := &renameClient{renameErr: []error{denied, denied}}
	m, job, msgs := uploading(t, c)
	m.run(job)
	waitFor(t, msgs, func(msg tea.Msg) bool { _, ok := msg.(shared.TransferErrorMsg); return ok })
	waitFor(t, msgs, isLog("Could not move /srv/report.pdf into place: permission denied. The new file is kept as /srv/.report.pdf.part"))
	if len(c.deleted) != 1 || c.deleted[0] != "/srv/report.pdf" {
		t.Errorf("deleted %v, want only [/srv/report.pdf]", c.deleted)
	}
}

// shortClient downloads two bytes and reports them, then ends as if the file
// were complete.
type shortClient struct{ dirClient }

func (c *shortClient) Download(_ context.Context, _, localPath string, progress func(int64)) error {
	os.WriteFile(localPath, []byte("ab"), 0o644)
	progress(2)
	return nil
}

func isError(msg tea.Msg) bool { _, ok := msg.(shared.TransferErrorMsg); return ok }

func TestAShortDownloadIsAnError(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	m, job := overwriting(t, &shortClient{})
	m.program = func() *tea.Program { return p }
	job.File.Size = 5
	m.run(job)
	e := waitFor(t, msgs, isError).(shared.TransferErrorMsg)
	if e.Err == nil || e.Err.Error() != "size mismatch: got 2 bytes, expected 5" {
		t.Errorf("error %v", e.Err)
	}
	if got := contents(t, filepath.Join(job.LocalPath, "report.pdf")); got != "old" {
		t.Errorf("report.pdf reads %q, want the old contents", got)
	}
	gone(t, filepath.Join(job.LocalPath, ".report.pdf.part"))
}

// emptyClient downloads an empty file without reporting progress.
type emptyClient struct{ dirClient }

func (c *emptyClient) Download(_ context.Context, _, localPath string, _ func(int64)) error {
	return os.WriteFile(localPath, nil, 0o644)
}

func TestAnEmptyFileIsNotShort(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	m, job := overwriting(t, &emptyClient{})
	m.program = func() *tea.Program { return p }
	m.run(job)
	waitFor(t, msgs, isDone)
}

func TestASymlinkIsNotSizeChecked(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	m, job := overwriting(t, &shortClient{})
	m.program = func() *tea.Program { return p }
	job.File.Size, job.File.Type = 5, model.FileTypeSymlink
	m.run(job)
	waitFor(t, msgs, isDone)
}

func TestCancellingWhileTheOriginalIsReplacedKeepsThePart(t *testing.T) {
	denied := errors.New("permission denied")
	ctx, cancel := context.WithCancel(context.Background())
	c := &renameClient{renameErr: []error{denied, denied}, onDelete: cancel}
	m, job, msgs := uploading(t, c)
	job.ctx = ctx
	m.run(job)
	waitFor(t, msgs, isLogWithPrefix("Could not move /srv/report.pdf into place"))
	if len(c.deleted) != 1 || c.deleted[0] != "/srv/report.pdf" {
		t.Errorf("deleted %v, want only [/srv/report.pdf]", c.deleted)
	}
}

func TestAFileEditedAfterTheListingUploadsWhole(t *testing.T) {
	c := &renameClient{}
	m, job, msgs := uploading(t, c)
	job.File.Size = 3
	os.WriteFile(filepath.Join(job.LocalPath, "report.pdf"), []byte("edited after the listing"), 0o644)
	m.run(job)
	waitFor(t, msgs, isDone)
}

func TestAFolderWithASymlinkToAFileUploads(t *testing.T) {
	local := t.TempDir()
	os.Mkdir(filepath.Join(local, "site"), 0o755)
	target := filepath.Join(local, "target.html")
	os.WriteFile(target, []byte("a page that is longer than its link"), 0o644)
	os.Symlink(target, filepath.Join(local, "site", "index.html"))
	c := &renameClient{}
	p, msgs := startRecordingProgram(t)
	m := NewManager(c, func() *tea.Program { return p }, 5)
	m.runDir(Job{File: model.FileInfo{Name: "site", Type: model.FileTypeDir}, LocalPath: local, RemotePath: "/srv", Direction: Upload})
	waitFor(t, msgs, isDone)
}

// grownClient serves a report.pdf that grew to 25 bytes after the panel
// listed it.
type grownClient struct{ dirClient }

func (c *grownClient) Download(_ context.Context, _, localPath string, progress func(int64)) error {
	os.WriteFile(localPath, []byte("grew after it was listed"), 0o644)
	progress(25)
	return nil
}

func TestAFileThatGrewAfterTheListingDownloadsWhole(t *testing.T) {
	c := &grownClient{dirClient{tree: map[string][]model.FileInfo{"/pub": {{Name: "report.pdf", Size: 25}}}}}
	p, msgs := startRecordingProgram(t)
	m, job := overwriting(t, c)
	m.program = func() *tea.Program { return p }
	job.File.Size = 3
	m.run(job)
	waitFor(t, msgs, isDone)
}

func TestAnUploadTakesThePermissionsOfTheFileItReplaces(t *testing.T) {
	c := &renameClient{}
	m, job, msgs := uploading(t, c)
	m.run(job)
	waitFor(t, msgs, isDone)
	want := []string{"keep /srv/report.pdf on /srv/.report.pdf.part", "rename /srv/.report.pdf.part"}
	if !slices.Equal(c.calls, want) {
		t.Errorf("calls %q, want %q", c.calls, want)
	}
}
