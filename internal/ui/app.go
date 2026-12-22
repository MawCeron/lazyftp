package ui

import (
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MawCeron/lazyftp/internal/client"
	"github.com/MawCeron/lazyftp/internal/config"
	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/shared"
	"github.com/MawCeron/lazyftp/internal/theme"
	"github.com/MawCeron/lazyftp/internal/transfer"
)

type focus int

const (
	focusLocal focus = iota
	focusRemote
	focusLog
	focusProcesses
	focusConnectionBar
)

type App struct {
	width      int
	height     int
	focus      focus
	helpOpen   bool
	helpOffset int

	fileInfoOpen bool
	fileInfoFile model.FileInfo

	cancelling *cancelDialog
	quit       *quitDialog
	// leftover is what quitting may have left behind, for main to report.
	leftover   []string
	enqueueing *conflictDialog
	// conflicts are the jobs' questions, asked one at a time, oldest first.
	conflicts []transfer.ConflictMsg
	// conflictAll is the "apply to the rest of this folder" box of the
	// question on screen.
	conflictAll bool

	hostKey *hostKeyPromptMsg

	cfg     config.Config
	cfgPath string

	history     []config.Connection
	historyPath string

	// pendingPath is where unfinished transfers are written, and connServer
	// is the server they belong to.
	pendingPath string
	connServer  config.Connection
	pending     *pendingDialog

	// pendingRecorded is set once the unfinished jobs are in the file, so a
	// later way out does not write them again.
	pendingRecorded bool

	client  client.Client
	manager *transfer.Manager
	program func() *tea.Program

	connBar   ConnectionBar
	local     Panel
	remote    Panel
	processes ProcessesPanel
	// pacing is whether the one-second tick that refreshes the transfer rates
	// is scheduled. It runs only while a row is in progress.
	pacing bool
	log    LogPanel

	connected    bool
	connUser     string
	connAddr     string
	connProtocol client.Protocol

	connecting   bool
	connectSeq   int
	connectStart time.Time
	spinner      spinner.Model
	verbose      bool
	protoLog     *shared.LineBuffer

	version       string
	highlightDiff bool

	themeResolved bool
	// themeFixed stops asking the terminal what its background is: a theme
	// that names one has already said which palette it wants.
	themeFixed bool
	// themeOnce is a theme that names a background in both palettes: the
	// terminal is asked once to choose between them, and never again, since
	// our own background change would otherwise feed back into the answer.
	themeOnce bool

	autoConnect bool
}

// seq identifies the attempt, so an abandoned one's result can be dropped.
type connectedMsg struct {
	seq      int
	client   client.Client
	host     string
	port     int
	identity string
	addr     string
	user     string
	protocol client.Protocol

	// dir is where the Remote panel opens; note is what the Log says when the
	// server could not tell and dir is the root.
	dir, note string
}

// reply is buffered so answering never blocks the update loop.
type hostKeyPromptMsg struct {
	host, keyType, fingerprint string
	reply                      chan bool
}

// sessionMsg reports what the SFTP client did about a dropped session: nil err
// means it was reopened.
type sessionMsg struct {
	client client.Client
	err    error
}

type connectFailedMsg struct {
	seq int
	err error
}

func startDir() string {
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return "/"
}

func NewApp(p func() *tea.Program, verbose bool, logFile io.Writer, version string, highlightDiff bool) App {
	app := App{
		focus:         focusConnectionBar,
		connBar:       NewConnectionBar(),
		local:         NewPanel("Local", true),
		remote:        NewPanel("Remote", false),
		processes:     NewProcessesPanel(),
		log:           NewLogPanel(logFile),
		spinner:       spinner.New(spinner.WithSpinner(spinner.Dot)),
		program:       p,
		verbose:       verbose,
		version:       version,
		highlightDiff: highlightDiff,
	}
	app.local.path = startDir()
	return app
}

// drainProtoLog moves buffered protocol lines into the log panel. It is called
// once the update loop is free, never from inside a blocking call.
func (a App) drainProtoLog() App {
	if a.protoLog == nil {
		return a
	}
	for _, line := range a.protoLog.Drain() {
		a.log = a.log.Add(line, LogVerbose)
	}
	return a
}

func (a App) Init() tea.Cmd {
	var connect tea.Cmd
	if a.autoConnect {
		connect = a.connBar.connect()
	}
	return tea.Batch(append(a.detectionCmds(), loadLocalDir(a.local.path), connect)...)
}

// detectionCmds is everything that finds out the terminal's light/dark mode.
func (a App) detectionCmds() []tea.Cmd {
	if a.themeFixed {
		return nil
	}
	cmds := []tea.Cmd{tea.RequestBackgroundColor, themeFallbackTimeout()}
	if !a.themeOnce {
		cmds = append(cmds, themePollTick())
	}
	return cmds
}

// themeFallbackTimeout guards tea.RequestBackgroundColor: bubbletea sends the
// OSC 11 query fire-and-forget, with no timeout of its own, so a terminal or
// multiplexer that never answers (common enough over tmux/SSH) would
// otherwise leave the theme silently stuck on its dark static default
// forever. If BackgroundColorMsg hasn't resolved it within this window, fall
// back to dark explicitly instead of relying on that coincidence.
const themeFallbackDelay = 300 * time.Millisecond

type themeFallbackMsg struct{}

func themeFallbackTimeout() tea.Cmd {
	return tea.Tick(themeFallbackDelay, func(time.Time) tea.Msg {
		return themeFallbackMsg{}
	})
}

// themePollTick drives live theme switching: no terminal we can rely on
// pushes a notification when the user flips their light/dark setting mid
// session (the one extension that would, DECSET 2031, has no public
// bubbletea API to enable and is barely implemented in the wild), so this
// re-asks on a short interval instead, self-rescheduling the same way the
// connecting spinner does. 200ms reads as instant and costs a few bytes each
// way -- less traffic than the spinner already generates at 100ms while
// connecting, just held open for the life of the session instead of one
// transient state.
const themePollInterval = 200 * time.Millisecond

type themePollMsg struct{}

func themePollTick() tea.Cmd {
	return tea.Tick(themePollInterval, func(time.Time) tea.Msg {
		return themePollMsg{}
	})
}

const (
	minWidth  = 60 // below this (or minHeight), show a "too small" message instead
	minHeight = 20

	standardBreakpoint = 80 // below this: single file panel, Tab-switched
)

// tooSmall guards the floor: below it nothing else is safe to lay out.
func (a App) tooSmall() bool {
	return a.width < minWidth || a.height < minHeight
}

// narrow is true below the standard 80-column floor, where two file panels
// side by side would be too cramped to be useful. Below it, only the
// focused panel renders, full width, switched with the same Tab that
// already cycles focus.
func (a App) narrow() bool {
	return a.width < standardBreakpoint
}

// focusedPanel is the file panel that has the focus, or nil when something else
// does. It is only read from: a is a copy.
func (a App) focusedPanel() *Panel {
	switch a.focus {
	case focusLocal:
		return &a.local
	case focusRemote:
		return &a.remote
	}
	return nil
}

func (a App) panelWidth() int {
	if a.narrow() {
		return a.width
	}
	return a.width / 2
}

