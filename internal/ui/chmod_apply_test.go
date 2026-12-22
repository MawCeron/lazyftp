package ui

import (
	"errors"
	"io/fs"
	"slices"
	"testing"
)

func logLines(a App) []string {
	var lines []string
	for _, e := range a.log.entries {
		lines = append(lines, e.Message)
	}
	return lines
}

func runChmod(t *testing.T, a App, msg chmodMsg) App {
	t.Helper()
	model, cmd := a.Update(msg)
	a = model.(App)
	if cmd == nil {
		return a
	}
	done, ok := cmd().(chmodDoneMsg)
	if !ok {
		return a
	}
	model, _ = a.Update(done)
	return model.(App)
}

func TestChmodAppliesTheModeToEveryTarget(t *testing.T) {
	stub := &stubClient{}
	a := connectedTo(stub, nil)

	runChmod(t, a, chmodMsg{Panel: "Remote", Targets: []string{"/srv/a", "/srv/b"}, Mode: 0o600})

	if len(stub.chmods) != 2 || stub.chmods["/srv/a"] != fs.FileMode(0o600) || stub.chmods["/srv/b"] != fs.FileMode(0o600) {
		t.Errorf("chmods = %v, want both at 0600", stub.chmods)
	}
}

func TestChmodLogsOneSuccessLinePerItem(t *testing.T) {
	a := runChmod(t, connectedTo(&stubClient{}, nil), chmodMsg{Panel: "Remote", Targets: []string{"/srv/a.txt", "/srv/b.txt"}, Mode: 0o644})

	lines := logLines(a)
	for _, want := range []string{"Changed permissions of a.txt to 644", "Changed permissions of b.txt to 644"} {
		if !slices.Contains(lines, want) {
			t.Errorf("Log %q lacks %q", lines, want)
		}
	}
}

func TestOneFailureDoesNotStopTheOthers(t *testing.T) {
	stub := &stubClient{chmodErr: map[string]error{"/srv/a.txt": errors.New("permission denied")}}
	a := runChmod(t, connectedTo(stub, nil), chmodMsg{Panel: "Remote", Targets: []string{"/srv/a.txt", "/srv/b.txt"}, Mode: 0o644})

	lines := logLines(a)
	if !slices.Contains(lines, "Error changing permissions of a.txt: permission denied") {
		t.Errorf("Log %q lacks the failure for a.txt", lines)
	}
	if !slices.Contains(lines, "Changed permissions of b.txt to 644") || stub.chmods["/srv/b.txt"] != 0o644 {
		t.Errorf("b.txt was not changed: log %q, chmods %v", lines, stub.chmods)
	}
}

func TestChmodWithoutAConnectionSaysSo(t *testing.T) {
	stub := &stubClient{}
	a := connectedTo(stub, nil)
	a.connected = false

	model, cmd := a.Update(chmodMsg{Panel: "Remote", Targets: []string{"/srv/a"}, Mode: 0o600})
	a = model.(App)

	if cmd != nil || len(stub.chmods) != 0 {
		t.Errorf("a command ran or chmods = %v with no connection", stub.chmods)
	}
	if got := lastLog(a); got != "No active connection: cannot change permissions" {
		t.Errorf("last log = %q", got)
	}
}

func TestChmodReloadsTheRemotePanelAfterwards(t *testing.T) {
	a := connectedTo(&stubClient{}, nil)
	a.remote.path = "/srv"

	_, cmd := a.Update(chmodDoneMsg{Panel: "Remote", ReloadPath: "/srv"})

	if cmd == nil {
		t.Fatal("no reload command")
	}
	if _, ok := cmd().(RemoteDirLoadedMsg); !ok {
		t.Errorf("reload produced %T, want RemoteDirLoadedMsg", cmd())
	}
}
