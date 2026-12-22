package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPendingJobsSurviveASaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pending.toml")
	want := []PendingJob{
		{Host: "nas.lan", User: "ana", Port: 22, Protocol: "sftp", Direction: "upload", LocalDir: "/home/ana", RemoteDir: "/srv", Name: "a.txt", Size: 12},
		{Host: "nas.lan", User: "ana", Port: 22, Protocol: "sftp", Direction: "download", LocalDir: "/tmp", RemoteDir: "/srv", Name: "photos", Dir: true, DestName: "photos.1"},
	}

	if err := SavePending(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPending(path)

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("LoadPending = %+v, %v; want %+v", got, err, want)
	}
}

func TestAMissingPendingFileIsNotAnError(t *testing.T) {
	got, err := LoadPending(filepath.Join(t.TempDir(), "nope.toml"))

	if err != nil || got != nil {
		t.Errorf("LoadPending = %v, %v; want nothing and no error", got, err)
	}
}

func TestAMalformedPendingFileReturnsTheParseError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pending.toml")
	os.WriteFile(path, []byte("[[job]\nhost = "), 0o600)

	got, err := LoadPending(path)

	if err == nil || got != nil {
		t.Errorf("LoadPending = %v, %v; want a parse error", got, err)
	}
}

func TestSavingNoPendingJobsRemovesTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pending.toml")
	SavePending(path, []PendingJob{{Host: "h", Name: "a"}})

	if err := SavePending(path, nil); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the file is still there: %v", err)
	}
	if err := SavePending(path, nil); err != nil {
		t.Errorf("removing a file that is not there failed: %v", err)
	}
}

func TestAPendingJobKnowsItsServer(t *testing.T) {
	p := PendingJob{Host: "nas.lan", User: "ana", Port: 22, Protocol: "sftp"}
	same := Connection{Host: "nas.lan", User: "ana", Port: 22, Protocol: "sftp"}
	if !p.Server().SameServer(same) {
		t.Error("the same server was not recognised")
	}
	for _, other := range []Connection{
		{Host: "other", User: "ana", Port: 22, Protocol: "sftp"},
		{Host: "nas.lan", User: "bob", Port: 22, Protocol: "sftp"},
		{Host: "nas.lan", User: "ana", Port: 2222, Protocol: "sftp"},
		{Host: "nas.lan", User: "ana", Port: 22, Protocol: "ftp"},
	} {
		if p.Server().SameServer(other) {
			t.Errorf("%+v was taken for the same server", other)
		}
	}
}
