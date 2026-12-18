package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/MawCeron/lazyftp/internal/shared"
)

const mib = 1 << 20

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

// pacedPanel is a panel on a fake clock with one running row of total bytes.
func pacedPanel(total int64) (ProcessesPanel, *fakeClock) {
	clock := &fakeClock{t: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}
	p := NewProcessesPanel()
	p.now = clock.Now
	p = p.AddTransfer(shared.Transfer{ID: 1, Filename: "big.iso", Total: total, Status: shared.StatusInProgress})
	return p, clock
}

// step moves the row to current bytes after d, then ticks.
func step(p ProcessesPanel, c *fakeClock, d time.Duration, current int64) ProcessesPanel {
	c.advance(d)
	p, _ = p.Update(shared.TransferProgressMsg{ID: 1, Filename: "big.iso", Current: current})
	return p.Tick()
}

func TestTheRateIsTheBytesSinceTheLastTick(t *testing.T) {
	p, clock := pacedPanel(10 * mib)

	p = step(p, clock, time.Second, 2*mib)

	if got, want := p.paceTexts(p.transfers[0]), []string{"2.0 MB/s"}; !slices.Equal(got, want) {
		t.Errorf("pace = %q, want %q", got, want)
	}
}

func TestTheRateIsSmoothed(t *testing.T) {
	p, clock := pacedPanel(10 * mib)
	p = step(p, clock, time.Second, 2*mib)

	p = step(p, clock, time.Second, 2*mib)

	if got, want := p.paceTexts(p.transfers[0]), []string{"1.4 MB/s"}; !slices.Equal(got, want) {
		t.Errorf("pace = %q, want %q", got, want)
	}
}

func TestTheTimeLeftWaitsForThreeTicks(t *testing.T) {
	p, clock := pacedPanel(10 * mib)
	for i := int64(1); i <= 2; i++ {
		p = step(p, clock, time.Second, i*mib)
		if got := p.paceTexts(p.transfers[0]); len(got) != 1 {
			t.Fatalf("after tick %d: %q, want the rate alone", i, got)
		}
	}

	p = step(p, clock, time.Second, 3*mib)

	if got, want := p.paceTexts(p.transfers[0]), []string{"1.0 MB/s  7s", "1.0 MB/s"}; !slices.Equal(got, want) {
		t.Errorf("pace = %q, want %q", got, want)
	}
}

func TestATransferWithNoBytesForFiveSecondsIsStalled(t *testing.T) {
	p, clock := pacedPanel(10 * mib)

	clock.advance(4900 * time.Millisecond)
	if got := p.paceTexts(p.transfers[0]); got != nil {
		t.Errorf("at 4.9 s: %q, want nothing", got)
	}
	clock.advance(100 * time.Millisecond)
	if got, want := p.paceTexts(p.transfers[0]), []string{"stalled"}; !slices.Equal(got, want) {
		t.Errorf("at 5 s: %q, want %q", got, want)
	}

	p = step(p, clock, time.Second, mib)
	if got := p.paceTexts(p.transfers[0]); len(got) == 0 || got[0] == "stalled" {
		t.Errorf("after bytes arrived: %q, want the rate back", got)
	}
}

func TestAnUnknownTotalShowsNoTimeLeft(t *testing.T) {
	p, clock := pacedPanel(0)
	for i := int64(1); i <= 4; i++ {
		p = step(p, clock, time.Second, i*mib)
	}

	if got, want := p.paceTexts(p.transfers[0]), []string{"1.0 MB/s"}; !slices.Equal(got, want) {
		t.Errorf("pace = %q, want %q", got, want)
	}

	idle, clock := pacedPanel(10 * mib)
	clock.advance(time.Second)
	idle = idle.Tick()
	if got := idle.paceTexts(idle.transfers[0]); got != nil {
		t.Errorf("a rate of zero shows %q, want nothing", got)
	}
}

func TestQueuedAndFinishedRowsShowNoPace(t *testing.T) {
	p, clock := pacedPanel(10 * mib)
	p = step(p, clock, time.Second, 2*mib)
	for _, status := range []shared.TransferStatus{shared.StatusQueued, shared.StatusDone, shared.StatusError, shared.StatusCancelled} {
		row := p.transfers[0]
		row.Status = status
		if got := p.paceTexts(row); got != nil {
			t.Errorf("status %v shows %q", status, got)
		}
	}
}

func TestRunningIsTrueOnlyWhileARowIsInProgress(t *testing.T) {
	p, _ := pacedPanel(10 * mib)
	if !p.running() {
		t.Fatal("a row in progress is not running")
	}
	p = p.MarkDone(1)
	if p.running() {
		t.Fatal("a finished row still counts as running")
	}
	if NewProcessesPanel().running() {
		t.Fatal("an empty panel is running")
	}
}

