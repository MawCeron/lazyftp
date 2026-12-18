package transfer

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/shared"
)

func isConflict(msg tea.Msg) bool { _, ok := msg.(ConflictMsg); return ok }

// askedAbout waits for the job's question.
func askedAbout(t *testing.T, msgs <-chan tea.Msg) ConflictMsg {
	t.Helper()
	return waitFor(t, msgs, isConflict).(ConflictMsg)
}

func TestAskPausesTheJobUntilAnswered(t *testing.T) {
	m, job, msgs := existingDownload(t)
	done := make(chan struct{})
	go func() { m.run(job); close(done) }()

	q := askedAbout(t, msgs)
	if q.Path != filepath.Join(job.LocalPath, "report.pdf") || q.Dir || q.Mismatch {
		t.Errorf("asked %+v", q)
	}
	if got := contents(t, q.Path); got != "old" {
		t.Fatalf("report.pdf reads %q before the answer", got)
	}
	q.Reply <- Reply{Answer: AnswerOverwrite}
	<-done
	if got := contents(t, q.Path); got != "new" {
		t.Errorf("report.pdf reads %q after overwrite", got)
	}
}

func TestSkipAnswerLeavesTheFile(t *testing.T) {
	m, job, msgs := existingDownload(t)
	done := make(chan struct{})
	go func() { m.run(job); close(done) }()

	q := askedAbout(t, msgs)
	q.Reply <- Reply{Answer: AnswerSkip}
	<-done
	if got := contents(t, q.Path); got != "old" {
		t.Errorf("report.pdf reads %q, want it untouched", got)
	}
	waitFor(t, msgs, isLog("Skipped (exists): "+q.Path))
}

func TestRenameAnswerWritesUnderAFreeName(t *testing.T) {
	m, job, msgs := existingDownload(t)
	os.WriteFile(filepath.Join(job.LocalPath, "report.pdf.1"), []byte("older"), 0o644)
	done := make(chan struct{})
	go func() { m.run(job); close(done) }()

	askedAbout(t, msgs).Reply <- Reply{Answer: AnswerRename}
	<-done
	if got := contents(t, filepath.Join(job.LocalPath, "report.pdf.2")); got != "new" {
		t.Errorf("report.pdf.2 reads %q", got)
	}
	waitFor(t, msgs, isLog("Renamed to report.pdf.2: report.pdf"))
}

func TestCancellingAWaitingJobWritesNothing(t *testing.T) {
	m, job, msgs := existingDownload(t)
	id := enqueue(m, []Job{job})[0]

	askedAbout(t, msgs)
	m.Cancel(id)
	waitFor(t, msgs, isCancelled)
	waitForIdle(t, m)
	if got := contents(t, filepath.Join(job.LocalPath, "report.pdf")); got != "old" {
		t.Errorf("report.pdf reads %q, want it untouched", got)
	}
}

func TestAFileInTheWayOfAFolderIsNeverOverwritten(t *testing.T) {
	local := t.TempDir()
	os.Mkdir(filepath.Join(local, "report.pdf"), 0o755)
	p, msgs := startRecordingProgram(t)
	m := NewManager(&writingClient{}, func() *tea.Program { return p }, 5)
	done := make(chan struct{})
	go func() {
		m.run(Job{File: model.FileInfo{Name: "report.pdf"}, LocalPath: local, RemotePath: "/pub", Direction: Download, OnExisting: Overwrite})
		close(done)
	}()

	q := askedAbout(t, msgs)
	if !q.Dir || !q.Mismatch {
		t.Errorf("asked %+v, want a folder in the way", q)
	}
	q.Reply <- Reply{Answer: AnswerOverwrite}
	<-done
	if info, err := os.Stat(filepath.Join(local, "report.pdf")); err != nil || !info.IsDir() {
		t.Errorf("the folder report.pdf was replaced: %v", err)
	}
}

func TestAFolderInTheWayOfAFileCanBeRenamed(t *testing.T) {
	local := t.TempDir()
	os.WriteFile(filepath.Join(local, "photos"), []byte("old"), 0o644)
	down := &writingClient{dirClient: dirClient{tree: map[string][]model.FileInfo{"/pub/photos": {{Name: "a.jpg"}}}}}
	p, msgs := startRecordingProgram(t)
	m := NewManager(down, func() *tea.Program { return p }, 5)
	done := make(chan struct{})
	go func() {
		m.runDirDownload(Job{File: model.FileInfo{Name: "photos", Type: model.FileTypeDir}, LocalPath: local, RemotePath: "/pub", Direction: Download})
		close(done)
	}()

	q := askedAbout(t, msgs)
	if q.Dir || !q.Mismatch {
		t.Errorf("asked %+v, want a file in the way", q)
	}
	q.Reply <- Reply{Answer: AnswerRename}
	<-done
	if got := contents(t, filepath.Join(local, "photos.1", "a.jpg")); got != "new" {
		t.Errorf("photos.1/a.jpg reads %q", got)
	}
}