const (
	panelMinHeight  = 8 // Local/Remote's own floor
	bottomMinHeight = 8 // Processes+Log's own floor

	// Below this, every extra row goes to Local/Remote -- they do the actual
	// work, Processes and Log are placeholder text ("no transfers", "no
	// logs") in the common idle case. Past it, extra height is split with
	// the bottom panels too, so a tall terminal doesn't leave them pinned at
	// their floor forever. ([#70](https://github.com/MawCeron/lazyftp/issues/70))
	panelComfortHeight = 20
)

func (a App) heights() (statusH, panelH, bottomH int) {
	statusH = 1 // connection status line
	hintsH := 1
	avail := a.height - statusH - hintsH

	panelH = avail - bottomMinHeight
	if panelH < panelMinHeight {
		panelH = panelMinHeight
	}
	if panelH > panelComfortHeight {
		extra := panelH - panelComfortHeight
		panelH = panelComfortHeight + extra/2
	}

	bottomH = avail - panelH
	if bottomH < bottomMinHeight {
		bottomH = bottomMinHeight
	}
	return
}

// bottomPanelHeight is how tall Processes and Log each render: split when
// stacked in narrow mode, shared in full when side by side. LogPanel needs
// this figure kept in sync via SetSize -- unlike Processes, it persists a
// viewport whose height math (AtBottom, in particular) goes stale otherwise.
func (a App) bottomPanelHeight(bottomH int) int {
	if !a.narrow() {
		return bottomH
	}
	h := bottomH / 2
	if h < 4 {
		h = 4
	}
	return h
}

func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	a = a.drainProtoLog()
	a = a.refreshCancelDialog()
	a = a.refreshConflicts()
	a = a.refreshQuitDialog()

	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height
		_, panelH, bottomH := a.heights()
		panelW := a.panelWidth()
		a.local = a.local.SetSize(panelW, panelH)
		a.remote = a.remote.SetSize(panelW, panelH)
		a.log = a.log.SetSize(panelW, a.bottomPanelHeight(bottomH))
		a.processes = a.processes.SetSize(panelW, a.bottomPanelHeight(bottomH))
		return a, nil

	case tea.BackgroundColorMsg:
		if a.themeFixed {
			return a, nil
		}
		a.themeResolved = true
		before := logColors()
		SetTheme(msg.IsDark())
		if logColors() != before {
			a.log = a.log.Repaint()
		}
		a.themeFixed = a.themeOnce
		return a, nil

	case quitReadyMsg:
		a, cmd := a.quitNow()
		a.leftover = msg.leftover
		return a, cmd

	case themeFallbackMsg:
		if !a.themeFixed && !a.themeResolved {
			a.themeResolved = true
			before := logColors()
			SetTheme(true)
			if logColors() != before {
				a.log = a.log.Repaint()
			}
		}
		return a, nil

	case themePollMsg:
		if a.themeFixed {
			return a, nil
		}
		return a, tea.Batch(tea.RequestBackgroundColor, themePollTick())

	case tea.KeyPressMsg:
		// Ctrl+C must always quit cleanly, from every focus state -- unlike
		// "q", it's a control chord that a text field would never receive as
		// literal input.
		if msg.String() == "ctrl+c" {
			if a.quit != nil {
				return a.quitNow()
			}
			return a.askToQuit()
		}

		if a.quit != nil {
			return a.updateQuitDialog(msg)
		}

		if a.pending != nil {
			return a.answerPending(msg)
		}

		// The host key question holds the connection attempt open, so nothing
		// else may take the keyboard until it is answered.
		if a.hostKey != nil {
			switch {
			case key.Matches(msg, keyHostKeyTrust):
				a.hostKey.reply <- true
				a.hostKey = nil
			case key.Matches(msg, keyHostKeyReject):
				a.hostKey.reply <- false
				a.hostKey = nil
			}
			return a, nil
		}

		// The help screen is modal: while it's open, every key either closes
		// it or is swallowed, same as the connection dialog owning the
		// keyboard while it has focus.
		if a.helpOpen {
			up, down, pageUp, pageDown := scrollKeys()
			_, panelH, bottomH := a.heights()
			canvasH := panelH + bottomH
			page := max(1, canvasH-2)

			switch {
			case key.Matches(msg, keyEsc) || key.Matches(msg, keyHelp):
				a.helpOpen = false
			case key.Matches(msg, up):
				a.helpOffset--
			case key.Matches(msg, down):
				a.helpOffset++
			case key.Matches(msg, pageUp):
				a.helpOffset -= page
			case key.Matches(msg, pageDown):
				a.helpOffset += page
			}
			a.helpOffset = max(0, min(a.helpOffset, helpScrollMax(a.width, canvasH)))
			return a, nil
		}

		// Same modal treatment as the help screen -- only Esc closes it.
		if a.fileInfoOpen {
			if key.Matches(msg, keyEsc) {
				a.fileInfoOpen = false
			}
			return a, nil
		}

		if a.cancelling != nil {
			return a.updateCancelDialog(msg), nil
		}
		if a.enqueueing != nil {
			return a.updateConflictDialog(msg), nil
		}
		if len(a.conflicts) > 0 {
			return a.answerConflict(msg), nil
		}

		// A panel's own jump-to-path input, its new-directory input, its
		// rename input, its delete confirmation, and a filter query being
		// typed are all modal in the same way: while any is focused, global
		// bindings must not steal keystrokes that input would otherwise
		// receive (a bare "q" is a perfectly normal path, directory, or file
		// name character, and just as valid in a filter query).
		panel := a.focusedPanel()
		jumping := panel != nil && (panel.jumping || panel.creatingDir || panel.renaming || panel.chmodding || panel.deleting)
		// While a filter query is being typed, keys must reach it, or a "q" or a
		// "U" in the query would fire that action instead.
		filtering := panel != nil && panel.Filtering()
		// Esc has to reach the panel while a filter is typed or applied, so the
		// list's own keymap can cancel or clear it (#31).
		hasFilter := panel != nil && panel.HasFilter()

		// q/Q quits except where a literal "q" needs to reach a text field
		// instead: a jump-to-path input, a filter query being typed, or the
		// connection bar focused on Host/User/Pass. Protocol and Port take no
		// free text -- letters never reach Port's input at all -- so both
		// have nothing to lose.
		connBarTypingText := a.focus == focusConnectionBar &&
			(a.connBar.mode != modeForm ||
				a.connBar.focused != fieldProtocol && a.connBar.focused != fieldPort)
		if key.Matches(msg, keyQuit) && !jumping && !filtering && !connBarTypingText {
			return a.askToQuit()
		}

		if a.focus != focusConnectionBar && !jumping && !filtering {
			switch {
			case key.Matches(msg, keyHelp):
				a.helpOpen, a.helpOffset = true, 0
				return a, nil

			case key.Matches(msg, keyUpload):
				return a.handleDirectTransfer("Local", a.local.markedFiles())

			case key.Matches(msg, keyDownload):
				return a.handleDirectTransfer("Remote", a.remote.markedFiles())

			case key.Matches(msg, keyCancelTransfers):
				return a.openCancelDialog(), nil
			}
		}

		switch {
		case key.Matches(msg, keyConnect):
			a.focus = focusConnectionBar
			return a, nil
		case key.Matches(msg, keyDisconnect) && a.connected && !jumping && !filtering:
			return a.handleDisconnect()
		// Tab stays within whichever group has focus -- Local/Remote or
		// Log/Processes; Shift+Tab is what moves between the two groups.
		// Tab alone used to be reversible on its own when there were only
		// two panels total; once Log joined the cycle that stopped being
		// true, which is what this group split restores.
		case key.Matches(msg, keySwitch):
			// Guarded the same way as the global block above: while the
			// focused panel is capturing filter input (or jumping), Tab must
			// reach the list rather than switch focus, or the panel left
			// behind stays stuck in an unfinished filter/jump that swallows
			// its other keys until someone tabs back to finish or cancel it.
			if a.focus != focusConnectionBar && !jumping && !filtering {
				switch a.focus {
				case focusLocal:
					a.focus = focusRemote
				case focusRemote:
					a.focus = focusLocal
				case focusLog:
					a.focus = focusProcesses
				case focusProcesses:
					a.focus = focusLog
				}
				return a, nil
			}
		case key.Matches(msg, keySwitchZone):
			if a.focus != focusConnectionBar && !jumping && !filtering {
				switch a.focus {
				case focusLocal, focusRemote:
					a.focus = focusProcesses
				default:
					a.focus = focusLocal
				}
				return a, nil
			}
		case key.Matches(msg, keyEsc):
			if a.connecting {
				// Neither client takes a context, so the attempt is let go of
				// rather than cancelled: it ends on its own timeout.
				a.connectSeq++
				a.connecting = false
				a.log = a.log.Add("Connection attempt abandoned", LogInfo)
				return a, nil
			}
			if a.focus == focusConnectionBar && a.connBar.mode == modeForm {
				a.focus = focusLocal
				return a, nil
			}
			if !jumping && !hasFilter && a.focus != focusConnectionBar {
				return a, nil
			}
			// jumping, or a filter is typing or applied: fall through so the
			// panel's own Update closes/cancels/clears whichever it is.
		}

	case ConnectMsg:
		return a.handleConnect(msg)

	case spinner.TickMsg:
		// Ticking stops by not asking for the next one.
		if !a.connecting {
			return a, nil
		}
		a.spinner, cmd = a.spinner.Update(msg)
		return a, cmd

	case sessionMsg:
		return a.handleSession(msg)

	case saveFavoriteMsg:
		return a.handleSaveFavorite(msg)

	case deleteFavoriteMsg:
		return a.handleDeleteFavorite(msg)

	case hostKeyPromptMsg:
		a.hostKey = &msg
		return a, nil

	case transfer.ConflictMsg:
		a.conflicts = append(a.conflicts, msg)
		return a, nil

	case connectedMsg:
		return a.handleConnected(msg)

	case connectFailedMsg:
		return a.handleConnectFailed(msg)

	case NavigateMsg:
		return a.handleNavigate(msg)

	case mkdirMsg:
		return a.handleMkdir(msg)

	case renameMsg:
		return a.handleRename(msg)

	case deleteMsg:
		return a.handleDelete(msg)

	case chmodMsg:
		return a.handleChmod(msg)

	case chmodDoneMsg:
		return a.handleChmodDone(msg)

	case deleteDoneMsg:
		return a.handleDeleteDone(msg)

	case opDoneMsg:
		a.log = a.log.Add(msg.Message, LogSuccess)
		return a.handleNavigate(NavigateMsg{Panel: msg.Panel, Path: msg.ReloadPath})

	case showFileInfoMsg:
		a.fileInfoOpen = true
		a.fileInfoFile = msg.File
		return a, nil

	case TransferMsg:
		return a.handleTransfer(msg)

	case LocalDirLoadedMsg:
		var filterCmd tea.Cmd
		a.local, filterCmd = a.local.WithFiles(msg.Files, msg.Path)
		_, panelH, _ := a.heights()
		a.local = a.local.SetSize(a.panelWidth(), panelH)
		return a, filterCmd

	case RemoteDirLoadedMsg:
		if !a.connected {
			return a, nil
		}
		var filterCmd tea.Cmd
		a.remote, filterCmd = a.remote.WithFiles(msg.Files, msg.Path)
		_, panelH, _ := a.heights()
		a.remote = a.remote.SetSize(a.panelWidth(), panelH)
		return a, filterCmd

	case TransferDoneMsg:
		return a.handleTransferDone(msg)

	case shared.TransferCancelledMsg:
		return a.handleTransferCancelled(msg)

	case paceTickMsg:
		a.processes = a.processes.Tick()
		a.pacing = a.processes.running()
		if !a.pacing {
			return a, nil
		}
		return a, paceTick()
	}

	a.processes, _ = a.processes.Update(msg)
	var arm tea.Cmd
	if !a.pacing && a.processes.running() {
		a.pacing = true
		arm = paceTick()
	}
	a.log, _ = a.log.Update(msg)

	switch a.focus {
	case focusConnectionBar:
		a.connBar, cmd = a.connBar.Update(msg)
	case focusLocal:
		a.local, cmd = a.local.Update(msg)
	case focusRemote:
		a.remote, cmd = a.remote.Update(msg)
	case focusLog:
		a.log, cmd = a.log.UpdateFocused(msg)
	case focusProcesses:
		a.processes, cmd = a.processes.UpdateFocused(msg)
	}

	return a, tea.Batch(cmd, arm)
}

