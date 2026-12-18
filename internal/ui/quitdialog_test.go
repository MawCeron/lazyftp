package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/transfer"
)

var (
	enterKey = tea.KeyPressMsg{Code: tea.KeyEnter}
	escKey   = tea.KeyPressMsg{Code: tea.KeyEscape}
	ctrlC    = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
)

// roomy is a terminal big enough to show the quit dialog.
func roomy(a App) App {
	a.width, a.height = 100, 30
	return a
}

// quits runs cmd and reports whether it ended the program.
func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestQWithATransferRunningAsksInsteadOfQuitting(t *testing.T) {
	a, c, _ := withHeldUpload(t)

	a, cmd := pressAll(a, keyMsg("q"))

	if a.quit == nil || a.quit.n != 1 {
		t.Fatalf("quit dialog %+v, want one asking about 1 transfer", a.quit)
	}
	if quits(cmd) || c.disconnected {
		t.Fatal("q quit with a transfer running")
	}
}

func TestCtrlCWithATransferRunningAsks(t *testing.T) {
	a, c, _ := withHeldUpload(t)

	a, cmd := pressAll(a, ctrlC)

	if a.quit == nil {
		t.Fatal("ctrl+c did not ask")
	}
	if quits(cmd) || c.disconnected {
		t.Fatal("ctrl+c quit with a transfer running")
	}
}

func TestQWithNothingRunningStillQuits(t *testing.T) {
	for name, m := range map[string]*transfer.Manager{
		"no manager":          nil,
		"a manager with none": transfer.NewManager(&stubClient{}, func() *tea.Program { return nil }, 5),
	} {
		stub := &stubClient{}
		a := connectedTo(stub, m)
		a.focus = focusLocal

		_, cmd := pressAll(a, keyMsg("q"))

		if !quits(cmd) || !stub.disconnected {
			t.Errorf("%s: q did not quit and disconnect", name)
		}
	}
}

func TestTheQuitDialogCountsAndPluralises(t *testing.T) {
	one := quitDialog{n: 1}.View(80)
	for _, want := range []string{"1 transfer is running or queued.", "Quitting cancels it and deletes its partial file.", "Enter quit   Esc stay"} {
		if !strings.Contains(one, want) {
			t.Errorf("the dialog for one transfer lacks %q:\n%s", want, one)
		}
	}
	three := quitDialog{n: 3}.View(80)
	for _, want := range []string{"3 transfers are running or queued.", "Quitting cancels them and deletes their partial files."} {
		if !strings.Contains(three, want) {
			t.Errorf("the dialog for three transfers lacks %q:\n%s", want, three)
		}
	}
	if got := (quitDialog{n: 1, stopping: true}).View(80); !strings.Contains(got, "Stopping 1 transfer...   (Ctrl+C quits now)") {
		t.Errorf("the stopping dialog reads:\n%s", got)
	}
	if got := (quitDialog{n: 2, stopping: true}).View(80); !strings.Contains(got, "Stopping 2 transfers...   (Ctrl+C quits now)") {
		t.Errorf("the stopping dialog reads:\n%s", got)
	}
}

func TestEscKeepsTheTransferRunning(t *testing.T) {
	a, _, m := withHeldUpload(t)

	a, cmd := pressAll(a, keyMsg("q"), escKey)

	if a.quit != nil || quits(cmd) {
		t.Fatalf("Esc left the dialog %+v or quit", a.quit)
	}
	if m.Active() != 1 {
		t.Fatalf("%d transfers active, want the one still running", m.Active())
	}
}

func TestEnterCancelsTheTransferAndQuitsOnceItIsGone(t *testing.T) {
	a, c, m := withHeldUpload(t)
	a = roomy(a)

	a, cmd := pressAll(a, keyMsg("q"), enterKey)

	if a.quit == nil || !a.quit.stopping || cmd == nil {
		t.Fatalf("Enter did not start stopping: %+v", a.quit)
	}
	if c.disconnected {
		t.Fatal("the connection closed before the transfers cleaned up")
	}
	msg := cmd()
	if m.Active() != 0 {
		t.Fatalf("%d transfers still active after the stop", m.Active())
	}
	ready, ok := msg.(quitReadyMsg)
	if !ok || len(ready.leftover) != 0 {
		t.Fatalf("stop returned %#v, want a quitReadyMsg with nothing left", msg)
	}

	_, cmd = pressAll(a, msg)
	if !quits(cmd) || !c.disconnected {
		t.Fatal("the app did not disconnect and quit once the stop was over")
	}
}

func TestEnterWhileStoppingDoesNothing(t *testing.T) {
	a, _, _ := withHeldUpload(t)
	a = roomy(a)
	a, _ = pressAll(a, keyMsg("q"), enterKey)

	_, cmd := pressAll(a, enterKey)

	if cmd != nil {
		t.Fatal("a second Enter started another stop")
	}
}

func TestConfirmingAfterTheTransfersEndedStillQuits(t *testing.T) {
	a, c, m := withHeldUpload(t)
	a = roomy(a)
	a, _ = pressAll(a, keyMsg("q"))
	close(c.release)
	waitUntilIdle(t, m)

	a, cmd := pressAll(a, enterKey)
	ready, ok := cmd().(quitReadyMsg)
	if !ok || len(ready.leftover) != 0 {
		t.Fatalf("stop returned %#v", ready)
	}
	_, cmd = pressAll(a, ready)
	if !quits(cmd) || !c.disconnected {
		t.Fatal("the app did not quit")
	}
}

func TestTheFooterOffersQuitAndStayWhileTheDialogIsOpen(t *testing.T) {
	keys := footerKeyMap{quitting: true}.ShortHelp()
	if len(keys) != 2 || keys[0].Help().Key != "enter" || keys[1].Help().Key != "esc" {
		t.Fatalf("footer keys %v", keys)
	}
}

