package client

import (
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
)

// permFS is an in-memory server whose root holds script.sh (0640) and www (a
// directory, 0755), and which records the permissions every chmod asks for.
// The stock in-memory handler ignores them.
type permFS struct {
	sftp.FileLister
	sftp.FileCmder

	mu  sync.Mutex
	set map[string]os.FileMode
}

type permEntry struct {
	name string
	mode os.FileMode
}

func (e permEntry) Name() string       { return e.name }
func (e permEntry) Size() int64        { return 0 }
func (e permEntry) Mode() os.FileMode  { return e.mode }
func (e permEntry) ModTime() time.Time { return time.Time{} }
func (e permEntry) IsDir() bool        { return e.mode.IsDir() }
func (e permEntry) Sys() any           { return nil }

type permList []os.FileInfo

func (l permList) ListAt(ls []os.FileInfo, offset int64) (int, error) {
	if offset >= int64(len(l)) {
		return 0, io.EOF
	}
	n := copy(ls, l[offset:])
	if n < len(ls) {
		return n, io.EOF
	}
	return n, nil
}

func (fs *permFS) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	if r.Method == "List" && r.Filepath == "/" {
		return permList{
			permEntry{"script.sh", 0o640},
			permEntry{"www", os.ModeDir | 0o755},
			permEntry{"shared", os.ModeDir | os.ModeSetgid | 0o775},
			permEntry{"link", os.ModeSymlink | 0o777},
		}, nil
	}
	return fs.FileLister.Filelist(r)
}

func (fs *permFS) Filecmd(r *sftp.Request) error {
	if r.Method == "Setstat" && r.AttrFlags().Permissions {
		if r.Filepath != "/script.sh" && r.Filepath != "/www" {
			return os.ErrNotExist
		}
		fs.mu.Lock()
		fs.set[r.Filepath] = r.Attributes().FileMode().Perm()
		fs.mu.Unlock()
		return nil
	}
	return fs.FileCmder.Filecmd(r)
}

func (fs *permFS) modeOf(path string) (os.FileMode, bool) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	m, ok := fs.set[path]
	return m, ok
}

func startPermServer(t *testing.T) (*testServer, *permFS) {
	t.Helper()
	mem := sftp.InMemHandler()
	fs := &permFS{FileLister: mem.FileList, FileCmder: mem.FileCmd, set: map[string]os.FileMode{}}
	return startServerWith(t, sftp.Handlers{FileGet: mem.FileGet, FilePut: mem.FilePut, FileCmd: fs, FileList: fs}), fs
}

func TestSFTPListReportsEachFilesPermissions(t *testing.T) {
	s, _ := startPermServer(t)
	c, _ := s.connect(t, nil)

	files, err := c.List("/")
	if err != nil {
		t.Fatal(err)
	}
	modes := map[string]os.FileMode{}
	for _, f := range files {
		modes[f.Name] = f.Mode
	}
	if modes["script.sh"] != 0o640 || modes["www"] != 0o755 {
		t.Errorf("modes = %v, want script.sh 0640 and www 0755", modes)
	}
	if modes["shared"] != 0o775|os.ModeSetgid {
		t.Errorf("shared = %v, want 0775 with setgid kept", modes["shared"])
	}
	if modes["link"] != 0 {
		t.Errorf("link = %v, want no mode: a link has none of its own", modes["link"])
	}
}

func TestSFTPChmodAppliesExactlyTheBitsGiven(t *testing.T) {
	s, fs := startPermServer(t)
	c, _ := s.connect(t, nil)

	for path, mode := range map[string]os.FileMode{"/script.sh": 0, "/www": 0o755} {
		if err := c.Chmod(path, mode); err != nil {
			t.Fatalf("Chmod %s: %v", path, err)
		}
		if got, ok := fs.modeOf(path); !ok || got != mode {
			t.Errorf("%s was set to %v (%v), want %v", path, got, ok, mode)
		}
	}
}

func TestSFTPChmodSurvivesADroppedSession(t *testing.T) {
	s, fs := startPermServer(t)
	c, _ := s.connect(t, nil)
	s.dropAll()

	if err := c.Chmod("/script.sh", 0o600); err != nil {
		t.Fatalf("Chmod after a drop: %v", err)
	}
	if got, _ := fs.modeOf("/script.sh"); got != 0o600 {
		t.Errorf("set to %v, want 0600", got)
	}
}

func TestSFTPChmodOnAMissingFileIsAnError(t *testing.T) {
	s, _ := startPermServer(t)
	c, _ := s.connect(t, nil)

	if err := c.Chmod("/missing", 0o644); err == nil {
		t.Error("Chmod on a missing file succeeded")
	}
}

func TestFTPChmodSaysItNeedsSFTP(t *testing.T) {
	s := startFakeFTP(t)
	c := connectFakeFTP(t, s)

	err := c.Chmod("/file.txt", 0o644)

	if err == nil || err.Error() != "permissions can only be changed over SFTP" {
		t.Errorf("Chmod error = %v, want the SFTP-only message", err)
	}
	for _, line := range s.sent() {
		if strings.HasPrefix(line, "SITE") {
			t.Errorf("the client sent %q", line)
		}
	}
}

func TestFTPListLeavesModeEmpty(t *testing.T) {
	s := startFakeFTP(t)
	s.listing = "-rw-r--r--   1 u g 5 Jan 01  2026 file.txt\r\n"
	c := connectFakeFTP(t, s)

	files, err := c.List("/")
	if err != nil || len(files) != 1 || files[0].Mode != 0 {
		t.Errorf("List = %+v, %v; want one file with no mode", files, err)
	}
}
