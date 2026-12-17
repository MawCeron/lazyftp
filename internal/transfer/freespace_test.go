package transfer

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/shared"
)

// fullClient downloads each file whole, at the size its tree lists.
type fullClient struct{ dirClient }

func (c *fullClient) Download(_ context.Context, remotePath, localPath string, progress func(int64)) error {
	c.downloaded = append(c.downloaded, remotePath)
	for _, f := range c.tree[path.Dir(remotePath)] {
		if f.Name == path.Base(remotePath) {
			progress(f.Size)
		}
	}
	return os.WriteFile(localPath, nil, 0o644)
}

func runOne(t *testing.T, stub *fullClient, free uint64, freeErr error) ([]tea.Msg, string) {
	t.Helper()
	stub.tree = map[string][]model.FileInfo{"/pub": {{Name: "big.iso", Type: model.FileTypeFile, Size: 5000}}}
	p, msgs := startRecordingProgram(t)
	m := NewManager(stub, func() *tea.Program { return p }, 5)
	m.freeSpace = func(string) (uint64, error) { return free, freeErr }
	local := t.TempDir()
	got := sendAll(t, p, msgs, func() {
		m.run(Job{
			File:       stub.tree["/pub"][0],
			LocalPath:  local,
			RemotePath: "/pub",
			Direction:  Download,
		})
	})
	return got, local
}

func TestADownloadThatDoesNotFitFails(t *testing.T) {
	stub := &fullClient{}
	got, local := runOne(t, stub, 1024, nil)

	want := "Not enough space for big.iso: 4.9 KB needed, 1.0 KB free"
	if count(got, func(msg tea.Msg) bool {
		e, ok := msg.(shared.TransferErrorMsg)
		return ok && e.Err.Error() == want
	}) != 1 {
		t.Fatalf("no error reading %q", want)
	}
	if len(stub.downloaded) != 0 {
		t.Fatalf("downloaded %v, want nothing", stub.downloaded)
	}
	if _, err := os.Stat(filepath.Join(local, ".big.iso.part")); !os.IsNotExist(err) {
		t.Fatalf("a part was left: %v", err)
	}
}

func TestUnreadableFreeSpaceLetsTheDownloadGoOn(t *testing.T) {
	got, _ := runOne(t, &fullClient{}, 0, errors.New("statfs failed"))
	if count(got, isDone) != 1 {
		t.Fatal("the download did not complete")
	}
}

func TestTheNextFileThatFitsStillDownloads(t *testing.T) {
	stub := &fullClient{dirClient{tree: map[string][]model.FileInfo{"/remote/photos": {
		{Name: "big.iso", Type: model.FileTypeFile, Size: 5000},
		{Name: "small.txt", Type: model.FileTypeFile, Size: 10},
	}}}}
	p, msgs := startRecordingProgram(t)
	m := NewManager(stub, func() *tea.Program { return p }, 5)
	m.freeSpace = func(string) (uint64, error) { return 1024, nil }

	got := walkAll(t, m, p, msgs, photos(t))

	if len(stub.downloaded) != 1 || stub.downloaded[0] != "/remote/photos/small.txt" {
		t.Fatalf("downloaded %v, want small.txt alone", stub.downloaded)
	}
	if count(got, isDone) != 1 || count(got, isLogWithPrefix("Stopped")) != 0 {
		t.Fatal("want small.txt done and the walk not stopped")
	}
}

func TestFreeSpaceIsReadForATempDir(t *testing.T) {
	if n, err := freeSpace(t.TempDir()); err != nil || n == 0 {
		t.Fatalf("freeSpace = %d, %v", n, err)
	}
}
