package transfer

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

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

// Fold is the form in which a download compares names with what is already
// in its destination. Windows and macOS usually ignore case, so Report.pdf and
// report.pdf are one file there; asking when it need not is better than
// overwriting without asking. Uploads never fold: the server decides.
var Fold = func(name string) string {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(name)
	}
	return name
}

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

// partPath is the hidden sibling a transfer writes to before it is moved to
// destPath, so a transfer cut short never stands in for the file it replaces.
func (j Job) partPath() string {
	part := "." + j.destName() + ".part"
	if j.Direction == Download {
		return filepath.Join(j.LocalPath, part)
	}
	return path.Join(j.RemotePath, part)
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

// Reply answers a ConflictMsg. All gives an overwrite or a skip to every
// later file of the same folder job; a rename is always for one file.
type Reply struct {
	Answer Answer
	All    bool
}

// ConflictMsg is a job asking what to do with what is already at Path. Dir
// says what is there is a folder; Mismatch, that it is a file where a folder
// goes or the reverse, which cannot be overwritten. InFolder says the file is
// part of a folder job, the only kind All means anything to. Reply is
// buffered, so answering never blocks.
type ConflictMsg struct {
	Job      int64
	Path     string
	Dir      bool
	Mismatch bool
	InFolder bool
	Reply    chan<- Reply
}

// onExisting is the policy a folder job's files share, so an answer given to
// one of them reaches the rest.
func (j Job) onExisting() OnExisting {
	if j.policy != nil {
		return *j.policy
	}
	return j.OnExisting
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
		fold := func(name string) string { return name }
		if job.Direction == Download {
			fold = Fold
		}
		return func(name string) (bool, bool) {
			dir, ok := names[fold(name)]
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
	job, ok := m.settleName(p, job)
	if ok && job.Direction == Download && job.existing != nil {
		// The level was listed once: its later files must see this one, which a
		// name differing only in case would otherwise replace unasked.
		job.existing[Fold(job.destName())] = job.File.IsDir()
	}
	return job, ok
}

func (m *Manager) settleName(p *tea.Program, job Job) (Job, bool) {
	look := m.lookup(job)
	exists, dir := look(job.destName())
	if !exists || (dir && job.File.IsDir()) {
		return job, true
	}
	mismatch := dir != job.File.IsDir()

	answer := AnswerSkip
	switch policy := job.onExisting(); {
	case policy == Overwrite && !mismatch:
		return job, true
	case policy == Ask || mismatch && policy != Skip:
		reply := make(chan Reply, 1)
		p.Send(ConflictMsg{Job: job.id, Path: job.destPath(), Dir: dir, Mismatch: mismatch, InFolder: job.policy != nil, Reply: reply})
		select {
		case r := <-reply:
			answer = r.Answer
			if r.All && job.policy != nil {
				switch answer {
				case AnswerOverwrite:
					*job.policy = Overwrite
				case AnswerSkip:
					*job.policy = Skip
				}
			}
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
	job.walk.skip()
	return job, false
}
