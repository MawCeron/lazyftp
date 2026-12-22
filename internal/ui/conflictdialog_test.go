package ui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/transfer"
)

func uploads(names ...string) []transfer.Job {
	jobs := make([]transfer.Job, len(names))
	for i, n := range names {
		jobs[i] = transfer.Job{File: model.FileInfo{Name: n}, LocalPath: "/home/ana", RemotePath: "/srv", Direction: transfer.Upload}
	}
	return jobs
}

func files(names ...string) []model.FileInfo {
	fs := make([]model.FileInfo, len(names))
	for i, n := range names {
		fs[i] = model.FileInfo{Name: n}
	}
	return fs
}

func answer(t *testing.T, d conflictDialog, keys ...string) (conflictDialog, conflictOutcome) {
	t.Helper()
	outcome := conflictStays
	for _, k := range keys {
		msg := keyMsg(k)
		if k == "esc" {
			msg = esc
		}
		d, outcome = d.Update(msg)
	}
	return d, outcome
}

// withConflict is an app whose remote panel already holds report.pdf, with
// uploads held until the test ends.
func withConflict(t *testing.T, remote ...model.FileInfo) (App, *transfer.Manager) {
	t.Helper()
	c := &heldClient{release: make(chan struct{})}
	p := headlessProgram(t)
	m := transfer.NewManager(c, func() *tea.Program { return p }, 5)
	t.Cleanup(func() { close(c.release); waitUntilIdle(t, m) })
	a := connectedTo(c, m)
	a.local.path = t.TempDir()
	a.remote, _ = a.remote.WithFiles(remote, "/srv")
	return a, m
}

func TestNothingIsEnqueuedWhileTheQuestionIsOpen(t *testing.T) {
	a, m := withConflict(t, model.FileInfo{Name: "report.pdf"})
	a, _ = a.handleTransfer(TransferMsg{SourcePanel: "Local", Files: files("notes.txt", "report.pdf")})
	if a.enqueueing == nil {
		t.Fatal("no question about report.pdf")
	}
	if jobs := m.Jobs(); len(jobs) != 0 {
		t.Fatalf("enqueued before the answer: %+v", jobs)
	}

	a, _ = pressAll(a, keyMsg("o"))
	if a.enqueueing != nil {
		t.Fatal("the question stayed open after the answer")
	}
	if jobs := m.Jobs(); len(jobs) != 2 || jobs[0].Name != "notes.txt" || jobs[1].Name != "report.pdf" {
		t.Fatalf("enqueued %+v, want both files in their order", jobs)
	}
}

func TestEscAbandonsTheWholeBatch(t *testing.T) {
	a, m := withConflict(t, model.FileInfo{Name: "report.pdf"})
	a, _ = a.handleTransfer(TransferMsg{SourcePanel: "Local", Files: files("notes.txt", "report.pdf")})
	a, _ = pressAll(a, esc)
	if a.enqueueing != nil {
		t.Fatal("Esc did not close the question")
	}
	if jobs := m.Jobs(); len(jobs) != 0 {
		t.Fatalf("enqueued %+v after Esc", jobs)
	}
	if l := lastLog(a); l != "Transfer abandoned: nothing was enqueued" {
		t.Errorf("log %q", l)
	}
}

func TestASkippedFileIsLeftOutOfTheBatch(t *testing.T) {
	a, m := withConflict(t, model.FileInfo{Name: "report.pdf"})
	a, _ = a.handleTransfer(TransferMsg{SourcePanel: "Local", Files: files("notes.txt", "report.pdf")})
	a, _ = pressAll(a, keyMsg("s"))
	if jobs := m.Jobs(); len(jobs) != 1 || jobs[0].Name != "notes.txt" {
		t.Fatalf("enqueued %+v, want only notes.txt", jobs)
	}
	if !strings.Contains(logged(a), "Skipped (exists): /srv/report.pdf") {
		t.Errorf("the skip is not logged:\n%s", logged(a))
	}
}

func TestARenameIsLogged(t *testing.T) {
	a, _ := withConflict(t, model.FileInfo{Name: "report.pdf"})
	a, _ = a.handleTransfer(TransferMsg{SourcePanel: "Local", Files: files("report.pdf")})
	a, _ = pressAll(a, keyMsg("r"))
	if !strings.Contains(logged(a), "Renamed to report.pdf.1: report.pdf") {
		t.Errorf("the rename is not logged:\n%s", logged(a))
	}
}

func TestAHiddenFileAtTheDestinationCountsAsACollision(t *testing.T) {
	a, _ := withConflict(t, model.FileInfo{Name: ".bashrc", IsHidden: true})
	a, _ = a.handleTransfer(TransferMsg{SourcePanel: "Local", Files: files(".bashrc")})
	if a.enqueueing == nil {
		t.Fatal("a hidden file at the destination was not asked about")
	}
}

