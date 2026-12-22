package ui

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/MawCeron/lazyftp/internal/client"
	"github.com/MawCeron/lazyftp/internal/config"
	"github.com/MawCeron/lazyftp/internal/transfer"
)

func entry(name, dir string) config.PendingJob {
	return config.PendingJob{Host: "nas.lan", User: "ana", Port: 22, Protocol: "SFTP", Direction: "upload", LocalDir: dir, RemoteDir: "/srv", Name: name}
}

// offered is a connected app (to nas.lan as ana) whose pending dialog is open
// on the given entries, with the file holding them and a manager that keeps
// whatever it is given running.
func offered(t *testing.T, entries ...config.PendingJob) (App, string, *transfer.Manager) {
	t.Helper()
	c := &heldClient{release: make(chan struct{})}
	m := transfer.NewManager(c, func() *tea.Program { return headlessProgram(t) }, 5)
	t.Cleanup(func() { close(c.release); waitUntilIdle(t, m) })
	path := filepath.Join(t.TempDir(), "pending.toml")
	config.SavePending(path, entries)
	a := roomy(connectedTo(c, m)).WithPendingPath(path)
	a.connServer = nas
	a.pending = &pendingDialog{jobs: entries}
	return a, path, m
}

func TestThePendingDialogListsWhatWasOutstanding(t *testing.T) {
	var entries []config.PendingJob
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		entries = append(entries, entry(n+".bin", "/tmp"))
	}
	entries[1].Direction = "download"

	view := pendingDialog{jobs: entries}.View(100)

	for _, want := range []string{"7 transfers", "a.bin", "e.bin", "2 more", "Enter", "re-queue", "discard", "later"} {
		if !strings.Contains(view, want) {
			t.Errorf("the dialog lacks %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "f.bin") {
		t.Errorf("the dialog lists past five items:\n%s", view)
	}
}

func TestEnterRequeuesTheEntriesAsNewJobs(t *testing.T) {
	a, _, m := offered(t, entry("a.bin", "/tmp"), entry("b.bin", "/tmp"))

	a, _ = pressAll(a, enterKey)

	if a.pending != nil {
		t.Error("the dialog stayed open")
	}
	var got []string
	for _, j := range m.Pending() {
		got = append(got, j.File.Name)
		if j.Direction != transfer.Upload || j.LocalPath != "/tmp" || j.RemotePath != "/srv" {
			t.Errorf("job = %+v", j)
		}
	}
	if !reflect.DeepEqual(got, []string{"a.bin", "b.bin"}) {
		t.Errorf("the manager holds %v, want a.bin and b.bin", got)
	}
}

func TestEnterAndDRemoveOnlyThatServersEntries(t *testing.T) {
	otherHost := config.PendingJob{Host: "other.lan", User: "ana", Port: 22, Protocol: "SFTP", Direction: "upload", Name: "x"}
	otherUser := config.PendingJob{Host: "nas.lan", User: "bob", Port: 22, Protocol: "SFTP", Direction: "upload", Name: "y"}
	for _, k := range []tea.KeyPressMsg{enterKey, keyMsg("d")} {
		a, path, _ := offered(t, otherHost, entry("a.bin", "/tmp"), otherUser)
		a.pending = &pendingDialog{jobs: []config.PendingJob{entry("a.bin", "/tmp")}}

		pressAll(a, k)

		got, _ := config.LoadPending(path)
		if !reflect.DeepEqual(got, []config.PendingJob{otherHost, otherUser}) {
			t.Errorf("after %v the file holds %v, want only the other servers' entries", k, pendingNames(got))
		}
	}
}

func TestDiscardRemovesTheEntriesAndQueuesNothing(t *testing.T) {
	a, path, m := offered(t, entry("a.bin", "/tmp"))

	a, _ = pressAll(a, keyMsg("d"))

	if a.pending != nil || len(m.Pending()) != 0 {
		t.Errorf("dialog %v, manager holds %d jobs", a.pending, len(m.Pending()))
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the file is still there: %v", err)
	}
}

func TestEscKeepsTheEntriesAndClosesTheDialog(t *testing.T) {
	a, path, m := offered(t, entry("a.bin", "/tmp"))

	a, _ = pressAll(a, escKey)

	got, _ := config.LoadPending(path)
	if a.pending != nil || len(got) != 1 || len(m.Pending()) != 0 {
		t.Errorf("dialog %v, file %v, manager %d", a.pending, pendingNames(got), len(m.Pending()))
	}
}

// recordingClient opens the local file as a real client does, and notes which
// uploads got that far.
type recordingClient struct {
	stubClient
	mu   sync.Mutex
	sent []string
}

func (c *recordingClient) Upload(_ context.Context, local, _ string, _ func(int64)) error {
	f, err := os.Open(local)
	if err != nil {
		return err
	}
	f.Close()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sent = append(c.sent, filepath.Base(local))
	return nil
}

func TestARequeuedUploadWhoseSourceIsGoneFailsAlone(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "here.txt"), []byte("x"), 0o644)
	c := &recordingClient{}
	m := transfer.NewManager(c, func() *tea.Program { return headlessProgram(t) }, 5)
	entries := []config.PendingJob{entry("gone.txt", dir), entry("here.txt", dir)}
	a := roomy(connectedTo(c, m)).WithPendingPath(filepath.Join(t.TempDir(), "pending.toml"))
	a.connServer = nas
	a.pending = &pendingDialog{jobs: entries}

	pressAll(a, enterKey)
	waitUntilIdle(t, m)

	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.sent) != 1 || !strings.HasSuffix(c.sent[0], "here.txt") {
		t.Errorf("uploads that got through: %v, want only here.txt", c.sent)
	}
}

