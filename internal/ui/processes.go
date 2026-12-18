package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MawCeron/lazyftp/internal/shared"
	"github.com/mattn/go-runewidth"
)

type ProcessesPanel struct {
	transfers []shared.Transfer
	viewport  viewport.Model

	pace map[int64]*pace
	// now is replaced in tests; nil is time.Now.
	now func() time.Time
}

func NewProcessesPanel() ProcessesPanel {
	return ProcessesPanel{viewport: viewport.New()}
}

func (p ProcessesPanel) AddTransfer(t shared.Transfer) ProcessesPanel {
	p.transfers = append(p.transfers, t)
	if t.Status == shared.StatusInProgress {
		p = p.startPace(t.ID, t.Current)
	}
	return p.refreshViewport()
}

func (p ProcessesPanel) UpdateTransfer(id int64, current int64) ProcessesPanel {
	for i, t := range p.transfers {
		if t.ID == id {
			p.transfers[i].Current = current
			if t.Status == shared.StatusQueued {
				p.transfers[i].Status = shared.StatusInProgress
				p = p.startPace(id, 0)
			}
			if pc := p.pace[id]; pc != nil && current > t.Current {
				pc.lastMove = p.clock()
			}
			if current >= t.Total && t.Total > 0 {
				p.transfers[i].Status = shared.StatusDone
			}
			break
		}
	}
	return p.refreshViewport()
}

func (p ProcessesPanel) MarkError(id int64) ProcessesPanel {
	for i, t := range p.transfers {
		if t.ID == id {
			p.transfers[i].Status = shared.StatusError
			break
		}
	}
	return p.refreshViewport()
}

func (p ProcessesPanel) MarkCancelled(id int64) ProcessesPanel {
	for i, t := range p.transfers {
		if t.ID == id {
			p.transfers[i].Status = shared.StatusCancelled
			break
		}
	}
	return p.refreshViewport()
}

// MarkDone is the authoritative completion signal: UpdateTransfer's
// current>=Total check can't fire for a 0-byte file (Total is 0), so a
// transfer that finishes without ever tripping it would otherwise sit at
// "in progress" for the rest of the session.
func (p ProcessesPanel) MarkDone(id int64) ProcessesPanel {
	for i, t := range p.transfers {
		if t.ID == id {
			p.transfers[i].Current = t.Total
			p.transfers[i].Status = shared.StatusDone
			break
		}
	}
	return p.refreshViewport()
}

// refreshViewport re-renders the transfer list into the viewport, following
// the newest entry down only if the view was already caught up -- the same
// rule LogPanel's Add uses, so reading an in-progress transfer's history
// isn't yanked away by the next progress tick.
func (p ProcessesPanel) refreshViewport() ProcessesPanel {
	atBottom := p.viewport.AtBottom()
	p.viewport.SetContent(p.renderTransfers())
	if atBottom {
		p.viewport.GotoBottom()
	}
	return p
}

// SetSize persists the viewport's dimensions; see LogPanel.SetSize for why
// that has to be explicit rather than computed fresh in View.
func (p ProcessesPanel) SetSize(width, height int) ProcessesPanel {
	innerWidth := borderInteriorWidth(width)
	if innerWidth < 1 {
		innerWidth = 1
	}
	contentHeight := height - 2
	if contentHeight < 1 {
		contentHeight = 1
	}
	p.viewport.SetWidth(innerWidth)
	p.viewport.SetHeight(contentHeight)
	p.viewport.SetContent(p.renderTransfers())
	return p
}

// UpdateFocused scrolls the viewport. Only called while Processes has focus;
// Update below always runs so progress keeps arriving regardless of focus.
func (p ProcessesPanel) UpdateFocused(msg tea.Msg) (ProcessesPanel, tea.Cmd) {
	var cmd tea.Cmd
	p.viewport, cmd = p.viewport.Update(msg)
	return p, cmd
}

func (p ProcessesPanel) Update(msg tea.Msg) (ProcessesPanel, tea.Cmd) {
	switch msg := msg.(type) {
	case shared.TransferStartMsg:
		return p.AddTransfer(msg.Transfer), nil
	case shared.TransferProgressMsg:
		return p.UpdateTransfer(msg.ID, msg.Current), nil
	case shared.TransferErrorMsg:
		return p.MarkError(msg.ID), nil
	}
	return p, nil
}

