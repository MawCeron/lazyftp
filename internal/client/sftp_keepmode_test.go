package client

import (
	"os"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
)

// modeFS is an in-memory server where /secret.env reads as 0600, recording
// the permissions every chmod asks for.
type modeFS struct {
	sftp.FileLister
	sftp.FileCmder

	mu  sync.Mutex
	set map[string]os.FileMode
}

type fileInfo struct {
	name string
	mode os.FileMode
}

func (f fileInfo) Name() string       { return f.name }
func (f fileInfo) Size() int64        { return 0 }
func (f fileInfo) Mode() os.FileMode  { return f.mode }
func (f fileInfo) ModTime() time.Time { return time.Time{} }
func (f fileInfo) IsDir() bool        { return false }
func (f fileInfo) Sys() any           { return nil }

type oneInfo []os.FileInfo

func (l oneInfo) ListAt(ls []os.FileInfo, offset int64) (int, error) {
	return copy(ls, l[offset:]), nil
}

func (fs *modeFS) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	if r.Method == "Stat" && r.Filepath == "/secret.env" {
		return oneInfo{fileInfo{"secret.env", 0o600}}, nil
	}
	return fs.FileLister.Filelist(r)
}

func (fs *modeFS) Filecmd(r *sftp.Request) error {
	if r.Method == "Setstat" && r.AttrFlags().Permissions {
		fs.mu.Lock()
		fs.set[r.Filepath] = r.Attributes().FileMode().Perm()
		fs.mu.Unlock()
		return nil
	}
	return fs.FileCmder.Filecmd(r)
}

func TestKeepModeGivesTheReplacementTheOriginalsPermissions(t *testing.T) {
	mem := sftp.InMemHandler()
	fs := &modeFS{FileLister: mem.FileList, FileCmder: mem.FileCmd, set: map[string]os.FileMode{}}
	s := startServerWith(t, sftp.Handlers{FileGet: mem.FileGet, FilePut: mem.FilePut, FileCmd: fs, FileList: fs})
	c, _ := s.connect(t, nil)

	if err := c.KeepMode("/secret.env", "/.secret.env.part"); err != nil {
		t.Fatal(err)
	}
	if err := c.KeepMode("/missing.txt", "/.missing.txt.part"); err != nil {
		t.Errorf("a new file: %v", err)
	}
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if got, ok := fs.set["/.secret.env.part"]; !ok || got != 0o600 {
		t.Errorf("chmods %v, want /.secret.env.part at 0600", fs.set)
	}
	if len(fs.set) != 1 {
		t.Errorf("chmods %v, want only the part of the existing file", fs.set)
	}
}
