package ui

import (
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/transfer"
	"github.com/mattn/go-runewidth"
)

type conflictOutcome int

const (
	conflictStays conflictOutcome = iota
	conflictAbandoned
	conflictDone
)

// conflictDialog asks, before a batch is enqueued, about each of its entries
// that already exists at the destination. Nothing is enqueued until every one
// is answered.
type conflictDialog struct {
	batch   []transfer.Job
	dest    map[string]bool // the destination listing: name → isDir
	collide []int           // the colliding entries of batch, in order
	at      int             // the one being asked about
	all     bool            // apply the next overwrite or skip to every collision left
	dropped map[int]bool
	taken   map[string]bool // the names a rename may not pick
}

// newConflictDialog returns false when no entry of jobs is in dest.
func newConflictDialog(jobs []transfer.Job, dest []model.FileInfo) (conflictDialog, bool) {
	d := conflictDialog{batch: jobs, dest: map[string]bool{}, dropped: map[int]bool{}, taken: map[string]bool{}}
	for _, f := range dest {
		d.dest[f.Name] = f.IsDir()
		d.taken[f.Name] = true
	}
	for i, j := range jobs {
		d.taken[j.File.Name] = true
		if _, ok := d.dest[j.File.Name]; ok {
			d.collide = append(d.collide, i)
		}
	}
	return d, len(d.collide) > 0
}

func (d conflictDialog) current() transfer.Job { return d.batch[d.collide[d.at]] }

func (d conflictDialog) Update(msg tea.KeyPressMsg) (conflictDialog, conflictOutcome) {
	switch {
	case key.Matches(msg, keyConflictAbandon):
		return d, conflictAbandoned
	case key.Matches(msg, keyConflictAll):
		d.all = !d.all
		return d, conflictStays
	case key.Matches(msg, keyConflictOverwrite), key.Matches(msg, keyConflictSkip):
		last := d.at
		if d.all {
			last = len(d.collide) - 1
		}
		for ; d.at <= last; d.at++ {
			i := d.collide[d.at]
			if key.Matches(msg, keyConflictSkip) {
				d.dropped[i] = true
			} else {
				d.batch[i].OnExisting = transfer.Overwrite
			}
		}
	case key.Matches(msg, keyConflictRename):
		i := d.collide[d.at]
		name := transfer.FreeName(d.batch[i].File.Name, func(n string) bool { return d.taken[n] })
		d.taken[name] = true
		d.batch[i].DestName = name
		d.at++
	default:
		return d, conflictStays
	}
	if d.at == len(d.collide) {
		return d, conflictDone
	}
	return d, conflictStays
}

// jobs is the batch as answered, in its original order, without the skipped
// entries.
func (d conflictDialog) jobs() []transfer.Job {
	var jobs []transfer.Job
	for i, j := range d.batch {
		if !d.dropped[i] {
			jobs = append(jobs, j)
		}
	}
	return jobs
}

func (d conflictDialog) skipped() []transfer.Job {
	var jobs []transfer.Job
	for i, j := range d.batch {
		if d.dropped[i] {
			jobs = append(jobs, j)
		}
	}
	return jobs
}

func (d conflictDialog) View(maxWidth int) string {
	width := dialogWidth(maxWidth)
	inner := borderInteriorWidth(width)
	format := "%s already exists."
	room := inner - runewidth.StringWidth(fmt.Sprintf(format, ""))
	body := fmt.Sprintf(format, runewidth.Truncate(printable(d.current().File.Name), room, "..."))
	if left := len(d.collide) - d.at; left > 1 {
		box := "[ ]"
		if d.all {
			box = "[x]"
		}
		body += fmt.Sprintf("\n\n%s apply to all %d", box, left)
	}
	return dialogBox("File Exists", body, width)
}

// keys are the answers the question takes, for the footer.
func (d conflictDialog) keys() []key.Binding {
	keys := []key.Binding{keyConflictOverwrite, keyConflictSkip, keyConflictRename}
	if len(d.collide)-d.at > 1 {
		keys = append(keys, keyConflictAll)
	}
	return append(keys, keyConflictAbandon)
}
