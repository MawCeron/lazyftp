package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/transfer"
)

// asking is an app whose held upload asks about /srv/big.bin.
func asking(t *testing.T) (App, chan transfer.Reply) {
	t.Helper()
	a, _, m := withHeldUpload(t)
	a.width, a.height = 100, 30
	reply := make(chan transfer.Reply, 1)
	a, _ = pressAll(a, transfer.ConflictMsg{Job: m.Jobs()[0].ID, Path: "/srv/big.bin", Reply: reply})
	return a, reply
}

func replied(t *testing.T, reply chan transfer.Reply) (transfer.Reply, bool) {
	t.Helper()
	select {
	case r := <-reply:
		return r, true
	default:
		return transfer.Reply{}, false
	}
}

func TestAJobQuestionShowsOverThePanels(t *testing.T) {
	a, _ := asking(t)
	if v := a.render(); !strings.Contains(v, "File Exists") || !strings.Contains(v, "/srv/big.bin already exists") {
		t.Fatalf("the question is not shown:\n%s", v)
	}
}

func TestQuestionsFromTwoJobsAreAskedOneAtATime(t *testing.T) {
	a, first := asking(t)
	second := make(chan transfer.Reply, 1)
	a, _ = pressAll(a, transfer.ConflictMsg{Job: a.manager.Jobs()[0].ID, Path: "/srv/other.bin", Reply: second})
	if v := a.render(); strings.Contains(v, "other.bin") {
		t.Fatalf("the second question shows before the first is answered:\n%s", v)
	}

	a, _ = pressAll(a, keyMsg("o"))
	if r, ok := replied(t, first); !ok || r.Answer != transfer.AnswerOverwrite {
		t.Fatalf("first reply %+v, %v; want overwrite", r, ok)
	}
	if v := a.render(); !strings.Contains(v, "other.bin") {
		t.Fatalf("the second question did not follow:\n%s", v)
	}
	a, _ = pressAll(a, keyMsg("r"))
	if r, ok := replied(t, second); !ok || r.Answer != transfer.AnswerRename {
		t.Fatalf("second reply %+v, %v; want rename", r, ok)
	}
	if len(a.conflicts) != 0 {
		t.Fatalf("questions left: %+v", a.conflicts)
	}
}

func TestEscInAJobQuestionSkipsTheFile(t *testing.T) {
	a, reply := asking(t)
	pressAll(a, esc)
	if r, ok := replied(t, reply); !ok || r.Answer != transfer.AnswerSkip {
		t.Fatalf("reply %+v, %v; want skip", r, ok)
	}
}

func TestAMismatchCannotBeOverwritten(t *testing.T) {
	a, _, m := withHeldUpload(t)
	a.width, a.height = 100, 30
	reply := make(chan transfer.Reply, 1)
	a, _ = pressAll(a, transfer.ConflictMsg{Job: m.Jobs()[0].ID, Path: "/srv/big.bin", Dir: true, Mismatch: true, Reply: reply})
	if v := a.render(); !strings.Contains(v, "a folder by that name is in the way") {
		t.Errorf("the question does not say a folder is in the way:\n%s", v)
	}
	pressAll(a, keyMsg("o"))
	if r, ok := replied(t, reply); ok {
		t.Fatalf("o answered %+v", r)
	}
}

func TestKeysDoNotLeakPastAJobQuestion(t *testing.T) {
	a, reply := asking(t)
	focus := a.focus
	for _, k := range []tea.KeyPressMsg{keyMsg("q"), keyMsg("U"), tab} {
		var cmd tea.Cmd
		if a, cmd = pressAll(a, k); cmd != nil {
			t.Errorf("%q returned a command", k.String())
		}
	}
	if a.focus != focus || len(a.conflicts) != 1 {
		t.Fatalf("focus %v, %d questions: a key went past the question", a.focus, len(a.conflicts))
	}
	if r, ok := replied(t, reply); ok {
		t.Fatalf("a stray key answered %+v", r)
	}
}

func TestTheFooterShowsTheConflictKeys(t *testing.T) {
	a, _ := asking(t)
	var got []string
	for _, b := range (footerKeyMap{conflict: a.conflictKeys()}).ShortHelp() {
		got = append(got, b.Help().Key+" "+b.Help().Desc)
	}
	want := "o overwrite, s skip, r rename, esc skip, c cancel transfer"
	if strings.Join(got, ", ") != want {
		t.Fatalf("footer %q, want %q", strings.Join(got, ", "), want)
	}
}

func TestAJobQuestionShowsOverTheConnectionDialog(t *testing.T) {
	a, _ := asking(t)
	a.focus = focusConnectionBar
	if v := a.render(); !strings.Contains(v, "/srv/big.bin already exists") {
		t.Fatalf("the question is hidden behind the dialog:\n%s", v)
	}
}

func TestTheHelpScreenKeepsItsFooterOverAQuestion(t *testing.T) {
	a, _ := asking(t)
	a.helpOpen = true
	if keys := a.conflictKeys(); keys != nil {
		t.Fatalf("the footer offers %d answers under the help screen", len(keys))
	}
}

