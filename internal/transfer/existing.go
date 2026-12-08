package transfer

import (
	"fmt"
	"os"
	"path"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/shared"
)

// OnExisting is what a job does with a file already at its destination. The
// zero value asks, so a job nobody decided for never overwrites.
type OnExisting int

const (
	Ask OnExisting = iota
	Overwrite
	Skip
)

// FreeName is name with the first numbered suffix (.1, .2, ...) that taken
// does not report.
func FreeName(name string, taken func(string) bool) string {
	for n := 1; ; n++ {
		if candidate := fmt.Sprintf("%s.%d", name, n); !taken(candidate) {
			return candidate
		}
	}
}

func (j Job) destName() string {
	if j.DestName != "" {
		return j.DestName
	}
	return j.File.Name
}

func (j Job) destPath() string {
	if j.Direction == Download {
		return filepath.Join(j.LocalPath, j.destName())
	}
	return path.Join(j.RemotePath, j.destName())
}

// listing maps each entry's name to whether it is a folder.
func listing(entries []model.FileInfo) map[string]bool {
	names := make(map[string]bool, len(entries))
	for _, e := range entries {
		names[e.Name] = e.IsDir()
	}
	return names
}

// destExists reports whether something already has the job's destination
// name. A folder job hands its files the listing of their level; a job without
// one looks for itself. A listing that fails reads as no file: the upload that
// follows would fail on the same directory.
func (m *Manager) destExists(job Job) bool {
	name := job.destName()
	if job.existing != nil {
		_, ok := job.existing[name]
		return ok
	}
	if job.Direction == Download {
		_, err := os.Lstat(job.destPath())
		return err == nil
	}
	entries, err := m.client.List(job.RemotePath)
	if err != nil {
		return false
	}
	_, ok := listing(entries)[name]
	return ok
}

// keepsExisting reports whether the job must leave its destination alone, and
// says so in the Log and on its row.
func (m *Manager) keepsExisting(p *tea.Program, job Job) bool {
	if job.OnExisting == Overwrite || !m.destExists(job) {
		return false
	}
	if job.row != 0 {
		p.Send(shared.TransferCancelledMsg{ID: job.row, Filename: job.File.Name})
	}
	p.Send(shared.LogMsg{Message: "Skipped (exists): " + job.destPath(), Level: shared.LogInfo})
	return true
}