func TestTheAnswersSetEachJobsPolicy(t *testing.T) {
	d, ok := newConflictDialog(uploads("a.txt", "b.txt", "c.txt", "new.txt"), files("a.txt", "b.txt", "c.txt"))
	if !ok {
		t.Fatal("no collision found")
	}
	d, outcome := answer(t, d, "o", "s", "r")
	if outcome != conflictDone {
		t.Fatalf("outcome %v after answering every collision", outcome)
	}
	jobs := d.jobs()
	if len(jobs) != 3 {
		t.Fatalf("%d jobs, want b.txt dropped", len(jobs))
	}
	if j := jobs[0]; j.File.Name != "a.txt" || j.OnExisting != transfer.Overwrite {
		t.Errorf("a.txt: %+v, want Overwrite", j)
	}
	if j := jobs[1]; j.File.Name != "c.txt" || j.DestName != "c.txt.1" {
		t.Errorf("c.txt: %+v, want renamed to c.txt.1", j)
	}
	if j := jobs[2]; j.File.Name != "new.txt" || j.OnExisting != transfer.Ask {
		t.Errorf("new.txt: %+v, want left to ask", j)
	}
	if s := d.skipped(); len(s) != 1 || s[0].File.Name != "b.txt" {
		t.Errorf("skipped %+v, want b.txt", s)
	}
}

func TestNothingCollidingOpensNoQuestion(t *testing.T) {
	if _, ok := newConflictDialog(uploads("new.txt"), files("old.txt")); ok {
		t.Fatal("a question with nothing colliding")
	}
}

func TestTwoRenamesInABatchDoNotPickTheSameName(t *testing.T) {
	// report.pdf.1 is free at the destination but is itself part of the batch.
	d, _ := newConflictDialog(uploads("report.pdf", "report.pdf.1"), files("report.pdf", "report.pdf.1"))
	d, _ = answer(t, d, "r", "r")
	jobs := d.jobs()
	if jobs[0].DestName != "report.pdf.2" || jobs[1].DestName != "report.pdf.1.1" {
		t.Fatalf("renamed to %q and %q", jobs[0].DestName, jobs[1].DestName)
	}

	d, _ = newConflictDialog(uploads("a", "a.1"), files("a"))
	d, _ = answer(t, d, "r")
	if got := d.jobs()[0].DestName; got != "a.2" {
		t.Fatalf("renamed to %q, but a.1 arrives in the same batch", got)
	}
}

func TestTheConflictDialogNamesTheFile(t *testing.T) {
	d, _ := newConflictDialog(uploads("report.pdf"), files("report.pdf"))
	v := d.View(80)
	if !strings.Contains(v, "File Exists") || !strings.Contains(v, "report.pdf already exists") {
		t.Errorf("the question does not name report.pdf:\n%s", v)
	}
}

func TestTheConflictDialogFitsTheMinimumTerminal(t *testing.T) {
	d, _ := newConflictDialog(uploads(strings.Repeat("a very long name ", 10), "b"), files(strings.Repeat("a very long name ", 10), "b"))
	v := d.View(minWidth)
	if h := lipgloss.Height(v); h > minHeight-2 {
		t.Fatalf("dialog is %d rows, the canvas has %d", h, minHeight-2)
	}
	if w := lipgloss.Width(v); w > minWidth {
		t.Fatalf("dialog is %d wide, the terminal has %d", w, minWidth)
	}
}

func TestApplyToAllSettlesTheRestOfTheBatch(t *testing.T) {
	d, _ := newConflictDialog(uploads("a", "b", "c", "d"), files("a", "b", "c", "d"))
	d, _ = answer(t, d, "o")
	if v := d.View(80); !strings.Contains(v, "[ ] apply to all 3") {
		t.Errorf("the toggle does not show the three left:\n%s", v)
	}
	d, outcome := answer(t, d, "a", "s")
	if outcome != conflictDone {
		t.Fatalf("outcome %v, want the rest settled by one answer", outcome)
	}
	if jobs := d.jobs(); len(jobs) != 1 || jobs[0].File.Name != "a" {
		t.Fatalf("enqueued %+v, want only a", jobs)
	}
}

func TestApplyToAllDoesNotRenameTheRest(t *testing.T) {
	d, _ := newConflictDialog(uploads("a", "b"), files("a", "b"))
	d, outcome := answer(t, d, "a", "r")
	if outcome != conflictStays {
		t.Fatalf("outcome %v, want b still asked about", outcome)
	}
}

func TestOneCollisionOffersNoApplyToAll(t *testing.T) {
	d, _ := newConflictDialog(uploads("a", "b"), files("a"))
	if v := d.View(80); strings.Contains(v, "apply to all") {
		t.Errorf("a single collision offers apply to all:\n%s", v)
	}
}

func dir(name string) model.FileInfo { return model.FileInfo{Name: name, Type: model.FileTypeDir} }