func cells(row string) int {
	return strings.Count(row, "█") + strings.Count(row, "░")
}

func TestARowShowsItsRateAfterItsPercentage(t *testing.T) {
	p, clock := pacedPanel(10 * mib)
	p = step(p, clock, time.Second, 2*mib).SetSize(80, 10)

	row := p.renderTransfers()

	if i, j := strings.Index(row, "%"), strings.Index(row, "2.0 MB/s"); i < 0 || j < i {
		t.Errorf("the rate does not follow the percentage: %q", row)
	}
}

func TestAStalledRowSaysSo(t *testing.T) {
	p, clock := pacedPanel(10 * mib)
	clock.advance(5 * time.Second)

	if row := p.SetSize(80, 10).renderTransfers(); !strings.Contains(row, "stalled") {
		t.Errorf("a stalled row does not say so: %q", row)
	}
}

func TestTheTimeIsDroppedBeforeTheRateWhenTheRowIsNarrow(t *testing.T) {
	running := shared.Transfer{ID: 1, Filename: "big.iso", Total: 100, Current: 40, Status: shared.StatusInProgress}
	both := []string{"4.2 MB/s  1m 20s", "4.2 MB/s"}

	if row := renderTransfer(running, both, 60); !strings.Contains(row, "1m 20s") || cells(row) < 8 {
		t.Errorf("at 60 the row should carry both and keep 8 cells of bar: %q", row)
	}
	if row := renderTransfer(running, both, 55); strings.Contains(row, "1m 20s") || !strings.Contains(row, "4.2 MB/s") || cells(row) < 8 {
		t.Errorf("at 55 the time should go and the rate stay: %q", row)
	}
	for _, width := range []int{20, 30, 40, 45} {
		if row, plain := renderTransfer(running, both, width), renderTransfer(running, nil, width); row != plain {
			t.Errorf("at %d the pace should be dropped: %q", width, row)
		}
	}
}

func start(a App, id int64) (App, tea.Cmd) {
	m, cmd := a.Update(shared.TransferStartMsg{Transfer: shared.Transfer{ID: id, Filename: "big.iso", Total: 10, Status: shared.StatusInProgress}})
	return m.(App), cmd
}

func tick(a App) (App, tea.Cmd) {
	m, cmd := a.Update(paceTickMsg{})
	return m.(App), cmd
}

func TestTheFirstRunningRowArmsTheTick(t *testing.T) {
	a := NewApp(nil, false, nil, "dev", false)

	a, cmd := start(a, 1)

	if !a.pacing || cmd == nil {
		t.Fatalf("pacing = %v, cmd = %v; want the tick armed", a.pacing, cmd)
	}
}

func TestTheTickRearmsWhileARowRuns(t *testing.T) {
	a, _ := start(NewApp(nil, false, nil, "dev", false), 1)

	a, cmd := tick(a)

	if !a.pacing || cmd == nil {
		t.Fatalf("pacing = %v, cmd = %v; want the tick to go on", a.pacing, cmd)
	}
}

func TestTheTickStopsWhenNothingRuns(t *testing.T) {
	a, _ := start(NewApp(nil, false, nil, "dev", false), 1)
	m, _ := a.Update(shared.TransferDoneMsg{ID: 1, Filename: "big.iso"})

	a, cmd := tick(m.(App))

	if a.pacing || cmd != nil {
		t.Fatalf("pacing = %v, cmd = %v; want the tick stopped", a.pacing, cmd)
	}
	a, cmd = start(a, 2)
	if !a.pacing || cmd == nil {
		t.Fatalf("a later transfer did not arm the tick again")
	}
}

func TestATransferThatResumesAfterALongStallShowsNoNonsenseTime(t *testing.T) {
	p, clock := pacedPanel(10 << 30)
	p = step(p, clock, time.Second, mib)
	for range 60 {
		p = step(p, clock, time.Second, mib)
	}

	p = step(p, clock, 0, 2*mib)
	p.now = clock.Now
	p, _ = p.Update(shared.TransferProgressMsg{ID: 1, Filename: "big.iso", Current: 3 * mib})

	for _, text := range p.paceTexts(p.transfers[0]) {
		if strings.Contains(text, "-") {
			t.Errorf("pace text %q is nonsense", text)
		}
	}
	if got := p.paceTexts(p.transfers[0]); len(got) != 1 {
		t.Errorf("pace = %q, want the rate alone when the time left is beyond reckoning", got)
	}
}
