package transfer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/MawCeron/lazyftp/internal/client"
	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/shared"
)

func TestDoneLineNamesDirectionSizeAndTime(t *testing.T) {
	if got, want := doneLine(Upload, "report.pdf", 47396659, 3200*time.Millisecond), "Uploaded report.pdf: 45.2 MB in 3.2s"; got != want {
		t.Errorf("doneLine = %q, want %q", got, want)
	}
	if got, want := doneLine(Download, "a.jpg", 0, 400*time.Millisecond), "Downloaded a.jpg: 0 B in 0.4s"; got != want {
		t.Errorf("doneLine = %q, want %q", got, want)
	}
}

func TestACompletedTransferLogsItsDirectionSizeAndTime(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "big.bin"), make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	p, msgs := startRecordingProgram(t)
	m := NewManager(&dirClient{}, func() *tea.Program { return p }, 5)

	m.Enqueue([]Job{{File: model.FileInfo{Name: "big.bin", Size: 2048}, LocalPath: dir, RemotePath: "/", Direction: Upload}})
	got := collectUntil(t, msgs, isDone)

	if n := count(got, isLogWithPrefix("Uploaded big.bin: 2.0 KB in ")); n != 1 {
		t.Errorf("%d completion lines, want 1", n)
	}
	if n := count(got, isLogWithPrefix("Complete transfer")); n != 0 {
		t.Errorf("the old completion line is still sent")
	}
}

func TestSummaryLineCountsFilesFailuresAndSkips(t *testing.T) {
	for _, c := range []struct {
		files, failed, skipped int
		want                   string
	}{
		{42, 0, 0, "Uploaded photos: 42 files, 1.2 GB in 3m 10s"},
		{40, 2, 1, "Uploaded photos: 40 files, 1.2 GB in 3m 10s, 2 failed, 1 skipped"},
		{1, 0, 0, "Uploaded photos: 1 file, 1.2 GB in 3m 10s"},
		{3, 0, 1, "Uploaded photos: 3 files, 1.2 GB in 3m 10s, 1 skipped"},
	} {
		if got := summaryLine(Upload, "photos", c.files, c.failed, c.skipped, 1288490189, 190*time.Second); got != c.want {
			t.Errorf("summaryLine = %q, want %q", got, c.want)
		}
	}
}

// photosUp is a local folder photos holding a file of ten bytes per name, to
// upload under /remote.
func photosUp(t *testing.T, names ...string) Job {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "photos")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), make([]byte, 10), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Job{File: model.FileInfo{Name: "photos", Type: model.FileTypeDir}, LocalPath: root, RemotePath: "/remote", Direction: Upload}
}

func logs(got []tea.Msg) []shared.LogMsg {
	var out []shared.LogMsg
	for _, m := range got {
		if l, ok := m.(shared.LogMsg); ok {
			out = append(out, l)
		}
	}
	return out
}

func lastLog(t *testing.T, got []tea.Msg) shared.LogMsg {
	t.Helper()
	l := logs(got)
	if len(l) == 0 {
		t.Fatal("nothing was logged")
	}
	return l[len(l)-1]
}

func runFolder(t *testing.T, c client.Client, job Job, limits *Limits) []tea.Msg {
	t.Helper()
	p, msgs := startRecordingProgram(t)
	m := NewManager(c, func() *tea.Program { return p }, 5)
	if limits != nil {
		m.SetLimits(*limits)
	}
	return walkAll(t, m, p, msgs, job)
}

func TestAFolderLogsASummaryAfterItsFiles(t *testing.T) {
	got := runFolder(t, &dirClient{}, photosUp(t, "a.jpg", "b.jpg"), nil)

	last := lastLog(t, got)
	if !strings.HasPrefix(last.Message, "Uploaded photos: 2 files, 20 B in ") || last.Level != shared.LogSuccess {
		t.Errorf("last log = %q at level %v, want the success summary", last.Message, last.Level)
	}
}

