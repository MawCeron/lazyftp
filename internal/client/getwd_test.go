package client

import (
	"path"
	"testing"
)

func TestFTPGetwdReturnsTheDirectoryTheServerReports(t *testing.T) {
	s := startFakeFTP(t)
	s.pwdReply = `257 "/home/ana" is the current directory`
	c := connectFakeFTP(t, s)

	got, err := c.Getwd()

	if err != nil || got != "/home/ana" {
		t.Errorf("Getwd = %q, %v; want /home/ana", got, err)
	}
}

func TestFTPGetwdReadsADirectoryWithSpaces(t *testing.T) {
	s := startFakeFTP(t)
	s.pwdReply = `257 "/home/ana smith" is the current directory`
	c := connectFakeFTP(t, s)

	if got, err := c.Getwd(); err != nil || got != "/home/ana smith" {
		t.Errorf("Getwd = %q, %v; want /home/ana smith", got, err)
	}
}

func TestFTPSGetwdReturnsTheDirectoryTheServerReports(t *testing.T) {
	config, roots := certFor127(t)
	s := startExplicitFTPS(t, config)
	s.pwdReply = `257 "/home/ana" is the current directory`
	c := NewFTPSClient(nil)
	c.roots = roots
	if err := c.Connect("127.0.0.1", "u", "p", s.port()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { c.Disconnect() })

	if got, err := c.Getwd(); err != nil || got != "/home/ana" {
		t.Errorf("Getwd = %q, %v; want /home/ana", got, err)
	}
}

func TestFTPGetwdReportsAServerError(t *testing.T) {
	s := startFakeFTP(t)
	c := connectFakeFTP(t, s)
	s.pwdReply = "550 no"

	got, err := c.Getwd()

	if err == nil || got != "" {
		t.Errorf("Getwd = %q, %v; want an error and no path", got, err)
	}
}

func TestSFTPGetwdReturnsAnAbsolutePath(t *testing.T) {
	c, _ := startServer(t).connect(t, nil)

	got, err := c.Getwd()

	if err != nil || !path.IsAbs(got) {
		t.Errorf("Getwd = %q, %v; want an absolute path", got, err)
	}
}

func TestSFTPGetwdSurvivesADroppedSession(t *testing.T) {
	s := startServer(t)
	c, _ := s.connect(t, nil)
	s.dropAll()

	if got, err := c.Getwd(); err != nil || !path.IsAbs(got) {
		t.Errorf("Getwd after a drop = %q, %v; want the session reopened", got, err)
	}
}

func TestSFTPGetwdAfterDisconnectIsAnError(t *testing.T) {
	c, _ := startServer(t).connect(t, nil)
	c.Disconnect()

	if got, err := c.Getwd(); err == nil {
		t.Errorf("Getwd after Disconnect = %q, want an error", got)
	}
}
