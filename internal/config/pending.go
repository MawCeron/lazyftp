package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// PendingJob is a transfer that was queued or running when lazyftp quit,
// with the server it belongs to.
type PendingJob struct {
	Host     string `toml:"host"`
	User     string `toml:"user"`
	Port     int    `toml:"port"`
	Protocol string `toml:"protocol"`

	Direction string `toml:"direction"` // "upload" or "download"
	LocalDir  string `toml:"local_dir"`
	RemoteDir string `toml:"remote_dir"`
	Name      string `toml:"name"`
	Size      int64  `toml:"size"`
	Dir       bool   `toml:"dir"`
	DestName  string `toml:"dest_name,omitempty"`
}

// Server is the connection the job belongs to, for SameServer.
func (p PendingJob) Server() Connection {
	return Connection{Host: p.Host, User: p.User, Port: p.Port, Protocol: p.Protocol}
}

type pendingFile struct {
	Jobs []PendingJob `toml:"job"`
}

// PendingPath is a file of its own, like the history: the app rewrites it.
func PendingPath() (string, error) { return inConfigDir("pending.toml") }

// LoadPending reads the file. A missing one is nothing pending, not an error.
func LoadPending(path string) ([]PendingJob, error) {
	var f pendingFile
	_, err := toml.DecodeFile(path, &f)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return f.Jobs, nil
}

// SavePending writes through a temporary file, like Save. No jobs removes the
// file.
func SavePending(path string, jobs []PendingJob) error {
	if len(jobs) == 0 {
		err := os.Remove(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := toml.NewEncoder(f).Encode(pendingFile{Jobs: jobs}); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
