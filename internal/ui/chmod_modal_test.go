package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/MawCeron/lazyftp/internal/model"
)

func appWithRemote(t *testing.T, files ...model.FileInfo) App {
	t.Helper()
	a := connectedTo(&stubClient{}, nil)
	a.focus = focusRemote
	a.remote, _ = a.remote.WithFiles(files, "/srv")
	a.remote.canChmod = true
	return a
}

func pressApp(t *testing.T, a App, k tea.KeyPressMsg) (App, tea.Cmd) {
	t.Helper()
	m, cmd := a.Update(k)
	return m.(App), cmd
}

func TestEscClosesThePermissionsInputThroughTheApp(t *testing.T) {
	a := appWithRemote(t, model.FileInfo{Name: "a.sh", Mode: 0o640})
	a, _ = pressApp(t, a, tea.KeyPressMsg{Code: 'm', Text: "m"})
	if !a.remote.chmodding {
		t.Fatal("m did not open the input")
	}

	a, _ = pressApp(t, a, tea.KeyPressMsg{Code: tea.KeyEsc})

	if a.remote.chmodding {
		t.Error("Esc did not close the permissions input")
	}
}

func TestTabAndQDoNotLeaveThePermissionsInput(t *testing.T) {
	a := appWithRemote(t, model.FileInfo{Name: "a.sh", Mode: 0o640})
	a, _ = pressApp(t, a, tea.KeyPressMsg{Code: 'm', Text: "m"})

	a, _ = pressApp(t, a, tea.KeyPressMsg{Code: tea.KeyTab})
	if a.focus != focusRemote || !a.remote.chmodding {
		t.Errorf("Tab left the input: focus %v, chmodding %v", a.focus, a.remote.chmodding)
	}
	a, _ = pressApp(t, a, tea.KeyPressMsg{Code: 'q', Text: "q"})
	if a.quit != nil {
		t.Error("q opened the quit prompt while typing a mode")
	}
}

func TestTheFooterShowsTheKeysOfThePermissionsInput(t *testing.T) {
	a := appWithRemote(t, model.FileInfo{Name: "a.sh", Mode: 0o640})
	a, _ = pressApp(t, a, tea.KeyPressMsg{Code: 'm', Text: "m"})

	if got := (footerKeyMap{focus: focusRemote, chmodding: true}).ShortHelp(); len(got) != 2 || got[0].Help().Desc != "apply" {
		t.Errorf("footer = %v, want apply and cancel", got)
	}
	if !a.remote.chmodding {
		t.Fatal("the input is not open")
	}
}
