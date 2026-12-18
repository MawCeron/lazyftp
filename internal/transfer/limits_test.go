package transfer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/MawCeron/lazyftp/internal/model"
)

// loopClient is a server whose every folder holds a file and itself.
type loopClient struct{ dirClient }

func (c *loopClient) List(string) ([]model.FileInfo, error) {
	return []model.FileInfo{
		{Name: "f.txt", Type: model.FileTypeFile, Size: 1},
		{Name: "loop", Type: model.FileTypeDir},
	}, nil
}

func (c *loopClient) Download(_ context.Context, remotePath, localPath string, progress func(int64)) error {
	c.downloaded = append(c.downloaded, remotePath)
	progress(1)
	return os.WriteFile(localPath, []byte("x"), 0o644)
}

type walkEnded struct{}

func isWalkEnded(msg tea.Msg) bool { _, ok := msg.(walkEnded); return ok }

// walkAll runs one folder job and returns every message it sent.
func walkAll(t *testing.T, m *Manager, p *tea.Program, msgs <-chan tea.Msg, job Job) []tea.Msg {
	t.Helper()
	return sendAll(t, p, msgs, func() {
		if job.Direction == Upload {
			m.runDir(job)
		} else {
			m.runDirDownload(job)
		}
	})
}

// sendAll runs f on its own goroutine and returns every message it sent.
func sendAll(t *testing.T, p *tea.Program, msgs <-chan tea.Msg, f func()) []tea.Msg {
	t.Helper()
	go func() {
		f()
		p.Send(walkEnded{})
	}()
	return collectUntil(t, msgs, isWalkEnded)
}

func TestASelfReferentialTreeStopsAtTheDepthLimit(t *testing.T) {
	stub := &loopClient{}
	p, msgs := startRecordingProgram(t)
	m := NewManager(stub, func() *tea.Program { return p }, 5)
	m.SetLimits(Limits{Depth: 3, Entries: 1000})

	got := walkAll(t, m, p, msgs, Job{
		File:       model.FileInfo{Name: "loop", Type: model.FileTypeDir},
		LocalPath:  t.TempDir(),
		RemotePath: "/",
		Direction:  Download,
	})

	stop := "Stopped loop: more than 3 folder levels (max_transfer_depth)"
	if n := count(got, isLog(stop)); n != 1 {
		t.Fatalf("%d stop lines, want 1", n)
	}
	if len(stub.downloaded) != 3 {
		t.Fatalf("downloaded %v, want f.txt at three levels", stub.downloaded)
	}
	after := got[slices.IndexFunc(got, isLog(stop))+1:]
	// Only the folder's summary may follow the stop line.
	if n := count(after, func(msg tea.Msg) bool { return !isWalkEnded(msg) && !isLogWithPrefix("Downloaded loop:")(msg) }); n != 0 {
		t.Fatalf("the walk sent %d messages after it stopped", n)
	}
}

func TestADeepLocalChainStopsAnUpload(t *testing.T) {
	tmp := t.TempDir()
	dir := tmp
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		dir = filepath.Join(dir, name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		// Named to come before the folder, so it is sent before the walk goes deeper.
		if err := os.WriteFile(filepath.Join(dir, "0.txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stub := &dirClient{tree: map[string][]model.FileInfo{}}
	p, msgs := startRecordingProgram(t)
	m := NewManager(stub, func() *tea.Program { return p }, 5)
	m.SetLimits(Limits{Depth: 2, Entries: 1000})

	got := walkAll(t, m, p, msgs, Job{
		File:       model.FileInfo{Name: "a", Type: model.FileTypeDir},
		LocalPath:  tmp,
		RemotePath: "/remote",
		Direction:  Upload,
	})

	if count(got, isLog("Stopped a: more than 2 folder levels (max_transfer_depth)")) != 1 {
		t.Fatalf("no stop line; uploaded %v", stub.uploaded)
	}
	want := []string{"/remote/a/0.txt", "/remote/a/b/0.txt"}
	if !slices.Equal(stub.uploaded, want) {
		t.Fatalf("uploaded %v, want %v", stub.uploaded, want)
	}
}

func TestASmallFolderTransfersAsBeforeWithDefaults(t *testing.T) {
	stub := &dirClient{tree: map[string][]model.FileInfo{
		"/remote/photos": {
			{Name: "a.jpg", Type: model.FileTypeFile},
			{Name: "b.jpg", Type: model.FileTypeFile},
			{Name: "c.jpg", Type: model.FileTypeFile},
		},
	}}
	p, msgs := startRecordingProgram(t)
	m := NewManager(stub, func() *tea.Program { return p }, 5)

	got := walkAll(t, m, p, msgs, Job{
		File:       model.FileInfo{Name: "photos", Type: model.FileTypeDir},
		LocalPath:  t.TempDir(),
		RemotePath: "/remote",
		Direction:  Download,
	})

	if len(stub.downloaded) != 3 {
		t.Fatalf("downloaded %v, want all three", stub.downloaded)
	}
	if n := count(got, isLogWithPrefix("Stopped")); n != 0 {
		t.Fatalf("%d stop lines on a small folder", n)
	}
}

// tenFiles is a folder photos of ten files of size bytes each.
func tenFiles(size int64) *dirClient {
	var files []model.FileInfo
	for i := range 10 {
		files = append(files, model.FileInfo{Name: fmt.Sprintf("%d.jpg", i), Type: model.FileTypeFile, Size: size})
	}
	return &dirClient{tree: map[string][]model.FileInfo{"/remote/photos": files}}
}

func photos(t *testing.T) Job {
	return Job{
		File:       model.FileInfo{Name: "photos", Type: model.FileTypeDir},
		LocalPath:  t.TempDir(),
		RemotePath: "/remote",
		Direction:  Download,
	}
}

func TestAFolderWithTooManyEntriesStops(t *testing.T) {
	stub := tenFiles(1)
	p, msgs := startRecordingProgram(t)
	m := NewManager(stub, func() *tea.Program { return p }, 5)
	m.SetLimits(Limits{Depth: 64, Entries: 5})

	got := walkAll(t, m, p, msgs, photos(t))

	if count(got, isLog("Stopped photos: more than 5 entries (max_transfer_entries)")) != 1 {
		t.Fatalf("no stop line; downloaded %v", stub.downloaded)
	}
	if len(stub.downloaded) != 5 {
		t.Fatalf("downloaded %v, want five", stub.downloaded)
	}
}

func TestAFolderPastTheByteLimitStopsBeforeTheFile(t *testing.T) {
	stub := tenFiles(4)
	stub.tree["/remote/photos"] = stub.tree["/remote/photos"][:5]
	p, msgs := startRecordingProgram(t)
	m := NewManager(stub, func() *tea.Program { return p }, 5)
	m.SetLimits(Limits{Depth: 64, Entries: 1000, Bytes: 10})

	got := walkAll(t, m, p, msgs, photos(t))

	if count(got, isLog("Stopped photos: more than 10 B (max_transfer_bytes)")) != 1 {
		t.Fatalf("no stop line; downloaded %v", stub.downloaded)
	}
	if len(stub.downloaded) != 2 {
		t.Fatalf("downloaded %v, want two", stub.downloaded)
	}
}
