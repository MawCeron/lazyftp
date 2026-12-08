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

// Answer is the user's choice about one file already at the destination.
type Answer int

const (
	AnswerOverwrite Answer = iota
	AnswerSkip
	AnswerRename
)

type Reply struct {
	Answer Answer
}

// ConflictMsg is a job asking what to do with what is already at Path. Dir
// says what is there is a folder; Mismatch, that it is a file where a folder
// goes or the reverse, which cannot be overwritten. Reply is buffered, so
// answering never blocks.
type ConflictMsg struct {
	Job      int64
	Path     string
	Dir      bool
	Mismatch bool
	Reply    chan<- Reply
}

// lookup reports what already has a name at the job's destination, and whether
// it is a folder. A folder job hands its files the listing of their level; a
// job without one reads its own, once. A listing that fails reads as empty:
// the upload that follows would fail on the same directory.
func (m *Manager) lookup(job Job) func(name string) (exists, dir bool) {
	names := job.existing
	if names == nil && job.Direction == Upload {
		names = map[string]bool{}
		if entries, err := m.client.List(job.RemotePath); err == nil {
			names = listing(entries)
		}
	}
	if names != nil {
		return func(name string) (bool, bool) {
			dir, ok := names[name]
			return ok, dir
		}
	}
	return func(name string) (bool, bool) {
		info, err := os.Lstat(filepath.Join(job.LocalPath, name))
		return err == nil, err == nil && info.IsDir()
	}
}

// settle decides what the job does about its destination: write as it is, write
// under another name, or leave it alone (false), which it reports in the Log
// and on its row. A folder that finds a folder merges into it. A job cancelled
// while asking goes ahead, for its own context check to stop it.
func (m *Manager) settle(p *tea.Program, job Job) (Job, bool) {
	look := m.lookup(job)
	exists, dir := look(job.destName())
	if !exists || (dir && job.File.IsDir()) {
		return job, true
	}
	mismatch := dir != job.File.IsDir()

	answer := AnswerSkip
	switch {
	case job.OnExisting == Overwrite && !mismatch:
		return job, true
	case job.OnExisting == Ask || mismatch && job.OnExisting != Skip:
		reply := make(chan Reply, 1)
		p.Send(ConflictMsg{Job: job.id, Path: job.destPath(), Dir: dir, Mismatch: mismatch, Reply: reply})
		select {
		case r := <-reply:
			answer = r.Answer
		case <-job.context().Done():
			return job, true
		}
	}

	switch {
	case answer == AnswerOverwrite && !mismatch:
		return job, true
	case answer == AnswerRename:
		original := job.destName()
		job.DestName = FreeName(original, func(n string) bool { taken, _ := look(n); return taken })
		p.Send(shared.LogMsg{Message: fmt.Sprintf("Renamed to %s: %s", job.DestName, original), Level: shared.LogInfo})
		return job, true
	}
	if job.row != 0 {
		p.Send(shared.TransferCancelledMsg{ID: job.row, Filename: job.File.Name})
	}
	p.Send(shared.LogMsg{Message: "Skipped (exists): " + job.destPath(), Level: shared.LogInfo})
	return job, false
}
