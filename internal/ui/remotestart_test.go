package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/MawCeron/lazyftp/internal/model"
)

func TestRemoteStartDirUsesTheServersAnswer(t *testing.T) {
	dir, note := remoteStartDir(&stubClient{wd: "/home/ana"})

	if dir != "/home/ana" || note != "" {
		t.Errorf("remoteStartDir = %q, %q; want /home/ana and no note", dir, note)
	}
}

func TestAChrootedServerSayingSlashLeavesNoNote(t *testing.T) {
	dir, note := remoteStartDir(&stubClient{wd: "/"})

	if dir != "/" || note != "" {
		t.Errorf("remoteStartDir = %q, %q; want / and no note", dir, note)
	}
}

func TestRemoteStartDirFallsBackToSlashWhenTheServerCannotSay(t *testing.T) {
	dir, note := remoteStartDir(&stubClient{wdErr: errors.New("boom")})

	want := "Could not read the server's working directory (boom); opening /"
	if dir != "/" || note != want {
		t.Errorf("remoteStartDir = %q, %q; want / and %q", dir, note, want)
	}
}

type replyClient struct {
	stubClient
	reply string
}

func (c *replyClient) Getwd() (string, error) { return c.reply, nil }

func TestAnEmptyOrRelativeReplyFallsBackToSlash(t *testing.T) {
	for _, reply := range []string{"", "home/ana"} {
		dir, note := remoteStartDir(&replyClient{reply: reply})

		want := `Could not read the server's working directory (the server sent ` + `"` + reply + `"` + `); opening /`
		if dir != "/" || note != want {
			t.Errorf("reply %q: remoteStartDir = %q, %q; want / and %q", reply, dir, note, want)
		}
	}
}

func connectWith(t *testing.T, msg connectedMsg) (App, func() any) {
	t.Helper()
	msg.seq = 1
	model, cmd := connecting().Update(msg)
	return model.(App), func() any { return cmd() }
}

func TestHandleConnectedOpensTheServersDirectory(t *testing.T) {
	_, run := connectWith(t, connectedMsg{client: &stubClient{}, addr: "example.org:21", dir: "/home/ana"})

	loaded, ok := run().(RemoteDirLoadedMsg)

	if !ok || loaded.Path != "/home/ana" {
		t.Errorf("the panel loaded %#v, want /home/ana", loaded)
	}
}

func TestHandleConnectedLogsTheFallbackNoteBeforeConnected(t *testing.T) {
	note := "Could not read the server's working directory (boom); opening /"
	a, _ := connectWith(t, connectedMsg{client: &stubClient{}, addr: "example.org:21", dir: "/", note: note})

	var lines []string
	for _, e := range a.log.entries {
		lines = append(lines, e.Message)
	}
	i, j := slices.Index(lines, note), slices.Index(lines, "Connected to example.org:21")
	if i < 0 || j < 0 || i > j {
		t.Fatalf("note at %d, Connected at %d in %q; want the note first", i, j, lines)
	}
	if a.log.entries[i].Level != LogInfo {
		t.Errorf("the note is at level %v, want LogInfo", a.log.entries[i].Level)
	}
}

func TestANormalLoginLogsNoNote(t *testing.T) {
	a, _ := connectWith(t, connectedMsg{client: &stubClient{}, addr: "example.org:21", dir: "/home/ana"})

	for _, e := range a.log.entries {
		if strings.Contains(e.Message, "working directory") {
			t.Errorf("a normal login logged %q", e.Message)
		}
	}
}

type unlistable struct {
	stubClient
	lists []string
}

func (c *unlistable) List(path string) ([]model.FileInfo, error) {
	c.lists = append(c.lists, path)
	return nil, errors.New("permission denied")
}

func TestAHomeThatCannotBeListedIsNotRetriedAtSlash(t *testing.T) {
	c := &unlistable{}
	_, run := connectWith(t, connectedMsg{client: c, addr: "example.org:21", dir: "/home/ana"})

	msg, ok := run().(LogMsg)

	if !ok || msg.Level != LogError || !strings.Contains(msg.Message, "/home/ana") {
		t.Errorf("got %#v, want an error naming /home/ana", msg)
	}
	if !slices.Equal(c.lists, []string{"/home/ana"}) {
		t.Errorf("listed %q, want /home/ana once and nothing else", c.lists)
	}
}
