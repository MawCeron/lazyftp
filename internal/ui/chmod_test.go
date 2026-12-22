package ui

import (
	"io/fs"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/MawCeron/lazyftp/internal/client"
	"github.com/MawCeron/lazyftp/internal/model"
)

func TestParseModeTakesThreeOrFourOctalDigits(t *testing.T) {
	good := map[string]fs.FileMode{"644": 0o644, "0644": 0o644, "000": 0, "777": 0o777, "0755": 0o755, "044": 0o44}
	for in, want := range good {
		if got, err := parseMode(in); err != nil || got != want {
			t.Errorf("parseMode(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"64", "4755", "1777", "9", "u+x", "", "0o644", "-1", "6444"} {
		if got, err := parseMode(in); err == nil {
			t.Errorf("parseMode(%q) = %v, want an error", in, got)
		}
	}
}

func remoteFiles(t *testing.T, files ...model.FileInfo) Panel {
	t.Helper()
	p, _ := NewPanel("Remote", false).WithFiles(files, "/srv")
	p.canChmod = true
	return p
}

func pressM(p Panel) (Panel, tea.Cmd) {
	return p.Update(tea.KeyPressMsg{Code: 'm', Text: "m"})
}

func TestMOpensTheInputWithTheCursorItemsMode(t *testing.T) {
	p := remoteFiles(t, model.FileInfo{Name: "a.sh", Mode: 0o640})

	p, _ = pressM(p)

	if !p.chmodding || p.chmodInput.Value() != "640" {
		t.Errorf("chmodding = %v, value %q; want the input open with 640", p.chmodding, p.chmodInput.Value())
	}
}

func TestEscClosesThePermissionsInputUntouched(t *testing.T) {
	p, _ := pressM(remoteFiles(t, model.FileInfo{Name: "a.sh", Mode: 0o640}))

	p, cmd := p.Update(tea.KeyPressMsg{Code: tea.KeyEsc})

	if p.chmodding || cmd != nil {
		t.Errorf("chmodding = %v, cmd = %v; want it closed with no command", p.chmodding, cmd != nil)
	}
}

func TestEnterSendsAChmodMsgForTheCursorItem(t *testing.T) {
	p, _ := pressM(remoteFiles(t, model.FileInfo{Name: "a.sh", Mode: 0o640}))
	p.chmodInput.SetValue("600")

	p, cmd := p.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if p.chmodding || cmd == nil {
		t.Fatalf("chmodding = %v, cmd nil = %v", p.chmodding, cmd == nil)
	}
	msg, ok := cmd().(chmodMsg)
	if !ok || msg.Panel != "Remote" || msg.Mode != 0o600 || len(msg.Targets) != 1 || msg.Targets[0] != "/srv/a.sh" {
		t.Errorf("got %#v, want one target /srv/a.sh at 0600", cmd())
	}
}

func TestEnterAppliesToMarkedItemsNotTheCursorOne(t *testing.T) {
	p := remoteFiles(t, model.FileInfo{Name: "a"}, model.FileInfo{Name: "b"}, model.FileInfo{Name: "c"})
	p.marked["a"], p.marked["b"] = true, true
	p.list.Select(2)
	p, _ = pressM(p)
	p.chmodInput.SetValue("644")

	_, cmd := p.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	msg, ok := cmd().(chmodMsg)
	if !ok || len(msg.Targets) != 2 || msg.Targets[0] != "/srv/a" || msg.Targets[1] != "/srv/b" {
		t.Errorf("got %#v, want /srv/a and /srv/b only", cmd())
	}
}

func TestAnInvalidModeLogsWhyAndSendsNothing(t *testing.T) {
	p, _ := pressM(remoteFiles(t, model.FileInfo{Name: "a.sh", Mode: 0o640}))
	p.chmodInput.SetValue("4755")

	p, cmd := p.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if p.chmodding {
		t.Error("the input stayed open")
	}
	msg, ok := cmd().(LogMsg)
	want := `Invalid mode "4755": use 3 or 4 octal digits, up to 0777`
	if !ok || msg.Level != LogError || msg.Message != want {
		t.Errorf("got %#v, want a LogError %q", cmd(), want)
	}
}

func TestMOnAPanelThatCannotChmodLogsTheSFTPNote(t *testing.T) {
	p := remoteFiles(t, model.FileInfo{Name: "a.sh"})
	p.canChmod = false

	p, cmd := pressM(p)

	if p.chmodding {
		t.Error("the input opened")
	}
	msg, ok := cmd().(LogMsg)
	if !ok || msg.Level != LogError || msg.Message != "permissions can only be changed over SFTP" {
		t.Errorf("got %#v, want the SFTP-only LogError", cmd())
	}
}

func TestMDoesNothingInTheLocalPanel(t *testing.T) {
	p, _ := NewPanel("Local", true).WithFiles([]model.FileInfo{{Name: "a.sh", Mode: 0o640}}, "/tmp")
	p.canChmod = true

	p, cmd := pressM(p)

	if p.chmodding || cmd != nil {
		t.Errorf("chmodding = %v, cmd nil = %v; want nothing", p.chmodding, cmd == nil)
	}
}

func TestTheAppEnablesChmodOnlyForSFTP(t *testing.T) {
	for proto, want := range map[client.Protocol]bool{client.SFTP: true, client.FTP: false, client.FTPS: false} {
		model, _ := connecting().Update(connectedMsg{seq: 1, client: &stubClient{}, addr: "x:22", protocol: proto})
		a := model.(App)
		if a.remote.canChmod != want {
			t.Errorf("%v: canChmod = %v, want %v", proto, a.remote.canChmod, want)
		}
		a, _ = a.handleDisconnect()
		if a.remote.canChmod {
			t.Errorf("%v: canChmod stayed true after disconnect", proto)
		}
	}
}

func TestSpecialBitsOfTheItemSurviveTheNewMode(t *testing.T) {
	p := remoteFiles(t, model.FileInfo{Name: "shared", Mode: 0o775 | fs.ModeSetgid})
	p, _ = pressM(p)
	if p.chmodInput.Value() != "775" {
		t.Fatalf("pre-fill = %q, want 775", p.chmodInput.Value())
	}
	p.chmodInput.SetValue("770")

	_, cmd := p.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	msg := cmd().(chmodMsg)
	if len(msg.Keep) != 1 || msg.Keep[0] != fs.ModeSetgid {
		t.Errorf("Keep = %v, want the setgid bit kept", msg.Keep)
	}
}

func TestChmodAppliesTheKeptBitsOnTopOfTheMode(t *testing.T) {
	stub := &stubClient{}
	runChmod(t, connectedTo(stub, nil), chmodMsg{Panel: "Remote", Targets: []string{"/srv/shared"}, Mode: 0o770, Keep: []fs.FileMode{fs.ModeSetgid}})

	if got := stub.chmods["/srv/shared"]; got != 0o770|fs.ModeSetgid {
		t.Errorf("chmod applied %v, want 770 with setgid", got)
	}
}

func TestAnItemWithNoReportedModeStartsTheInputEmpty(t *testing.T) {
	p, _ := pressM(remoteFiles(t, model.FileInfo{Name: "link", Type: model.FileTypeSymlink}))

	if !p.chmodding || p.chmodInput.Value() != "" {
		t.Errorf("chmodding %v, value %q; want the input open and empty", p.chmodding, p.chmodInput.Value())
	}
}