func (a App) View() tea.View {
	v := tea.NewView(a.render())
	v.AltScreen = true
	v.BackgroundColor = terminalBackground()
	return v
}

func (a App) render() string {
	if a.width == 0 {
		return "Loading..."
	}
	if a.tooSmall() {
		return a.tooSmallView()
	}

	_, panelH, bottomH := a.heights()
	panelW := a.panelWidth()

	status := a.statusLine()
	hints := a.hintsView()

	// The connection dialog and the help screen are both fixed-size overlays,
	// not a mode any panel needs to stay visible under: blanking them avoids
	// the overlay cutting their text off mid-word wherever it overlaps.
	if a.focus == focusConnectionBar || a.helpOpen {
		base := lipgloss.JoinVertical(lipgloss.Left, status, blankArea(a.width, panelH), blankArea(a.width, bottomH), hints)
		// A connection waits on this question, and the dialog is where every
		// connection starts, so it has to win over the dialog.
		if a.quit != nil {
			return a.withOverlay(base, a.quit.View(a.width))
		}
		if a.hostKey != nil {
			return a.withOverlay(base, hostKeyView(*a.hostKey, a.width))
		}
		if len(a.conflicts) > 0 && !a.helpOpen {
			return a.withOverlay(base, conflictPromptView(a.conflicts[0], a.conflictAll, a.width))
		}
		if a.helpOpen {
			// Capped to the blank canvas itself (panelH+bottomH), not the
			// full height: the status line above it and the hints below
			// are not part of that canvas and must stay clear.
			return a.withOverlay(base, helpScreenView(a.width, panelH+bottomH, a.helpOffset))
		}
		return a.withOverlay(base, a.connBar.View(a.width))
	}

	// Both fields nil unless --highlight-diff is on: Panel.View treats that
	// as "the flag is off" and drops the indicator column entirely rather
	// than reserving a permanently blank one nobody asked for.
	var localDiff, remoteDiff diffMarks
	if a.highlightDiff {
		localDiff = diffMarks{
			uniqueOnly:  uniqueNames(a.local.files, a.remote.files),
			sizeDiffers: sizeDiffers(a.local.files, a.remote.files),
		}
		remoteDiff = diffMarks{
			uniqueOnly:  uniqueNames(a.remote.files, a.local.files),
			sizeDiffers: sizeDiffers(a.remote.files, a.local.files),
		}
	}

	var panels string
	if a.narrow() {
		// Only the focused file panel renders, full width, switched with
		// the same Tab that already cycles focus between Local and Remote.
		if a.focus == focusRemote {
			panels = a.remote.View(panelW, panelH, true, remoteDiff)
		} else {
			panels = a.local.View(panelW, panelH, a.focus == focusLocal, localDiff)
		}
	} else {
		localView := a.local.View(panelW, panelH, a.focus == focusLocal, localDiff)
		remoteView := a.remote.View(panelW, panelH, a.focus == focusRemote, remoteDiff)
		panels = lipgloss.JoinHorizontal(lipgloss.Top, localView, remoteView)
	}

	logActive := a.focus == focusLog
	processesActive := a.focus == focusProcesses

	var bottom string
	if a.narrow() {
		// Side by side, Processes and Log would each get under 30 columns:
		// stack them instead, splitting the shared height budget.
		stackedH := a.bottomPanelHeight(bottomH)
		processesView := a.processes.View(panelW, stackedH, processesActive)
		logView := a.log.View(panelW, stackedH, logActive)
		bottom = lipgloss.JoinVertical(lipgloss.Left, processesView, logView)
	} else {
		processesView := a.processes.View(panelW, bottomH, processesActive)
		logView := a.log.View(panelW, bottomH, logActive)
		bottom = lipgloss.JoinHorizontal(lipgloss.Top, processesView, logView)
	}

	base := lipgloss.JoinVertical(lipgloss.Left, status, panels, bottom, hints)

	// Unlike the help screen and connection dialog, this composites straight
	// onto the real, already-rendered view instead of a blanked canvas: it's
	// a small lookup, not a mode the panels need to disappear under, so the
	// listing stays visible behind it even where the box overlaps it.
	// The quit dialog takes the keys before the pending one does, so it is the
	// one to draw.
	if a.quit != nil {
		return a.withOverlay(base, a.quit.View(a.width))
	}
	if a.pending != nil {
		return a.withOverlay(base, a.pending.View(a.width))
	}
	if a.fileInfoOpen {
		return a.withOverlay(base, fileInfoView(a.fileInfoFile, a.width))
	}
	if a.hostKey != nil {
		return a.withOverlay(base, hostKeyView(*a.hostKey, a.width))
	}
	if a.cancelling != nil {
		return a.withOverlay(base, a.cancelling.View(a.width))
	}
	if a.enqueueing != nil {
		return a.withOverlay(base, a.enqueueing.View(a.width))
	}
	if len(a.conflicts) > 0 {
		return a.withOverlay(base, conflictPromptView(a.conflicts[0], a.conflictAll, a.width))
	}

	return base
}