func TestOtherJobsRunWhileOneWaits(t *testing.T) {
	m, job, msgs := existingDownload(t)
	other := job
	other.File.Name = "free.pdf"
	ids := enqueue(m, []Job{job, other})
	t.Cleanup(func() { m.Cancel(ids[0]); waitForIdle(t, m) })

	// The question and the other file's end come in either order.
	var asked, finished bool
	waitFor(t, msgs, func(msg tea.Msg) bool {
		switch v := msg.(type) {
		case ConflictMsg:
			asked = true
		case shared.TransferDoneMsg:
			finished = finished || v.Filename == "free.pdf"
		}
		return asked && finished
	})
}

// threeExisting is a download of photos/ onto a local photos/ that already
// holds all three of its files.
func threeExisting(t *testing.T) (*Manager, Job, <-chan tea.Msg) {
	t.Helper()
	local := t.TempDir()
	os.Mkdir(filepath.Join(local, "photos"), 0o755)
	var remote []model.FileInfo
	for _, name := range []string{"a.jpg", "b.jpg", "c.jpg"} {
		os.WriteFile(filepath.Join(local, "photos", name), []byte("old"), 0o644)
		remote = append(remote, model.FileInfo{Name: name})
	}
	down := &writingClient{dirClient: dirClient{tree: map[string][]model.FileInfo{"/pub/photos": remote}}}
	p, msgs := startRecordingProgram(t)
	m := NewManager(down, func() *tea.Program { return p }, 5)
	return m, Job{File: model.FileInfo{Name: "photos", Type: model.FileTypeDir}, LocalPath: local, RemotePath: "/pub", Direction: Download}, msgs
}

func TestApplyToAllAnswersTheRestOfTheFolder(t *testing.T) {
	m, job, msgs := threeExisting(t)
	done := make(chan struct{})
	go func() { m.runDirDownload(job); close(done) }()

	q := askedAbout(t, msgs)
	if !q.InFolder {
		t.Errorf("asked %+v, want it marked as inside a folder", q)
	}
	q.Reply <- Reply{Answer: AnswerOverwrite, All: true}
	<-done
	for _, name := range []string{"a.jpg", "b.jpg", "c.jpg"} {
		if got := contents(t, filepath.Join(job.LocalPath, "photos", name)); got != "new" {
			t.Errorf("%s reads %q, want it overwritten", name, got)
		}
	}
	for len(msgs) > 0 {
		if isConflict(<-msgs) {
			t.Fatal("asked again after apply-to-all")
		}
	}
}

func TestRenameIsAskedAgainForTheNextFile(t *testing.T) {
	m, job, msgs := threeExisting(t)
	done := make(chan struct{})
	go func() { m.runDirDownload(job); close(done) }()

	askedAbout(t, msgs).Reply <- Reply{Answer: AnswerRename, All: true}
	askedAbout(t, msgs).Reply <- Reply{Answer: AnswerSkip, All: true}
	<-done
}

func TestASingleFileIsNotAskedAboutAFolder(t *testing.T) {
	m, job, msgs := existingDownload(t)
	done := make(chan struct{})
	go func() { m.run(job); close(done) }()

	q := askedAbout(t, msgs)
	if q.InFolder {
		t.Errorf("asked %+v, want no folder", q)
	}
	q.Reply <- Reply{Answer: AnswerSkip}
	<-done
}

func TestARenamedFileIsNotOverwrittenByTheNextOne(t *testing.T) {
	local := t.TempDir()
	os.Mkdir(filepath.Join(local, "photos"), 0o755)
	os.WriteFile(filepath.Join(local, "photos", "a.jpg"), []byte("old"), 0o644)
	remote := []model.FileInfo{{Name: "a.jpg"}, {Name: "a.jpg.1"}}
	down := &writingClient{dirClient: dirClient{tree: map[string][]model.FileInfo{"/pub/photos": remote}}}
	p, msgs := startRecordingProgram(t)
	m := NewManager(down, func() *tea.Program { return p }, 5)
	job := Job{File: model.FileInfo{Name: "photos", Type: model.FileTypeDir}, LocalPath: local, RemotePath: "/pub", Direction: Download}
	done := make(chan struct{})
	go func() { m.runDirDownload(job); close(done) }()

	askedAbout(t, msgs).Reply <- Reply{Answer: AnswerRename}
	q := askedAbout(t, msgs)
	if q.Path != filepath.Join(local, "photos", "a.jpg.1") {
		t.Fatalf("asked about %s, want a.jpg.1", q.Path)
	}
	q.Reply <- Reply{Answer: AnswerSkip}
	<-done
}
