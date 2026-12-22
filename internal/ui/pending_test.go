package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/MawCeron/lazyftp/internal/client"
	"github.com/MawCeron/lazyftp/internal/config"
	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/transfer"
)

var nas = config.Connection{Host: "nas.lan", User: "ana", Port: 22, Protocol: "SFTP"}

func TestPendingFromAndJobFromAreInverses(t *testing.T) {
	jobs := []transfer.Job{
		{File: model.FileInfo{Name: "a.txt", Size: 12}, LocalPath: "/home/ana", RemotePath: "/srv", Direction: transfer.Upload},
		{File: model.FileInfo{Name: "photos", Type: model.FileTypeDir}, LocalPath: "/tmp", RemotePath: "/pub", Direction: transfer.Download, DestName: "photos.1"},
	}

	entries := pendingFrom(nas, jobs)
	if len(entries) != 2 || entries[0].Host != "nas.lan" || entries[0].Direction != "upload" || entries[1].Direction != "download" || !entries[1].Dir {
		t.Fatalf("entries = %+v", entries)
	}
	for i, e := range entries {
		got, ok := jobFrom(e)
		if !ok || !reflect.DeepEqual(got, jobs[i]) {
			t.Errorf("jobFrom(%+v) = %+v, %v; want %+v", e, got, ok, jobs[i])
		}
	}
}

func TestJobFromRefusesADirectionItDoesNotKnow(t *testing.T) {
	if _, ok := jobFrom(config.PendingJob{Name: "a", Direction: "sideways"}); ok {
		t.Error("an unknown direction was taken")
	}
}

func TestConnectingKeepsTheServerIdentity(t *testing.T) {
	m, _ := connecting().Update(connectedMsg{seq: 1, client: &stubClient{}, host: "nas.lan", port: 22, user: "ana", addr: "nas.lan:22", protocol: client.SFTP})

	if got := m.(App).connServer; !got.SameServer(nas) {
		t.Errorf("connServer = %+v, want nas.lan as ana over SFTP", got)
	}
}

// quitting is a connected app with two unfinished uploads, whose quit dialog
// is about to be confirmed, and a pending file in a temp dir.
func quitting(t *testing.T) (App, string) {
	t.Helper()
	a, _, m := withHeldUpload(t)
	m.Enqueue([]transfer.Job{{File: model.FileInfo{Name: "second.bin"}, LocalPath: t.TempDir(), RemotePath: "/", Direction: transfer.Upload}})
	path := filepath.Join(t.TempDir(), "pending.toml")
	a = roomy(a).WithPendingPath(path)
	a.connServer = nas
	return a, path
}

func pendingNames(jobs []config.PendingJob) []string {
	var out []string
	for _, j := range jobs {
		out = append(out, j.Name)
	}
	return out
}

func TestConfirmingTheQuitRecordsTheUnfinishedJobs(t *testing.T) {
	a, path := quitting(t)

	a, cmd := pressAll(a, keyMsg("q"), enterKey)
	cmd() // the stop cancels both jobs; the record must already be written

	got, err := config.LoadPending(path)
	if err != nil || !reflect.DeepEqual(pendingNames(got), []string{"big.bin", "second.bin"}) {
		t.Fatalf("recorded %v, %v; want big.bin and second.bin", pendingNames(got), err)
	}
	if got[0].Host != "nas.lan" || got[0].User != "ana" || got[0].Direction != "upload" || got[0].RemoteDir != "/" {
		t.Errorf("first entry = %+v", got[0])
	}
}

func TestQuittingWithNothingPendingWritesNoFile(t *testing.T) {
	a := connectedTo(&stubClient{}, transfer.NewManager(&stubClient{}, func() *tea.Program { return nil }, 5))
	path := filepath.Join(t.TempDir(), "pending.toml")
	a = roomy(a).WithPendingPath(path)
	a.quit = &quitDialog{}

	pressAll(a, enterKey)

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a file was written with nothing pending: %v", err)
	}
}