// stuckClient never returns from an upload until release is closed, whatever
// its context says.
type stuckClient struct {
	stubClient
	release chan struct{}
}

func (c *stuckClient) Upload(context.Context, string, string, func(int64)) error {
	<-c.release
	return nil
}

// withStuckUpload is a connected app with an upload of big.bin that cannot be
// cancelled, and waits until the manager has listed its part.
func withStuckUpload(t *testing.T) (App, *stuckClient, *transfer.Manager) {
	t.Helper()
	c := &stuckClient{release: make(chan struct{})}
	p := headlessProgram(t)
	m := transfer.NewManager(c, func() *tea.Program { return p }, 5)
	m.Enqueue([]transfer.Job{{File: model.FileInfo{Name: "big.bin"}, LocalPath: t.TempDir(), RemotePath: "/", Direction: transfer.Upload}})
	t.Cleanup(func() { close(c.release); waitUntilIdle(t, m) })
	deadline := time.Now().Add(5 * time.Second)
	for len(m.Leftovers()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the transfer never started")
		}
		time.Sleep(time.Millisecond)
	}
	a := connectedTo(c, m)
	a.focus = focusLocal
	return a, c, m
}

func TestCtrlCWithTheDialogOpenQuitsAtOnce(t *testing.T) {
	a, c, _ := withHeldUpload(t)

	_, cmd := pressAll(a, keyMsg("q"), ctrlC)

	if !quits(cmd) || !c.disconnected {
		t.Fatal("the second ctrl+c did not quit")
	}
}

func TestCtrlCWhileStoppingQuitsAtOnce(t *testing.T) {
	a, c, _ := withStuckUpload(t)
	a = roomy(a)
	a, _ = pressAll(a, keyMsg("q"), enterKey)

	a, cmd := pressAll(a, ctrlC)

	if !quits(cmd) || !c.disconnected {
		t.Fatal("ctrl+c while stopping did not quit")
	}
	if want := "/.big.bin.part (on the server)"; len(a.leftover) != 1 || a.leftover[0] != want {
		t.Fatalf("leftover %q, want [%q]", a.leftover, want)
	}
}

func TestTheLeftoversReachTheFinalModel(t *testing.T) {
	a := NewApp(nil, false, nil, "dev", false)

	model, _ := a.Update(quitReadyMsg{leftover: []string{"/pub/.x.part (on the server)"}})

	if got := model.(App).Leftovers(); len(got) != 1 || got[0] != "/pub/.x.part (on the server)" {
		t.Fatalf("Leftovers = %q", got)
	}
}

func TestTheQuitDialogShowsOverTheFileInfoBox(t *testing.T) {
	a, _, _ := withHeldUpload(t)
	a.width, a.height = 100, 30
	a.fileInfoOpen, a.fileInfoFile = true, model.FileInfo{Name: "big.bin", Size: 5}

	a, _ = pressAll(a, ctrlC)

	if view := a.render(); !strings.Contains(view, "Quitting cancels it and deletes its partial file.") {
		t.Fatalf("the quit question is not on screen:\n%s", view)
	}
}

type nothingMsg struct{}

func TestTheQuitDialogFollowsTheCountOfTransfers(t *testing.T) {
	a, c, m := withHeldUpload(t)
	ids, _ := m.Enqueue([]transfer.Job{{File: model.FileInfo{Name: "other.bin"}, LocalPath: t.TempDir(), RemotePath: "/", Direction: transfer.Upload}})
	a, _ = pressAll(a, keyMsg("q"))
	if a.quit.n != 2 {
		t.Fatalf("the dialog counts %d, want 2", a.quit.n)
	}

	m.Cancel(ids[0])
	for deadline := time.Now().Add(5 * time.Second); m.Active() != 1 && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	a, _ = pressAll(a, nothingMsg{})
	if a.quit.n != 1 {
		t.Fatalf("after one ended the dialog counts %d, want 1", a.quit.n)
	}

	close(c.release)
	waitUntilIdle(t, m)
	a, _ = pressAll(a, nothingMsg{})
	if view := a.quit.View(80); !strings.Contains(view, "No transfers are running.") || !strings.Contains(view, "Enter quit   Esc stay") {
		t.Fatalf("with nothing left the dialog reads:\n%s", view)
	}
}

func TestLosingTheConnectionClosesTheQuitDialog(t *testing.T) {
	a, _, _ := withHeldUpload(t)
	a, _ = pressAll(a, keyMsg("q"))

	a = a.closeConnection()
	a, _ = pressAll(a, nothingMsg{})

	if a.quit != nil {
		t.Fatal("the dialog still asks about transfers of a connection that is gone")
	}
}

func TestTheQuitDialogStaysWhileStoppingWhenTheConnectionIsLost(t *testing.T) {
	a, _, _ := withStuckUpload(t)
	a = roomy(a)
	a, _ = pressAll(a, keyMsg("q"), enterKey)

	a = a.closeConnection()
	a, _ = pressAll(a, nothingMsg{})

	if a.quit == nil || !a.quit.stopping {
		t.Fatal("the stop in progress lost its dialog")
	}
}

func TestEnterDoesNothingWhenTheTerminalIsTooSmallToShowTheQuestion(t *testing.T) {
	a, _, _ := withHeldUpload(t)
	a.width, a.height = 10, 4
	a, _ = pressAll(a, keyMsg("q"))

	a, cmd := pressAll(a, enterKey)

	if cmd != nil || a.quit == nil || a.quit.stopping {
		t.Fatalf("Enter acted on a question nobody can read: %+v", a.quit)
	}
}
