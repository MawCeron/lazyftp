package ui

import (
	"fmt"
	"math"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/MawCeron/lazyftp/internal/shared"
)

const (
	paceEvery        = time.Second
	paceWeight       = 0.3 // of the newest sample in the smoothed rate
	paceTicksForETA  = 3
	paceStalledAfter = 5 * time.Second
	paceMaxETA       = 100 * time.Hour // beyond this the estimate means nothing
)

// pace is what a running row remembers to show its rate. The rate is folded in
// once a tick, so the text changes at most once a second.
type pace struct {
	lastMove, lastTick time.Time
	tickBytes          int64
	rate               float64 // bytes per second, smoothed
	ticks              int
}

type paceTickMsg struct{}

func paceTick() tea.Cmd {
	return tea.Tick(paceEvery, func(time.Time) tea.Msg { return paceTickMsg{} })
}

func (p ProcessesPanel) clock() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}

// startPace begins timing a row that has just gone in progress.
func (p ProcessesPanel) startPace(id, current int64) ProcessesPanel {
	if p.pace == nil {
		p.pace = map[int64]*pace{}
	}
	now := p.clock()
	p.pace[id] = &pace{lastMove: now, lastTick: now, tickBytes: current}
	return p
}

// running is whether some row is in progress, which is when the tick runs.
func (p ProcessesPanel) running() bool {
	for _, t := range p.transfers {
		if t.Status == shared.StatusInProgress {
			return true
		}
	}
	return false
}

// Tick folds the bytes each running row moved since the last tick into its rate.
func (p ProcessesPanel) Tick() ProcessesPanel {
	now := p.clock()
	for _, t := range p.transfers {
		pc := p.pace[t.ID]
		if t.Status != shared.StatusInProgress || pc == nil {
			continue
		}
		dt := now.Sub(pc.lastTick).Seconds()
		if dt <= 0 {
			continue
		}
		sample := float64(t.Current-pc.tickBytes) / dt
		if pc.ticks == 0 {
			pc.rate = sample
		} else {
			pc.rate = paceWeight*sample + (1-paceWeight)*pc.rate
		}
		pc.ticks++
		pc.tickBytes, pc.lastTick = t.Current, now
	}
	return p.refreshViewport()
}

// paceTexts are the ways to write a running row's pace, longest first: the
// rate with the time left, the rate alone, or "stalled". Nothing to show is nil.
func (p ProcessesPanel) paceTexts(t shared.Transfer) []string {
	pc := p.pace[t.ID]
	if t.Status != shared.StatusInProgress || pc == nil {
		return nil
	}
	if p.clock().Sub(pc.lastMove) >= paceStalledAfter {
		return []string{"stalled"}
	}
	if pc.ticks == 0 || pc.rate <= 0 {
		return nil
	}
	rate := shared.FormatSize(int64(pc.rate)) + "/s"
	if pc.ticks >= paceTicksForETA && t.Total > t.Current {
		// Seconds as a float: a rate that has decayed toward zero would overflow a Duration.
		if secs := float64(t.Total-t.Current) / pc.rate; secs <= paceMaxETA.Seconds() {
			return []string{rate + "  " + timeLeft(time.Duration(secs*float64(time.Second))), rate}
		}
	}
	return []string{rate}
}

func timeLeft(d time.Duration) string {
	secs := int(math.Round(d.Seconds()))
	if secs < 60 {
		return fmt.Sprintf("%ds", secs)
	}
	return shared.FormatDuration(time.Duration(secs) * time.Second)
}
