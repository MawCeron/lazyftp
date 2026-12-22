package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MawCeron/lazyftp/internal/client"
	"github.com/MawCeron/lazyftp/internal/config"
)

// connectWithPending connects the app to nas.lan as ana over SFTP, with a
// pending file at path.
func connectWithPending(path string) App {
	m, _ := connecting().WithPendingPath(path).Update(connectedMsg{seq: 1, client: &stubClient{}, host: "nas.lan", port: 22, user: "ana", addr: "nas.lan:22", protocol: client.SFTP})
	return m.(App)
}

func pendingFile(t *testing.T, jobs ...config.PendingJob) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pending.toml")
	if err := config.SavePending(path, jobs); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestConnectingToAServerWithPendingJobsOpensTheDialog(t *testing.T) {
	other := config.PendingJob{Host: "other.lan", User: "ana", Port: 22, Protocol: "SFTP", Direction: "upload", Name: "x"}
	a := connectWithPending(pendingFile(t, other, entry("a.bin", "/tmp"), entry("b.bin", "/tmp")))

	if a.pending == nil || len(a.pending.jobs) != 2 || a.pending.jobs[0].Name != "a.bin" {
		t.Errorf("dialog = %+v, want the two entries of nas.lan", a.pending)
	}
}

func TestConnectingToAnotherServerOpensNothing(t *testing.T) {
	a := connectWithPending(pendingFile(t, config.PendingJob{Host: "other.lan", User: "ana", Port: 22, Protocol: "SFTP", Direction: "upload", Name: "x"}))

	if a.pending != nil {
		t.Errorf("dialog = %+v, want none", a.pending)
	}
}

func TestTheDialogReturnsOnTheNextConnectionAfterEsc(t *testing.T) {
	path := pendingFile(t, entry("a.bin", "/tmp"))
	a := connectWithPending(path)
	if a.pending == nil {
		t.Fatal("the dialog did not open")
	}

	a, _ = pressAll(roomy(a), escKey)
	if a.pending != nil {
		t.Fatal("Esc did not close the dialog")
	}

	if again := connectWithPending(path); again.pending == nil || len(again.pending.jobs) != 1 {
		t.Errorf("on the next connection the dialog is %+v, want the entry offered again", again.pending)
	}
}

func TestAMissingPendingFileOpensNothingAndLogsNothing(t *testing.T) {
	a := connectWithPending(filepath.Join(t.TempDir(), "pending.toml"))

	if a.pending != nil {
		t.Errorf("dialog = %+v", a.pending)
	}
	for _, line := range logLines(a) {
		if strings.Contains(line, "pending") {
			t.Errorf("the Log mentions pending transfers: %q", line)
		}
	}
}

func TestAMalformedPendingFileLogsOnceAndOpensNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pending.toml")
	os.WriteFile(path, []byte("[[job]\nhost = "), 0o600)

	a := connectWithPending(path)

	if a.pending != nil || !a.connected {
		t.Errorf("dialog = %+v, connected = %v; want it connected with no dialog", a.pending, a.connected)
	}
	var said int
	for _, e := range a.log.entries {
		if strings.HasPrefix(e.Message, "Ignoring pending transfers file: ") && e.Level == LogInfo {
			said++
		}
	}
	if said != 1 {
		t.Errorf("the Log said so %d times: %v", said, logLines(a))
	}
}

func TestWithoutAPendingPathConnectingOpensNothing(t *testing.T) {
	m, _ := connecting().Update(connectedMsg{seq: 1, client: &stubClient{}, host: "nas.lan", port: 22, user: "ana", addr: "nas.lan:22", protocol: client.SFTP})

	if m.(App).pending != nil {
		t.Error("a dialog opened with no file configured")
	}
}

func TestTheDialogOpensOverTheHelpScreen(t *testing.T) {
	a := connecting().WithPendingPath(pendingFile(t, entry("marker.bin", "/tmp")))
	a.helpOpen = true

	m, _ := a.Update(connectedMsg{seq: 1, client: &stubClient{}, host: "nas.lan", port: 22, user: "ana", addr: "nas.lan:22", protocol: client.SFTP})
	got := roomy(m.(App))

	if got.pending == nil || got.helpOpen {
		t.Fatalf("pending = %v, helpOpen = %v; want the dialog open and the help closed", got.pending, got.helpOpen)
	}
	if !strings.Contains(got.View().Content, "marker.bin") {
		t.Error("the dialog takes the keys but is not on screen")
	}
}