func TestCOpensTheCancelDialogOverAQuestion(t *testing.T) {
	a, _ := asking(t)
	a, _ = pressAll(a, keyMsg("c"))
	if a.cancelling == nil {
		t.Fatal("c did not open the cancel dialog")
	}
	if v := a.render(); !strings.Contains(v, "Cancel Transfer") {
		t.Fatalf("the cancel dialog is not over the question:\n%s", v)
	}
	if len(a.conflicts) != 1 {
		t.Fatalf("%d questions, want the question kept", len(a.conflicts))
	}
}

func TestCancellingTheJobRemovesItsQuestion(t *testing.T) {
	a, reply := asking(t)
	a, _ = pressAll(a, keyMsg("c"), enter, enter)
	waitUntilIdle(t, a.manager)
	a, _ = pressAll(a, tea.WindowSizeMsg{Width: 100, Height: 30})
	if len(a.conflicts) != 0 {
		t.Fatalf("the question of a cancelled job is still up: %+v", a.conflicts)
	}
	if r, ok := replied(t, reply); ok {
		t.Fatalf("the cancelled job got an answer %+v", r)
	}
}

func TestTheFooterOffersToCancelTheJob(t *testing.T) {
	a, _ := asking(t)
	for _, b := range a.conflictKeys() {
		if b.Help().Key == "c" {
			return
		}
	}
	t.Fatal("the footer does not offer c")
}

func inFolder(t *testing.T) (App, chan transfer.Reply) {
	t.Helper()
	a, _, m := withHeldUpload(t)
	a.width, a.height = 100, 30
	reply := make(chan transfer.Reply, 1)
	a, _ = pressAll(a, transfer.ConflictMsg{Job: m.Jobs()[0].ID, Path: "/srv/photos/a.jpg", InFolder: true, Reply: reply})
	return a, reply
}

func TestApplyToTheRestOfTheFolderIsSentWithTheAnswer(t *testing.T) {
	a, reply := inFolder(t)
	if v := a.render(); !strings.Contains(v, "[ ] apply to the rest of this folder") {
		t.Fatalf("the toggle is not shown:\n%s", v)
	}
	a, _ = pressAll(a, keyMsg("a"))
	if v := a.render(); !strings.Contains(v, "[x] apply to the rest of this folder") {
		t.Fatalf("a did not tick the toggle:\n%s", v)
	}
	pressAll(a, keyMsg("s"))
	if r, ok := replied(t, reply); !ok || r.Answer != transfer.AnswerSkip || !r.All {
		t.Fatalf("reply %+v, %v; want skip for the rest of the folder", r, ok)
	}
}

func TestTheToggleDoesNotCarryToTheNextQuestion(t *testing.T) {
	a, _ := inFolder(t)
	second := make(chan transfer.Reply, 1)
	a, _ = pressAll(a, transfer.ConflictMsg{Job: a.manager.Jobs()[0].ID, Path: "/srv/photos/b.jpg", InFolder: true, Reply: second})
	a, _ = pressAll(a, keyMsg("a"), keyMsg("o"), keyMsg("o"))
	if r, _ := replied(t, second); r.All {
		t.Fatal("the second answer was sent for the whole folder")
	}
}

func TestALooseFileOffersNoApplyToTheFolder(t *testing.T) {
	a, reply := asking(t)
	if v := a.render(); strings.Contains(v, "apply to") {
		t.Errorf("a loose file offers the toggle:\n%s", v)
	}
	a, _ = pressAll(a, keyMsg("a"), keyMsg("o"))
	if r, _ := replied(t, reply); r.All {
		t.Fatal("a loose file's answer was sent for a folder")
	}
}

func TestTheToggleDoesNotPassToAnotherJobsQuestion(t *testing.T) {
	a, _ := inFolder(t)
	first := a.manager.Jobs()[0].ID
	a.manager.Enqueue([]transfer.Job{{File: model.FileInfo{Name: "other.bin"}, LocalPath: t.TempDir(), RemotePath: "/", Direction: transfer.Upload}})
	second := make(chan transfer.Reply, 1)
	a, _ = pressAll(a, transfer.ConflictMsg{Job: a.manager.Jobs()[1].ID, Path: "/srv/docs/b.txt", InFolder: true, Reply: second}, keyMsg("a"))

	a.manager.Cancel(first)
	for slices.ContainsFunc(a.manager.Jobs(), func(j transfer.ActiveJob) bool { return j.ID == first }) {
		time.Sleep(time.Millisecond)
	}
	a, _ = pressAll(a, tea.WindowSizeMsg{Width: 100, Height: 30}, keyMsg("o"))
	if r, ok := replied(t, second); !ok || r.All {
		t.Fatalf("reply %+v, %v; want an overwrite for b.txt alone", r, ok)
	}
}

func TestLosingTheConnectionCancelsAJobThatAsks(t *testing.T) {
	a, _ := asking(t)
	m := a.manager
	a, _ = pressAll(a, sessionMsg{client: a.client, err: errors.New("connection refused")})
	if len(a.conflicts) != 0 {
		t.Fatalf("the question outlived the connection: %+v", a.conflicts)
	}
	waitUntilIdle(t, m)
}