func TestAnEmptyFolderLogsAZeroSummary(t *testing.T) {
	got := runFolder(t, &dirClient{}, photosUp(t), nil)

	if last := lastLog(t, got); !strings.HasPrefix(last.Message, "Uploaded photos: 0 files, 0 B in ") || last.Level != shared.LogSuccess {
		t.Errorf("last log = %q at level %v", last.Message, last.Level)
	}
}

type failingUpload struct {
	dirClient
	bad string
}

func (c *failingUpload) Upload(ctx context.Context, local, remote string, progress func(int64)) error {
	if filepath.Base(local) == c.bad {
		return errors.New("boom")
	}
	return c.dirClient.Upload(ctx, local, remote, progress)
}

func TestAFolderWithAFailedFileSummarisesItAtErrorLevel(t *testing.T) {
	got := runFolder(t, &failingUpload{bad: "b.jpg"}, photosUp(t, "a.jpg", "b.jpg"), nil)

	last := lastLog(t, got)
	if !strings.HasPrefix(last.Message, "Uploaded photos: 1 file, 10 B in ") || !strings.HasSuffix(last.Message, ", 1 failed") || last.Level != shared.LogError {
		t.Errorf("last log = %q at level %v", last.Message, last.Level)
	}
}

func TestASkippedFileIsCountedInTheSummary(t *testing.T) {
	c := &dirClient{
		tree:     map[string][]model.FileInfo{"/remote": {{Name: "photos", Type: model.FileTypeDir}}, "/remote/photos": {{Name: "a.jpg"}}},
		mkdirErr: map[string]error{"/remote/photos": errors.New("exists")},
	}
	job := photosUp(t, "a.jpg", "b.jpg")
	job.OnExisting = Skip

	got := runFolder(t, c, job, nil)

	last := lastLog(t, got)
	if !strings.HasPrefix(last.Message, "Uploaded photos: 1 file, 10 B in ") || !strings.HasSuffix(last.Message, ", 1 skipped") {
		t.Errorf("last log = %q", last.Message)
	}
}

type cancelOnUpload struct {
	dirClient
	cancel context.CancelFunc
}

func (c *cancelOnUpload) Upload(ctx context.Context, local, remote string, progress func(int64)) error {
	c.cancel()
	return c.dirClient.Upload(ctx, local, remote, progress)
}

func TestACancelledFolderLogsNoSummary(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	job := photosUp(t, "a.jpg", "b.jpg")
	job.ctx = ctx

	got := runFolder(t, &cancelOnUpload{cancel: cancel}, job, nil)

	if n := count(got, isLogWithPrefix("Uploaded photos:")); n != 0 {
		t.Errorf("a cancelled folder logged %d summaries", n)
	}
}

func TestAStoppedWalkStillLogsASummary(t *testing.T) {
	got := runFolder(t, &dirClient{}, photosUp(t, "a.jpg", "b.jpg", "c.jpg"), &Limits{Depth: 64, Entries: 2})

	l := logs(got)
	n := len(l)
	if n < 2 || !strings.HasPrefix(l[n-2].Message, "Stopped photos:") || !strings.HasPrefix(l[n-1].Message, "Uploaded photos: 2 files, ") {
		t.Errorf("logs ended %+v", l[max(0, n-2):])
	}
}

func TestAFolderThatCannotBeCreatedCountsAsFailed(t *testing.T) {
	job := photosUp(t, "a.jpg")
	if err := os.Mkdir(filepath.Join(job.LocalPath, "photos", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	c := &dirClient{mkdirErr: map[string]error{"/remote/photos/sub": errors.New("denied")}}

	got := runFolder(t, c, job, nil)

	if last := lastLog(t, got); !strings.HasSuffix(last.Message, ", 1 failed") || last.Level != shared.LogError {
		t.Errorf("last log = %q at level %v", last.Message, last.Level)
	}
}
