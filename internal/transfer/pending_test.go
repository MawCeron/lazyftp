package transfer

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/MawCeron/lazyftp/internal/model"
)

func TestPendingListsQueuedAndRunningJobs(t *testing.T) {
	p, _ := startRecordingProgram(t)
	m := NewManager(&ctxClient{}, func() *tea.Program { return p }, 1)

	enqueue(m, []Job{
		{File: model.FileInfo{Name: "a.bin", Size: 5}, LocalPath: "/home/ana", RemotePath: "/srv", Direction: Upload},
		{File: model.FileInfo{Name: "b.bin", Size: 7}, LocalPath: "/tmp", RemotePath: "/pub", Direction: Download, DestName: "b.1.bin"},
	})

	got := m.Pending()

	if len(got) != 2 {
		t.Fatalf("Pending = %+v, want both jobs", got)
	}
	a, b := got[0], got[1]
	if a.File.Name != "a.bin" || a.File.Size != 5 || a.LocalPath != "/home/ana" || a.RemotePath != "/srv" || a.Direction != Upload {
		t.Errorf("first = %+v", a)
	}
	if b.File.Name != "b.bin" || b.LocalPath != "/tmp" || b.RemotePath != "/pub" || b.Direction != Download || b.DestName != "b.1.bin" {
		t.Errorf("second = %+v", b)
	}
	m.Stop(time.Second)
}

func TestPendingDropsAJobThatEnded(t *testing.T) {
	p, _ := startRecordingProgram(t)
	m := NewManager(&ctxClient{}, func() *tea.Program { return p }, 1)
	ids := enqueue(m, uploads("first.bin", "second.bin"))

	m.Cancel(ids[1])
	if got := m.Pending(); len(got) != 1 || got[0].File.Name != "first.bin" {
		t.Errorf("after cancelling the queued job Pending = %+v, want only first.bin", got)
	}
	m.Cancel(ids[0])
	waitForIdle(t, m)

	if got := m.Pending(); len(got) != 0 {
		t.Errorf("after both ended Pending = %+v, want nothing", got)
	}
}

func TestPendingListsAFolderOnce(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	c := &ctxClient{dirClient: dirClient{tree: map[string][]model.FileInfo{
		"/pub/photos": {{Name: "a.jpg"}, {Name: "b.jpg"}, {Name: "c.jpg"}},
	}}}
	m := NewManager(c, func() *tea.Program { return p }, 5)

	enqueue(m, []Job{{
		File:       model.FileInfo{Name: "photos", Type: model.FileTypeDir},
		LocalPath:  t.TempDir(),
		RemotePath: "/pub",
		Direction:  Download,
	}})
	waitFor(t, msgs, isStart)

	if got := m.Pending(); len(got) != 1 || got[0].File.Name != "photos" || !got[0].File.IsDir() {
		t.Errorf("Pending = %+v, want the folder as one job", got)
	}
	m.Stop(time.Second)
}

func TestPendingOfAManagerWithNoJobsIsEmpty(t *testing.T) {
	m := NewManager(&ctxClient{}, func() *tea.Program { return nil }, 1)

	if got := m.Pending(); len(got) != 0 {
		t.Errorf("Pending = %+v, want nothing", got)
	}
}