func TestTheFooterShowsTheKeysOfThePendingDialog(t *testing.T) {
	got := (footerKeyMap{focus: focusLocal, pending: true}).ShortHelp()

	var descs []string
	for _, b := range got {
		descs = append(descs, b.Help().Desc)
	}
	if !reflect.DeepEqual(descs, []string{"re-queue", "discard", "later"}) {
		t.Errorf("footer = %v", descs)
	}
}

func TestADropWhileTheDialogIsOpenClosesIt(t *testing.T) {
	a, _, _ := offered(t, entry("a.bin", "/tmp"))

	a = a.closeConnection()

	if a.pending != nil {
		t.Error("the dialog stayed open over a disconnected app")
	}
}

func TestEnterWithoutAManagerKeepsTheEntries(t *testing.T) {
	a, path, _ := offered(t, entry("a.bin", "/tmp"))
	a.manager = nil

	pressAll(a, enterKey)

	if got, _ := config.LoadPending(path); len(got) != 1 {
		t.Errorf("the file holds %v, want the entry kept: nothing could be queued", pendingNames(got))
	}
}

func TestReconnectingToAnotherServerDropsTheOldDialog(t *testing.T) {
	a, path, _ := offered(t, entry("a.bin", "/tmp"))
	a.connecting, a.connectSeq = true, 1

	m, _ := a.Update(connectedMsg{seq: 1, client: &stubClient{}, host: "other.lan", port: 22, user: "ana", addr: "other.lan:22", protocol: client.SFTP})

	if m.(App).pending != nil {
		t.Error("the dialog of nas.lan survived a connection to other.lan")
	}
	if got, _ := config.LoadPending(path); len(got) != 1 {
		t.Errorf("the file holds %v, want nas.lan's entry untouched", pendingNames(got))
	}
}

func TestTheQuitDialogIsDrawnAboveThePendingOne(t *testing.T) {
	a, _, _ := offered(t, entry("marker.bin", "/tmp"))
	a.focus = focusLocal
	a.quit = &quitDialog{n: 0}

	view := a.View().Content

	if !strings.Contains(view, "No transfers are running.") {
		t.Error("the quit dialog is not on screen, though it takes the keys")
	}
	if strings.Contains(view, "marker.bin") {
		t.Error("the pending dialog is drawn over the one that takes the keys")
	}
}