func TestRecordingKeepsWhatWasAlreadyInTheFile(t *testing.T) {
	a, path := quitting(t)
	other := config.PendingJob{Host: "other.lan", User: "bob", Port: 21, Protocol: "ftp", Direction: "download", Name: "old.bin"}
	config.SavePending(path, []config.PendingJob{other})

	_, cmd := pressAll(a, keyMsg("q"), enterKey)
	cmd()

	got, _ := config.LoadPending(path)
	if !reflect.DeepEqual(pendingNames(got), []string{"old.bin", "big.bin", "second.bin"}) || got[0] != other {
		t.Errorf("file holds %v, want the old entry first, then the two new ones", pendingNames(got))
	}
}

func TestAMalformedFileIsReplacedWhenRecording(t *testing.T) {
	a, path := quitting(t)
	os.WriteFile(path, []byte("[[job]\nhost = "), 0o600)

	a, cmd := pressAll(a, keyMsg("q"), enterKey)
	cmd()

	got, err := config.LoadPending(path)
	if err != nil || len(got) != 2 {
		t.Errorf("file = %v, %v; want the two new entries", pendingNames(got), err)
	}
	var said bool
	for _, e := range a.log.entries {
		if strings.HasPrefix(e.Message, "Ignoring pending transfers file: ") && e.Level == LogInfo {
			said = true
		}
	}
	if !said {
		t.Errorf("the Log never said the old file was ignored: %v", logLines(a))
	}
}

func TestCtrlCWhileStoppingDoesNotRecordTwice(t *testing.T) {
	a, path := quitting(t)
	a, _ = pressAll(a, keyMsg("q"), enterKey)

	pressAll(a, ctrlC)

	got, _ := config.LoadPending(path)
	if !reflect.DeepEqual(pendingNames(got), []string{"big.bin", "second.bin"}) {
		t.Errorf("file holds %v, want each job once", pendingNames(got))
	}
}

func TestASecondCtrlCWithTheQuitQuestionOpenStillRecords(t *testing.T) {
	a, path := quitting(t)

	a, cmd := pressAll(a, keyMsg("q"), ctrlC)

	if !quits(cmd) {
		t.Fatal("the second ctrl+c did not quit")
	}
	got, _ := config.LoadPending(path)
	if !reflect.DeepEqual(pendingNames(got), []string{"big.bin", "second.bin"}) {
		t.Errorf("file holds %v, want both unfinished jobs", pendingNames(got))
	}
}

func TestQuittingAfterTheStopDoesNotRecordAgain(t *testing.T) {
	a, path := quitting(t)
	a, cmd := pressAll(a, keyMsg("q"), enterKey)

	pressAll(a, cmd()) // quitReadyMsg: the stop is over and the app quits

	got, _ := config.LoadPending(path)
	if !reflect.DeepEqual(pendingNames(got), []string{"big.bin", "second.bin"}) {
		t.Errorf("file holds %v, want each job once", pendingNames(got))
	}
}

func TestRecordingTwiceDoesNotRepeatAnEntry(t *testing.T) {
	a, path := quitting(t)

	a = a.recordPending()
	a.pendingRecorded = false // a later session records the same unfinished jobs
	a.recordPending()

	got, _ := config.LoadPending(path)
	if !reflect.DeepEqual(pendingNames(got), []string{"big.bin", "second.bin"}) {
		t.Errorf("file holds %v, want each job once", pendingNames(got))
	}
}

func TestAJobRebuiltFromAPendingEntryAsksOnConflict(t *testing.T) {
	j, ok := jobFrom(config.PendingJob{Host: "nas.lan", User: "ana", Port: 22, Protocol: "SFTP", Direction: "download", LocalDir: "/tmp", RemoteDir: "/pub", Name: "report.pdf"})

	if !ok || j.OnExisting != transfer.Ask {
		t.Errorf("OnExisting = %v (ok %v), want Ask so an existing destination is asked about", j.OnExisting, ok)
	}
}