func (p ProcessesPanel) View(width, height int, active bool) string {
	borderColor := colorBorder
	if active {
		borderColor = colorAccent
	}
	return borderWithTitle(p.viewport.View(), processesTitle(p.transfers, width-5), width, height, borderColor)
}

func (p ProcessesPanel) renderTransfers() string {
	if len(p.transfers) == 0 {
		return lipgloss.NewStyle().Foreground(colorMuted).Render("  (no transfers)")
	}
	innerWidth := p.viewport.Width()
	rows := make([]string, len(p.transfers))
	for i, t := range p.transfers {
		rows[i] = renderTransfer(t, p.paceTexts(t), innerWidth)
	}
	return strings.Join(rows, "\n")
}

// renderTransfer draws a row. pace lists ways to write its rate, longest first;
// the first that leaves the bar 8 cells is shown, and none if none does.
func renderTransfer(t shared.Transfer, pace []string, width int) string {
	dirSymbol := iconUpload()
	if t.Direction == shared.DirectionDownload {
		dirSymbol = iconDownload()
	}

	maxName := 20
	name := runewidth.Truncate(printable(t.Filename), maxName, "...")
	name = runewidth.FillRight(name, maxName)

	extra := ""
	for _, text := range pace {
		if width-maxName-12-(runewidth.StringWidth(text)+2) >= 8 {
			extra = text
			break
		}
	}
	barWidth := width - maxName - 12
	if extra != "" {
		barWidth -= runewidth.StringWidth(extra) + 2
	}
	if barWidth < 4 {
		barWidth = 4
	}

	progress := t.Progress()
	filled := int(float64(barWidth) * progress)
	if filled < 0 {
		filled = 0
	}
	if filled > barWidth {
		filled = barWidth
	}

	bar := "[" + strings.Repeat("█", filled) +
		strings.Repeat("░", barWidth-filled) + "]"

	suffix := fmt.Sprintf(" %d%%  %s", int(progress*100), dirSymbol)
	switch t.Status {
	case shared.StatusDone:
		suffix = " " + iconDone()
		bar = lipgloss.NewStyle().Foreground(colorSuccess).Render(bar)
	case shared.StatusError:
		suffix = " " + iconError()
		bar = lipgloss.NewStyle().Foreground(colorError).Render(bar)
	case shared.StatusCancelled:
		suffix = " cancelled"
		bar = lipgloss.NewStyle().Foreground(colorMuted).Render(bar)
	case shared.StatusQueued:
		suffix = " queued"
		bar = lipgloss.NewStyle().Foreground(colorMuted).Render(bar)
	}

	if extra != "" {
		style := lipgloss.NewStyle().Foreground(colorMuted)
		if extra == "stalled" {
			style = lipgloss.NewStyle().Foreground(colorError)
		}
		suffix += "  " + style.Render(extra)
	}

	return fmt.Sprintf("  %s %s%s\n", name, bar, suffix)
}

// processesTitle is the panel's border title: how many transfers are done out
// of all that are listed, and how many failed. Cancelled rows are not counted.
// What does not fit in maxWidth is dropped, from the end.
func processesTitle(rows []shared.Transfer, maxWidth int) string {
	var total, done, failed int
	for _, t := range rows {
		switch t.Status {
		case shared.StatusCancelled:
			continue
		case shared.StatusDone:
			done++
		case shared.StatusError:
			failed++
		}
		total++
	}
	if total == 0 {
		return "Processes"
	}
	figures := fmt.Sprintf("Processes · %d/%d", done, total)
	forms := []string{figures + " done"}
	if failed > 0 {
		forms = []string{
			figures + " done" + fmt.Sprintf(" · %d failed", failed),
			figures + fmt.Sprintf(" · %d failed", failed),
		}
	}
	forms = append(forms, figures, "Processes")
	for _, f := range forms {
		if runewidth.StringWidth(f) <= maxWidth {
			return f
		}
	}
	return "Processes"
}
