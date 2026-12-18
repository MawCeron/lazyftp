package transfer

import (
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/shared"
)

// Limits bound one folder transfer, so a server that lists a folder inside
// itself, or without end, cannot keep it going forever. Bytes 0 is no limit.
type Limits struct {
	Depth, Entries int
	Bytes          int64
}

var DefaultLimits = Limits{Depth: 64, Entries: 100000}

// SetLimits applies to folder jobs that start afterwards.
func (m *Manager) SetLimits(l Limits) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.limits = l
}

func (m *Manager) Limits() Limits {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.limits
}

// walk is what every subjob of one folder job shares. The subjobs run one
// after another on the job's goroutine, so it needs no lock.
type walk struct {
	Limits
	top     string
	entries int
	bytes   int64
	stopped bool

	// What the folder's summary line reports.
	start                  time.Time
	files, failed, skipped int
	moved                  int64
}

// begin gives a top-level folder job its walk; a subjob already has one.
func (m *Manager) begin(job Job) Job {
	if job.walk == nil {
		job.walk = &walk{Limits: m.Limits(), top: job.File.Name, start: time.Now()}
		job.depth = 1
	}
	return job
}

// stop ends the walk, saying why once.
func (w *walk) stop(p *tea.Program, format string, args ...any) {
	if w.stopped {
		return
	}
	w.stopped = true
	p.Send(shared.LogMsg{
		Message: fmt.Sprintf("Stopped %s: more than ", w.top) + fmt.Sprintf(format, args...),
		Level:   shared.LogError,
	})
}

// enter is whether a folder at depth may be walked.
func (w *walk) enter(p *tea.Program, depth int) bool {
	if !w.stopped && depth > w.Depth {
		w.stop(p, "%d folder levels (max_transfer_depth)", w.Depth)
	}
	return !w.stopped
}

// next counts one more entry of the walk, and a file's listed size, and is
// whether the entry may be handled.
func (w *walk) next(p *tea.Program, f model.FileInfo) bool {
	if w.stopped {
		return false
	}
	w.entries++
	if !f.IsDir() {
		w.bytes += f.Size
	}
	switch {
	case w.entries > w.Entries:
		w.stop(p, "%d entries (max_transfer_entries)", w.Entries)
	case w.Bytes > 0 && w.bytes > w.Bytes:
		w.stop(p, "%s (max_transfer_bytes)", shared.FormatSize(w.Bytes))
	}
	return !w.stopped
}
