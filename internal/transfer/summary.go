package transfer

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/MawCeron/lazyftp/internal/shared"
)

func (d Direction) past() string {
	if d == Download {
		return "Downloaded"
	}
	return "Uploaded"
}

// doneLine is what the Log says when a file finishes.
func doneLine(d Direction, name string, moved int64, elapsed time.Duration) string {
	return fmt.Sprintf("%s %s: %s in %s", d.past(), name, shared.FormatSize(moved), shared.FormatDuration(elapsed))
}

// summaryLine is what the Log says when a folder transfer ends.
func summaryLine(d Direction, top string, files, failed, skipped int, moved int64, elapsed time.Duration) string {
	noun := "files"
	if files == 1 {
		noun = "file"
	}
	line := fmt.Sprintf("%s %s: %d %s, %s in %s", d.past(), top, files, noun, shared.FormatSize(moved), shared.FormatDuration(elapsed))
	if failed > 0 {
		line += fmt.Sprintf(", %d failed", failed)
	}
	if skipped > 0 {
		line += fmt.Sprintf(", %d skipped", skipped)
	}
	return line
}

// The tallies are nil-safe: a file outside a folder has no walk.
func (w *walk) done(moved int64) {
	if w != nil {
		w.files++
		w.moved += moved
	}
}

func (w *walk) fail() {
	if w != nil {
		w.failed++
	}
}

func (w *walk) skip() {
	if w != nil {
		w.skipped++
	}
}

// finish logs the folder's summary, unless the folder was cancelled.
func (w *walk) finish(p *tea.Program, ctx context.Context, d Direction) {
	if w == nil || ctx.Err() != nil {
		return
	}
	level := shared.LogSuccess
	if w.failed > 0 {
		level = shared.LogError
	}
	p.Send(shared.LogMsg{Message: summaryLine(d, w.top, w.files, w.failed, w.skipped, w.moved, time.Since(w.start)), Level: level})
}