// blankArea returns height blank lines, each width cells wide, so the
// connection overlay has an empty canvas to sit on instead of the panels.
func blankArea(width, height int) string {
	if height <= 0 {
		return ""
	}
	line := strings.Repeat(" ", width)
	lines := make([]string, height)
	for i := range lines {
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

func (a App) tooSmallView() string {
	msg := fmt.Sprintf("terminal too small — need at least %dx%d", minWidth, minHeight)
	return lipgloss.NewStyle().
		Width(a.width).
		Height(a.height).
		Align(lipgloss.Center, lipgloss.Center).
		Foreground(colorMuted).
		Render(msg)
}

// withOverlay floats content centered over base using lipgloss's layer
// compositor.
func (a App) withOverlay(base, overlay string) string {
	ow, oh := lipgloss.Width(overlay), lipgloss.Height(overlay)

	x, y := (a.width-ow)/2, (a.height-oh)/2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}

	bg := lipgloss.NewLayer(base)
	fg := lipgloss.NewLayer(overlay).X(x).Y(y).Z(1)
	return lipgloss.NewCompositor(bg, fg).Render()
}

// statusLine is a segmented bar, lualine/airline-style: a colored pill for
// the connection state, detail text centered in the plain space next to it,
// and a pill on the far right for the marked-file count -- visible nowhere
// else short of opening Processes or counting checkmarks by eye -- whenever
// there is one.
func (a App) statusLine() string {
	bar := lipgloss.NewStyle().Background(colorBarBg)
	detailStyle := bar.Foreground(colorMuted)

	var rightPill string
	if marked := len(a.local.markedFiles()) + len(a.remote.markedFiles()); marked > 0 {
		rightPill = pill(colorMarked, fmt.Sprintf("%d MARKED", marked))
	}

	var leftPill, detail string
	switch {
	case a.connecting:
		elapsed := time.Since(a.connectStart).Truncate(100 * time.Millisecond)
		leftPill = pill(colorAccent, a.spinner.View()+" CONNECTING")
		detail = detailStyle.Render(elapsed.String())
		if a.connProtocol == client.FTP {
			detail += detailStyle.Foreground(colorError).Render("   plain FTP: not encrypted")
		}

	case a.connected:
		who := fmt.Sprintf("%s@%s", a.connUser, a.connAddr)
		leftPill = pill(colorSuccess, a.connProtocol.String())
		detail = detailStyle.Foreground(colorPrimary).Render(who)
		// Only when there is room: the footer is capped at five keys, so the
		// status line is where this one lives.
		hinted := detail + detailStyle.Render("   Ctrl+X to disconnect")
		if lipgloss.Width(leftPill)+lipgloss.Width(hinted)+lipgloss.Width(rightPill) < a.width {
			detail = hinted
		}

	default:
		leftPill = pill(colorMuted, "OFFLINE")
		detail = detailStyle.Render("Ctrl+L to connect")
	}

	plainWidth := a.width - lipgloss.Width(leftPill) - lipgloss.Width(rightPill)
	leftPad, rightPad := centerPadding(plainWidth, lipgloss.Width(detail))
	plain := bar.Render(strings.Repeat(" ", leftPad)) + detail + bar.Render(strings.Repeat(" ", rightPad))

	return leftPill + plain + rightPill
}

// centerPadding splits the slack in a span of the given width around
// content contentWidth cells wide, clamped to zero if the content doesn't
// fit at all.
func centerPadding(width, contentWidth int) (left, right int) {
	slack := width - contentWidth
	if slack < 0 {
		return 0, 0
	}
	left = slack / 2
	return left, slack - left
}

// hintsView anchors the app's identity at the left edge, then fills the rest
// of the bar with the same bindings keys.go declares for the help screen,
// trimmed to what's actionable from here -- see footerKeyMap.ShortHelp.
// Leading with the pills means whatever renderHints doesn't use of its width
// budget (it drops a whole hint rather than show one partially) falls off
// the right edge as ordinary trailing space, not a gap stranded between two
// fixed pieces of content.
func (a App) hintsView() string {
	identity := pill(colorAccent, "lazyftp") + pill(colorMuted, a.version)
	gap := lipgloss.NewStyle().Background(colorBarBg).Render("  ")
	leadWidth := lipgloss.Width(identity) + lipgloss.Width(gap)

	var jumping, creatingDir, renaming, chmodding, deleting bool
	if p := a.focusedPanel(); p != nil {
		jumping, creatingDir, renaming, chmodding, deleting = p.jumping, p.creatingDir, p.renaming, p.chmodding, p.deleting
	}

	km := footerKeyMap{
		focus:        a.focus,
		pending:      a.pending != nil,
		quitting:     a.quit != nil,
		stopping:     a.quit != nil && a.quit.stopping,
		cancelling:   a.cancelling != nil,
		confirming:   a.cancelling != nil && a.cancelling.confirm.ID != 0,
		connecting:   a.connecting,
		helpOpen:     a.helpOpen,
		fileInfoOpen: a.fileInfoOpen,
		hostKey:      a.hostKey != nil,
		conflict:     a.conflictKeys(),
		barMode:      a.connBar.mode,
		jumping:      jumping,
		creatingDir:  creatingDir,
		renaming:     renaming,
		chmodding:    chmodding,
		deleting:     deleting,
	}
	hints := renderHints(km.ShortHelp(), a.width-leadWidth)

	return composeBar(colorBarBg, a.width, identity+gap+hints, "")
}

// renderHints lays out bindings as "key desc" pairs, hand-composed instead
// of through bubbles/help's ShortHelpView: that helper joins a rendered key
// and a rendered desc with a literal, unstyled space, which showed the
// terminal's own background right through the middle of every hint on a
// colored bar. Drops whichever trailing bindings don't fit width, with an
// ellipsis if there's room for one.
func renderHints(bindings []key.Binding, width int) string {
	bar := lipgloss.NewStyle().Background(colorBarBg)
	keyStyle := bar.Bold(true).Foreground(colorEmphasis)
	descStyle := bar.Foreground(colorMuted)
	sep := bar.Foreground(colorBorder).Render(" • ")
	sepWidth := lipgloss.Width(sep)

	var b strings.Builder
	used := 0
	for i, kb := range bindings {
		h := kb.Help()
		item := keyStyle.Render(h.Key) + bar.Render(" ") + descStyle.Render(h.Desc)
		itemWidth := lipgloss.Width(item)

		need := itemWidth
		if i > 0 {
			need += sepWidth
		}
		if used+need > width {
			if used+sepWidth+1 <= width {
				if i > 0 {
					b.WriteString(sep)
				}
				b.WriteString(descStyle.Render("…"))
			}
			break
		}

		if i > 0 {
			b.WriteString(sep)
			used += sepWidth
		}
		b.WriteString(item)
		used += itemWidth
	}
	return b.String()
}

func (a App) handleConnect(msg ConnectMsg) (App, tea.Cmd) {
	port, err := strconv.Atoi(msg.Port)
	if err != nil || port <= 0 {
		port = msg.Protocol.DefaultPort()
	}

	if a.client != nil {
		if n := a.transfersRunning(); n > 0 {
			a.log = a.log.Add(fmt.Sprintf("Not connecting elsewhere: %d transfer(s) still running on %s", n, a.connAddr), LogError)
			return a, nil
		}
		a = a.closeConnection()
	}

	// A typed nil would satisfy the io.Writer interface and be written to.
	var logger io.Writer
	if a.verbose {
		a.protoLog = &shared.LineBuffer{}
		logger = a.protoLog
	}
	c := client.New(msg.Protocol, logger)
	if s, ok := c.(interface{ SetMaxConnections(int) }); ok {
		limit, _ := a.cfg.TransferLimit()
		s.SetMaxConnections(limit)
	}
	if s, ok := c.(interface{ SetIdentityFile(string) }); ok {
		s.SetIdentityFile(strings.TrimSpace(msg.Identity))
	}
	if s, ok := c.(interface{ SetSessionNotifier(func(error)) }); ok {
		program := a.program
		s.SetSessionNotifier(func(err error) {
			if p := program(); p != nil {
				p.Send(sessionMsg{client: c, err: err})
			}
		})
	}
	if s, ok := c.(interface{ SetHostKeyPrompt(client.HostKeyPrompt) }); ok {
		program := a.program
		s.SetHostKeyPrompt(func(host, keyType, fingerprint string) bool {
			reply := make(chan bool, 1)
			program().Send(hostKeyPromptMsg{host: host, keyType: keyType, fingerprint: fingerprint, reply: reply})
			return <-reply
		})
	}
	addr := net.JoinHostPort(msg.Host, strconv.Itoa(port))

	a.connecting = true
	a.connectStart = time.Now()
	a.connectSeq++
	seq := a.connectSeq
	a.connProtocol = msg.Protocol
	a.log = a.log.Add("Connecting to "+addr+" over "+msg.Protocol.String(), LogInfo)
	if msg.Protocol == client.FTP {
		a.log = a.log.Add(plainFTPWarning, LogInfo)
	}

	attempt := func() tea.Msg {
		if err := c.Connect(msg.Host, msg.User, msg.Pass, port); err != nil {
			return connectFailedMsg{seq: seq, err: err}
		}
		dir, note := remoteStartDir(c)
		return connectedMsg{seq: seq, client: c, host: msg.Host, port: port, identity: msg.Identity, addr: addr, user: msg.User, protocol: msg.Protocol, dir: dir, note: note}
	}

	// The spinner keeps the update loop turning, which advances the elapsed time
	// and drains buffered protocol lines into the log.
	return a, tea.Batch(attempt, a.spinner.Tick)
}

func (a App) transfersRunning() int {
	if a.manager == nil {
		return 0
	}
	return a.manager.Active()
}

// closeConnection ends the current session and leaves the app OFFLINE with an
// empty remote panel, logging the outcome instead of discarding it.
func (a App) closeConnection() App {
	// Its entries belong to a connection that is gone: queueing them would
	// need one, and the file keeps them for the next.
	a.pending = nil
	if a.client == nil {
		return a
	}
	if err := a.client.Disconnect(); err != nil {
		a.log = a.log.Add("Error closing connection to "+a.connAddr+": "+err.Error(), LogError)
	} else {
		a.log = a.log.Add("Disconnected from "+a.connAddr, LogInfo)
	}

	// A job waiting on a question would wait forever without the connection.
	if a.manager != nil {
		for _, j := range a.manager.Jobs() {
			a.manager.Cancel(j.ID)
		}
	}
	a.enqueueing, a.conflicts, a.conflictAll = nil, nil, false
	a.client, a.manager, a.connected = nil, nil, false
	a.connUser, a.connAddr = "", ""

	hidden := a.remote.showHidden
	_, panelH, _ := a.heights()
	a.remote = NewPanel("Remote", false).SetSize(a.panelWidth(), panelH)
	a.remote.showHidden = hidden
	if a.focus == focusRemote {
		a.focus = focusLocal
	}
	return a
}

// A transfer still running would be left writing to a closed connection, so
// disconnecting is refused until it ends or is cancelled.
func (a App) handleDisconnect() (App, tea.Cmd) {
	if n := a.transfersRunning(); n > 0 {
		a.log = a.log.Add(fmt.Sprintf("Not disconnecting: %d transfer(s) still running. Wait for them to finish", n), LogError)
		return a, nil
	}
	return a.closeConnection(), nil
}

func (a App) handleSession(msg sessionMsg) (App, tea.Cmd) {
	if msg.client != a.client {
		return a, nil
	}
	if msg.err == nil {
		a.log = a.log.Add("The SFTP session was lost and has been reopened", LogInfo)
		return a, nil
	}

	// The dialog still holds what was typed, so Enter is the whole recovery.
	addr := a.connAddr
	a = a.closeConnection()
	a.log = a.log.Add("Connection to "+addr+" lost and could not be reopened: "+msg.err.Error()+". Press Enter to reconnect", LogError)
	a.focus = focusConnectionBar
	return a, nil
}

func (a App) handleConnected(msg connectedMsg) (App, tea.Cmd) {
	if msg.seq != a.connectSeq {
		// Abandoned, but it connected anyway. Close what nobody holds.
		msg.client.Disconnect()
		return a, nil
	}

	a.connecting = false
	a.pending = nil
	a.client = msg.client
	limit, _ := a.cfg.TransferLimit()
	a.manager = transfer.NewManager(msg.client, a.program, limit)
	depth, entries, bytes, _ := a.cfg.WalkLimits()
	a.manager.SetLimits(transfer.Limits{Depth: depth, Entries: entries, Bytes: bytes})
	a.connected = true
	a.connUser = msg.user
	a.connAddr = msg.addr
	a.connProtocol = msg.protocol
	a.remote.canChmod = msg.protocol == client.SFTP
	a.focus = focusLocal
	if msg.note != "" {
		a.log = a.log.Add(msg.note, LogInfo)
	}
	a.log = a.log.Add("Connected to "+msg.addr, LogSuccess)
	conn := config.Connection{Host: msg.host, User: msg.user, Port: msg.port, Protocol: msg.protocol.String(), IdentityFile: msg.identity}
	a.connServer = conn
	a = a.recordRecent(conn)
	if c, ok := msg.client.(interface{ AuthMethod() string }); ok {
		a.log = a.log.Add("Authenticated with "+c.AuthMethod(), LogInfo)
	}
	a = a.offerPending()

	return a, loadRemoteDir(msg.client, msg.dir)
}

func (a App) handleConnectFailed(msg connectFailedMsg) (App, tea.Cmd) {
	if msg.seq != a.connectSeq {
		return a, nil
	}

	a.connecting = false
	a.log = a.log.Add("Error connecting: "+msg.err.Error(), LogError)
	return a, nil
}

func (a App) handleNavigate(msg NavigateMsg) (App, tea.Cmd) {
	if msg.Panel == "Local" {
		return a, loadLocalDir(msg.Path)
	}

	if !a.connected {
		return a, nil
	}

	return a, loadRemoteDir(a.client, msg.Path)
}

func (a App) handleMkdir(msg mkdirMsg) (App, tea.Cmd) {
	if msg.Panel == "Local" {
		return a, mkdirLocal(msg.Path, a.local.path)
	}

	if !a.connected {
		a.log = a.log.Add("No active connection: cannot create a directory", LogError)
		return a, nil
	}

	return a, mkdirRemote(a.client, msg.Path, a.remote.path)
}

func (a App) handleRename(msg renameMsg) (App, tea.Cmd) {
	if msg.Panel == "Local" {
		return a, renameLocal(msg.OldPath, msg.NewPath, a.local.path)
	}

	if !a.connected {
		a.log = a.log.Add("No active connection: cannot rename", LogError)
		return a, nil
	}

	return a, renameRemote(a.client, msg.OldPath, msg.NewPath, a.remote.path)
}

func (a App) handleDelete(msg deleteMsg) (App, tea.Cmd) {
	if msg.Panel == "Local" {
		return a, deleteLocal(msg.Targets, a.local.path)
	}

	if !a.connected {
		a.log = a.log.Add("No active connection: cannot delete", LogError)
		return a, nil
	}

	return a, deleteRemote(a.client, msg.Targets, a.remote.path)
}

// handleDeleteDone logs whichever targets failed -- a failure on one must
// not hide that the rest were still removed -- and a summary, then reloads the panel via
// the same path a manual refresh takes, reflecting whatever the delete
// actually left behind.
func (a App) handleDeleteDone(msg deleteDoneMsg) (App, tea.Cmd) {
	for _, failure := range msg.Failed {
		a.log = a.log.Add("Error deleting "+failure, LogError)
	}
	level := LogSuccess
	if len(msg.Failed) > 0 {
		level = LogError
	}
	done := msg.Total - len(msg.Failed)
	a.log = a.log.Add(fmt.Sprintf("%s: %d of %d deleted", msg.Panel, done, msg.Total), level)
	return a.handleNavigate(NavigateMsg{Panel: msg.Panel, Path: msg.ReloadPath})
}

// handleDirectTransfer is U/D: transfer marked files in a given direction
// regardless of which panel currently has focus.
func (a App) handleDirectTransfer(sourcePanel string, files []model.FileInfo) (App, tea.Cmd) {
	if len(files) == 0 {
		a.log = a.log.Add("No files marked in "+sourcePanel, LogError)
		return a, nil
	}
	return a.handleTransfer(TransferMsg{SourcePanel: sourcePanel, Files: files})
}

func (a App) handleTransfer(msg TransferMsg) (App, tea.Cmd) {
	if !a.connected {
		a.log = a.log.Add("No active connection: cannot transfer", LogError)
		return a, nil
	}

	direction, dest := transfer.Upload, a.remote.files
	if msg.SourcePanel != "Local" {
		direction, dest = transfer.Download, a.local.files
	}
	var jobs []transfer.Job
	for _, f := range msg.Files {
		jobs = append(jobs, transfer.Job{
			File:       f,
			LocalPath:  a.local.path,
			RemotePath: a.remote.path,
			Direction:  direction,
		})
	}

	if d, ok := newConflictDialog(jobs, dest); ok {
		a.enqueueing = &d
		return a, nil
	}
	return a.enqueue(jobs), nil
}

func (a App) enqueue(jobs []transfer.Job) App {
	if len(jobs) > 1 {
		var folders int
		for _, j := range jobs {
			if j.File.IsDir() {
				folders++
			}
		}
		a.log = a.log.Add(queuedLine(len(jobs)-folders, folders), LogInfo)
	}
	_, rows := a.manager.Enqueue(jobs)
	for _, row := range rows {
		a.processes = a.processes.AddTransfer(row)
	}
	return a
}

func (a App) updateConflictDialog(msg tea.KeyPressMsg) App {
	d, outcome := a.enqueueing.Update(msg)
	switch outcome {
	case conflictStays:
		a.enqueueing = &d
	case conflictAbandoned:
		a.enqueueing = nil
		a.log = a.log.Add("Transfer abandoned: nothing was enqueued", LogInfo)
	case conflictDone:
		a.enqueueing = nil
		for _, j := range d.skipped() {
			a.log = a.log.Add("Skipped (exists): "+destPath(j), LogInfo)
		}
		jobs := d.jobs()
		for _, j := range jobs {
			if j.DestName != "" {
				a.log = a.log.Add(fmt.Sprintf("Renamed to %s: %s", j.DestName, j.File.Name), LogInfo)
			}
		}
		a = a.enqueue(jobs)
	}
	return a
}

// destPath is where a job writes.
func destPath(j transfer.Job) string {
	name := j.DestName
	if name == "" {
		name = j.File.Name
	}
	if j.Direction == transfer.Upload {
		return path.Join(j.RemotePath, name)
	}
	return filepath.Join(j.LocalPath, name)
}

// conflictKeys are the answers the question on screen takes, for the footer.
// A dialog over the question keeps its own footer.
func (a App) conflictKeys() []key.Binding {
	switch {
	case a.cancelling != nil, a.helpOpen, a.fileInfoOpen:
		return nil
	case a.enqueueing != nil:
		return a.enqueueing.keys()
	case len(a.conflicts) > 0:
		return conflictPromptKeys(a.conflicts[0])
	}
	return nil
}

// answerConflict answers the oldest question; any other key is swallowed.
func (a App) answerConflict(msg tea.KeyPressMsg) App {
	q := a.conflicts[0]
	r := transfer.Reply{All: a.conflictAll}
	switch {
	case key.Matches(msg, keyConflictRest) && q.InFolder:
		a.conflictAll = !a.conflictAll
		return a
	case key.Matches(msg, keyConflictOverwrite) && !q.Mismatch:
		r.Answer = transfer.AnswerOverwrite
	case key.Matches(msg, keyConflictSkip), key.Matches(msg, keyConflictEscSkip):
		r.Answer = transfer.AnswerSkip
	case key.Matches(msg, keyConflictRename):
		r.Answer = transfer.AnswerRename
	case key.Matches(msg, keyCancelTransfers):
		return a.openCancelDialog()
	default:
		return a
	}
	q.Reply <- r
	a.conflicts = a.conflicts[1:]
	a.conflictAll = false
	return a
}

func (a App) handleTransferDone(msg TransferDoneMsg) (App, tea.Cmd) {
	a.processes = a.processes.MarkDone(msg.ID)
	return a, a.reloadPanels()
}

// handleTransferCancelled reloads both listings: the transfer removed the
// partial file it left behind.
func (a App) handleTransferCancelled(msg shared.TransferCancelledMsg) (App, tea.Cmd) {
	a.processes = a.processes.MarkCancelled(msg.ID)
	return a, a.reloadPanels()
}

// openCancelDialog lists the jobs that can be cancelled; with none there is
// nothing to open.
func (a App) openCancelDialog() App {
	if a.manager == nil {
		return a
	}
	if jobs := a.manager.Jobs(); len(jobs) > 0 {
		d := newCancelDialog(jobs)
		a.cancelling = &d
	}
	return a
}

// refreshCancelDialog follows the jobs as they start and end. A dialog asking
// about a job keeps asking even once it has ended: the answer reports it.
func (a App) refreshCancelDialog() App {
	if a.cancelling == nil {
		return a
	}
	if a.manager == nil {
		a.cancelling = nil
		return a
	}
	d := a.cancelling.withJobs(a.manager.Jobs())
	if len(d.jobs) == 0 && d.confirm.ID == 0 {
		a.cancelling = nil
		return a
	}
	a.cancelling = &d
	return a
}

// refreshConflicts drops the questions of jobs that ended: nobody waits for
// their answer.
func (a App) refreshConflicts() App {
	if len(a.conflicts) == 0 {
		return a
	}
	active := map[int64]bool{}
	if a.manager != nil {
		for _, j := range a.manager.Jobs() {
			active[j.ID] = true
		}
	}
	head := a.conflicts[0].Reply
	a.conflicts = slices.DeleteFunc(slices.Clone(a.conflicts), func(q transfer.ConflictMsg) bool { return !active[q.Job] })
	if len(a.conflicts) == 0 || a.conflicts[0].Reply != head {
		// The box belonged to the question that is gone.
		a.conflictAll = false
	}
	return a
}

func (a App) updateCancelDialog(msg tea.KeyPressMsg) App {
	d, outcome := a.cancelling.Update(msg)
	switch outcome {
	case cancelStays:
		a.cancelling = &d
	case cancelClosed:
		a.cancelling = nil
	case cancelChosen:
		a.cancelling = nil
		if a.manager == nil || !a.manager.Cancel(d.confirm.ID) {
			a.log = a.log.Add(jobName(d.confirm)+" had already finished", LogInfo)
		}
	}
	return a
}

func (a App) reloadPanels() tea.Cmd {
	cmds := []tea.Cmd{loadLocalDir(a.local.path)}
	if a.connected {
		cmds = append(cmds, loadRemoteDir(a.client, a.remote.path))
	}
	return tea.Batch(cmds...)
}

func loadRemoteDir(c client.Client, path string) tea.Cmd {
	return func() tea.Msg {
		files, err := c.List(path)
		if err != nil {
			return LogMsg{
				Message: "Error listing remote directory " + path + ": " + err.Error(),
				Level:   LogError,
			}
		}
		return RemoteDirLoadedMsg{Path: path, Files: files}
	}
}

func loadLocalDir(path string) tea.Cmd {
	return func() tea.Msg {
		files, err := listLocalDir(path)
		if err != nil {
			return LogMsg{
				Message: "Error listing local directory " + path + ": " + err.Error(),
				Level:   LogError,
			}
		}
		return LocalDirLoadedMsg{Path: path, Files: files}
	}
}

// mkdirLocal/mkdirRemote create the directory and, on success, reload the
// panel via the same NavigateMsg path a manual refresh takes -- reloadPath
// is the panel's current directory, unaffected by the new subdirectory.
func mkdirLocal(dirPath, reloadPath string) tea.Cmd {
	return func() tea.Msg {
		if err := os.Mkdir(dirPath, 0o755); err != nil {
			return LogMsg{Message: "Error creating directory " + dirPath + ": " + err.Error(), Level: LogError}
		}
		return opDoneMsg{Panel: "Local", ReloadPath: reloadPath, Message: "Local: created directory " + dirPath}
	}
}

func mkdirRemote(c client.Client, dirPath, reloadPath string) tea.Cmd {
	return func() tea.Msg {
		if err := c.Mkdir(dirPath); err != nil {
			return LogMsg{Message: "Error creating directory " + dirPath + ": " + err.Error(), Level: LogError}
		}
		return opDoneMsg{Panel: "Remote", ReloadPath: reloadPath, Message: "Remote: created directory " + dirPath}
	}
}

// renameLocal/renameRemote mirror mkdirLocal/mkdirRemote: rename, then
// reload the panel via the same NavigateMsg path a manual refresh takes.
func renameLocal(oldPath, newPath, reloadPath string) tea.Cmd {
	return func() tea.Msg {
		if err := checkRenameTarget(oldPath, newPath); err != nil {
			return LogMsg{Message: renameError(oldPath, newPath, err), Level: LogError}
		}
		if err := os.Rename(oldPath, newPath); err != nil {
			return LogMsg{Message: renameError(oldPath, newPath, err), Level: LogError}
		}
		return opDoneMsg{Panel: "Local", ReloadPath: reloadPath, Message: "Local: renamed " + oldPath + " to " + newPath}
	}
}

// checkRenameTarget refuses when newPath already exists and isn't just
// oldPath itself under a different case, matching how SFTP's own Rename
// already refuses a destination collision (SFTPv3 semantics -- only the
// separate PosixRename extension replaces). Without this, os.Rename gives
// inconsistent behavior across platforms: POSIX silently replaces an
// existing empty directory, Windows refuses it outright with a raw
// MoveFileEx error instead of a clear one.
func checkRenameTarget(oldPath, newPath string) error {
	newInfo, err := os.Lstat(newPath)
	if err != nil {
		return nil // nothing at newPath to collide with
	}
	if oldInfo, err := os.Lstat(oldPath); err == nil && os.SameFile(oldInfo, newInfo) {
		return nil // case-only rename on a case-insensitive filesystem
	}
	return fmt.Errorf("%s already exists", newPath)
}

func renameError(oldPath, newPath string, err error) string {
	return "Error renaming " + oldPath + " to " + newPath + ": " + err.Error()
}

func renameRemote(c client.Client, oldPath, newPath, reloadPath string) tea.Cmd {
	return func() tea.Msg {
		if err := c.Rename(oldPath, newPath); err != nil {
			return LogMsg{Message: renameError(oldPath, newPath, err), Level: LogError}
		}
		return opDoneMsg{Panel: "Remote", ReloadPath: reloadPath, Message: "Remote: renamed " + oldPath + " to " + newPath}
	}
}

// deleteLocal/deleteRemote remove every target, continuing past a failed
// one instead of abandoning the rest of the selection, then always reload
// the panel -- via deleteDoneMsg, since a plain tea.Cmd can only return one
// message and the outcome (which targets failed, if any) is only known
// after attempting all of them.
func deleteLocal(targets []deleteTarget, reloadPath string) tea.Cmd {
	return func() tea.Msg {
		var failed []string
		for _, t := range targets {
			if err := os.RemoveAll(t.Path); err != nil {
				failed = append(failed, fmt.Sprintf("%s: %v", filepath.Base(t.Path), err))
			}
		}
		return deleteDoneMsg{Panel: "Local", ReloadPath: reloadPath, Total: len(targets), Failed: failed}
	}
}

func deleteRemote(c client.Client, targets []deleteTarget, reloadPath string) tea.Cmd {
	return func() tea.Msg {
		var failed []string
		for _, t := range targets {
			if err := c.Delete(t.Path, t.IsDir); err != nil {
				failed = append(failed, fmt.Sprintf("%s: %v", path.Base(t.Path), err))
			}
		}
		return deleteDoneMsg{Panel: "Remote", ReloadPath: reloadPath, Total: len(targets), Failed: failed}
	}
}

type LocalDirLoadedMsg struct {
	Path  string
	Files []model.FileInfo
}

type RemoteDirLoadedMsg struct {
	Path  string
	Files []model.FileInfo
}

// opDoneMsg is a mkdir or rename that worked: the confirmation for the Log,
// then the same reload a manual refresh does.
type opDoneMsg struct {
	Panel      string
	ReloadPath string
	Message    string
}

type deleteDoneMsg struct {
	Panel      string
	ReloadPath string
	Total      int
	Failed     []string // "name: error" for each target that failed, empty if all succeeded
}

type TransferDoneMsg = shared.TransferDoneMsg

// WithConfig installs the loaded configuration. A load error means defaults
// are in use, and the Log is the only place to say so.
func (a App) WithConfig(path string, c config.Config, loadErr error) App {
	a.cfgPath = path
	a.cfg = c
	a.connBar = a.connBar.SetFavorites(c.Connections)
	if loadErr != nil {
		a.log = a.log.Add("Ignoring config file: "+loadErr.Error(), LogError)
	}
	if _, note := c.TransferLimit(); note != "" {
		a.log = a.log.Add(note, LogError)
	}
	_, _, _, notes := c.WalkLimits()
	for _, note := range notes {
		a.log = a.log.Add(note, LogError)
	}
	return a
}

func (a App) persistConfig() App {
	a.connBar = a.connBar.SetFavorites(a.cfg.Connections)
	if a.cfgPath == "" {
		return a
	}
	if err := config.Save(a.cfgPath, a.cfg); err != nil {
		a.log = a.log.Add("Could not save config: "+err.Error(), LogError)
	}
	return a
}

func (a App) handleSaveFavorite(msg saveFavoriteMsg) (App, tea.Cmd) {
	verb := "Saved"
	conns := append([]config.Connection(nil), a.cfg.Connections...)
	var old config.Connection
	for i, f := range conns {
		if f.Name == msg.Conn.Name {
			old, conns[i], verb = f, msg.Conn, "Replaced"
		}
	}
	if verb == "Saved" {
		conns = append(conns, msg.Conn)
	}
	a.cfg.Connections = conns
	a = a.persistConfig()
	a.log = a.log.Add(verb+" favorite "+msg.Conn.Name, LogSuccess)

	if verb == "Replaced" {
		a = a.releaseSecret(old, conns)
	}
	switch {
	case msg.Remember && msg.Pass != "":
		if err := config.SetSecret(msg.Conn, msg.Pass); err != nil {
			a.log = a.log.Add("Password not saved: no keyring available. It will be asked on connect", LogError)
		}
	case !msg.Remember:
		var others []config.Connection
		for _, f := range conns {
			if f.Name != msg.Conn.Name {
				others = append(others, f)
			}
		}
		a = a.releaseSecret(msg.Conn, others)
	}
	return a, nil
}

func (a App) handleDeleteFavorite(msg deleteFavoriteMsg) (App, tea.Cmd) {
	var gone config.Connection
	var kept []config.Connection
	for _, f := range a.cfg.Connections {
		if f.Name == msg.Name {
			gone = f
		} else {
			kept = append(kept, f)
		}
	}
	a.cfg.Connections = kept
	a = a.persistConfig()
	a.log = a.log.Add("Deleted favorite "+msg.Name, LogInfo)
	a = a.releaseSecret(gone, kept)
	return a, nil
}

// releaseSecret drops a keyring entry once no favorite names its server: two
// favorites can point at the same one and so share it.
func (a App) releaseSecret(gone config.Connection, kept []config.Connection) App {
	for _, f := range kept {
		if f.SameServer(gone) {
			return a
		}
	}
	if err := config.DeleteSecret(gone); err != nil {
		a.log = a.log.Add("Could not remove the saved password for "+describe(gone)+": "+err.Error(), LogError)
	}
	return a
}

const maxRecent = 10

// WithHistory installs the recent connections read at startup.
func (a App) WithHistory(path string, h config.Config, loadErr error) App {
	a.historyPath = path
	a.history = h.Connections
	a.connBar = a.connBar.SetRecent(a.history)
	if loadErr != nil {
		a.log = a.log.Add("Ignoring history file: "+loadErr.Error(), LogError)
	}
	return a
}

func (a App) recordRecent(c config.Connection) App {
	a.history = config.Push(a.history, c, maxRecent)
	a.connBar = a.connBar.SetRecent(a.history)
	if a.historyPath == "" {
		return a
	}
	if err := config.Save(a.historyPath, config.Config{Connections: a.history}); err != nil {
		a.log = a.log.Add("Could not save history: "+err.Error(), LogError)
	}
	return a
}

// WithSSHHosts installs the servers found in ~/.ssh/config. A file that cannot
// be parsed is worth a line in the Log and nothing more.
func (a App) WithSSHHosts(hosts []config.Connection, loadErr error) App {
	a.connBar = a.connBar.SetSSHHosts(hosts)
	if loadErr != nil {
		a.log = a.log.Add("Ignoring ~/.ssh/config: "+loadErr.Error(), LogError)
	}
	return a
}

// WithTarget starts from a destination given on the command line: it fills the
// dialog and connects at once when nothing more is needed, exactly as Enter on
// a saved connection does.
func (a App) WithTarget(c config.Connection) App {
	a.connBar = a.connBar.fill(c)
	a.autoConnect = a.connBar.canConnect()
	return a
}

// WithTheme installs the user's theme. A theme that could not be loaded is a
// line in the Log and the built-in colors, never a reason not to start.
func (a App) WithTheme(th *theme.Theme, loadErr error) App {
	if loadErr != nil {
		a.log = a.log.Add("Using the default theme: "+loadErr.Error(), LogError)
	}
	if th == nil {
		return a
	}

	activeTheme = th
	dark, light := th.Dark.Background != "", th.Light.Background != ""
	switch {
	case dark != light:
		// One palette names a background, so it is the palette: nothing to ask.
		SetTheme(dark)
		a.themeResolved, a.themeFixed = true, true
	case dark && light:
		a.themeOnce = true
		SetTheme(true)
	default:
		SetTheme(true)
	}
	return a
}