func TestAFolderOffersFileByFile(t *testing.T) {
	jobs := []transfer.Job{{File: dir("photos"), Direction: transfer.Upload}, {File: model.FileInfo{Name: "a.txt"}, Direction: transfer.Upload}}
	d, _ := newConflictDialog(jobs, []model.FileInfo{dir("photos"), {Name: "a.txt"}})
	if v := d.View(80); !strings.Contains(v, "Folder Exists") || !strings.Contains(v, "photos/ already exists") {
		t.Errorf("the question does not name the folder:\n%s", v)
	}
	d, _ = answer(t, d, "f")
	if got := d.jobs()[0].OnExisting; got != transfer.Ask {
		t.Fatalf("photos: %v, want asked file by file", got)
	}
	if _, outcome := answer(t, d, "f"); outcome != conflictStays {
		t.Fatalf("outcome %v: f answered a file", outcome)
	}
}

func TestAFolderSkipsWhatExistsInsideIt(t *testing.T) {
	jobs := []transfer.Job{{File: dir("photos"), Direction: transfer.Upload}}
	for k, want := range map[string]transfer.OnExisting{"s": transfer.Skip, "o": transfer.Overwrite} {
		d, _ := newConflictDialog(jobs, []model.FileInfo{dir("photos")})
		d, _ = answer(t, d, k)
		got := d.jobs()
		if len(got) != 1 || got[0].OnExisting != want {
			t.Errorf("%s: %+v, want the folder transferred with %v", k, got, want)
		}
	}
}

func TestAFileInTheWayOfAFolderOffersNoOverwrite(t *testing.T) {
	for name, c := range map[string]struct {
		job  model.FileInfo
		dest model.FileInfo
	}{
		"folder over a file": {dir("photos"), model.FileInfo{Name: "photos"}},
		"file over a folder": {model.FileInfo{Name: "photos"}, dir("photos")},
	} {
		jobs := []transfer.Job{{File: c.job, Direction: transfer.Upload}}
		d, _ := newConflictDialog(jobs, []model.FileInfo{c.dest})
		for _, k := range []string{"o", "f"} {
			if _, outcome := answer(t, d, k); outcome != conflictStays {
				t.Errorf("%s: %s was taken", name, k)
			}
		}
		for _, b := range d.keys() {
			if b.Help().Key == "o" || b.Help().Key == "f" {
				t.Errorf("%s: the footer offers %s", name, b.Help().Key)
			}
		}
		if v := d.View(80); !strings.Contains(v, "by that name is in the way") {
			t.Errorf("%s: the question does not say what is in the way:\n%s", name, v)
		}
		if s, _ := answer(t, d, "s"); len(s.jobs()) != 0 {
			t.Errorf("%s: skip kept %+v", name, s.jobs())
		}
	}
}

func TestLosingTheConnectionClosesTheQuestion(t *testing.T) {
	a, _ := withConflict(t, model.FileInfo{Name: "report.pdf"})
	a, _ = a.handleTransfer(TransferMsg{SourcePanel: "Local", Files: files("report.pdf")})
	a, _ = pressAll(a, sessionMsg{client: a.client, err: errors.New("connection refused")}, keyMsg("s"))
	if a.enqueueing != nil {
		t.Fatal("the question outlived the connection")
	}
}

// foldLower makes downloads compare names the way Windows and macOS do.
func foldLower(t *testing.T) {
	t.Helper()
	old := transfer.Fold
	transfer.Fold = strings.ToLower
	t.Cleanup(func() { transfer.Fold = old })
}

func downloads(names ...string) []transfer.Job {
	jobs := uploads(names...)
	for i := range jobs {
		jobs[i].Direction = transfer.Download
	}
	return jobs
}

func TestADownloadDifferingOnlyInCaseOpensTheDialog(t *testing.T) {
	foldLower(t)

	if _, ok := newConflictDialog(downloads("Report.pdf"), files("report.pdf")); !ok {
		t.Error("no question for Report.pdf over report.pdf")
	}
}

func TestAnUploadDifferingOnlyInCaseAsksNothing(t *testing.T) {
	foldLower(t)

	if _, ok := newConflictDialog(uploads("Report.pdf"), files("report.pdf")); ok {
		t.Error("asked about an upload: the server tells the names apart")
	}
}

func TestWithoutFoldingCaseStaysDistinct(t *testing.T) {
	old := transfer.Fold
	transfer.Fold = func(name string) string { return name }
	t.Cleanup(func() { transfer.Fold = old })

	if _, ok := newConflictDialog(downloads("Report.pdf"), files("report.pdf")); ok {
		t.Error("asked about names that differ in case on a case-sensitive system")
	}
}

func TestRenameAvoidsANameTakenUnderFolding(t *testing.T) {
	foldLower(t)
	d, _ := newConflictDialog(downloads("Report.pdf"), files("report.pdf", "report.pdf.1"))

	d, _ = answer(t, d, "r")

	if got := d.jobs()[0].DestName; got != "Report.pdf.2" {
		t.Errorf("renamed to %q, want Report.pdf.2", got)
	}
}

func TestTwoBatchNamesThatFoldEqualCollide(t *testing.T) {
	foldLower(t)

	d, ok := newConflictDialog(downloads("a.txt", "A.txt"), nil)

	if !ok || len(d.collide) != 1 || d.collide[0] != 1 {
		t.Errorf("collide = %v (open %v), want only the second entry", d.collide, ok)
	}
}
