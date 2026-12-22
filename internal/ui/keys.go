package ui

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
)

// scrollKeys reads the viewport package's own default keymap rather than
// declaring separate copies here: neither LogPanel's nor ProcessesPanel's
// viewport overrides KeyMap, so this is the exact set they actually respond
// to, not a hand-maintained guess that could drift from it.
func scrollKeys() (up, down, pageUp, pageDown key.Binding) {
	km := viewport.DefaultKeyMap()
	return km.Up, km.Down, km.PageUp, km.PageDown
}

// Every binding lives here, once, so the footer hints and the full help
// screen (opened with ?) render from the exact same source instead of two
// hand-maintained copies that can drift apart.
var (
	// Global — available whenever a text field doesn't own the keyboard.
	keyQuit            = key.NewBinding(key.WithKeys("q", "Q"), key.WithHelp("q", "quit"))
	keyHelp            = key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help"))
	keyConnect         = key.NewBinding(key.WithKeys("ctrl+l"), key.WithHelp("ctrl+l", "connection"))
	keyDisconnect      = key.NewBinding(key.WithKeys("ctrl+x"), key.WithHelp("ctrl+x", "disconnect"))
	keySwitch          = key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "switch panel"))
	keySwitchZone      = key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "switch group"))
	keyUpload          = key.NewBinding(key.WithKeys("U"), key.WithHelp("U", "upload marked"))
	keyDownload        = key.NewBinding(key.WithKeys("D"), key.WithHelp("D", "download marked"))
	keyCancelTransfers = key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "cancel transfer"))

	// File panels (Local, Remote).
	keyOpen         = key.NewBinding(key.WithKeys("enter", "l"), key.WithHelp("l/enter", "open dir / info"))
	keyUp           = key.NewBinding(key.WithKeys("-", "backspace", "h"), key.WithHelp("h/-", "go up"))
	keyMark         = key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "mark"))
	keyTransfer     = key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "transfer"))
	keyRefresh      = key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh"))
	keySortNext     = key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "sort"))
	keySortFlip     = key.NewBinding(key.WithKeys("S"), key.WithHelp("S", "reverse sort"))
	keyJump         = key.NewBinding(key.WithKeys(":"), key.WithHelp(":", "jump to path"))
	keyToggleHidden = key.NewBinding(key.WithKeys("ctrl+h"), key.WithHelp("ctrl+h", "toggle hidden"))
	keyMkdir        = key.NewBinding(key.WithKeys("ctrl+n"), key.WithHelp("ctrl+n", "new dir"))
	// f2, not "r": "r" is already refresh (#7).
	keyRename = key.NewBinding(key.WithKeys("f2"), key.WithHelp("f2", "rename"))
	keyDelete = key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete"))
	keyChmod  = key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "permissions"))

	// esc/enter while a panel's jump-to-path input is focused; separate
	// display copies of the shared keyEsc/keySubmit below so the footer and
	// help text read as "cancel"/"go" instead of the connection dialog's
	// "close"/"connect".
	keyJumpGo     = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "go"))
	keyJumpCancel = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel"))

	// esc/enter while a panel's new-directory input is focused; own display
	// copies for the same reason keyJumpGo/keyJumpCancel exist separately
	// from keyEsc/keySubmit above.
	keyMkdirConfirm = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "create"))
	keyMkdirCancel  = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel"))

	// esc/enter while a panel's rename input is focused; own display copies
	// for the same reason keyJumpGo/keyJumpCancel exist separately above.
	keyRenameConfirm = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "rename"))
	keyRenameCancel  = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel"))

	keyChmodConfirm = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "apply"))
	keyChmodCancel  = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel"))

	// esc/enter while a panel's delete confirmation is showing; own display
	// copies for the same reason keyJumpGo/keyJumpCancel exist separately
	// above.
	keyDeleteConfirm = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "delete"))
	keyDeleteCancel  = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel"))

	// Connection dialog.
	keyNextField    = key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next field"))
	keyPrevField    = key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "prev field"))
	keyProtocolPrev = key.NewBinding(key.WithKeys("left"))
	keyProtocolNext = key.NewBinding(key.WithKeys("right", "space"))
	keyProtocol     = key.NewBinding(key.WithKeys("left", "right"), key.WithHelp("←/→", "protocol")) // display only
	keySubmit       = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "connect"))

	// Ctrl chords, because the fields are text inputs; ctrl+f/d/k/... already belong to them.
	keyFavorites    = key.NewBinding(key.WithKeys("ctrl+o"), key.WithHelp("^o", "favorites"))
	keyHistory      = key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("^r", "recent"))
	keySaveFavorite = key.NewBinding(key.WithKeys("ctrl+s"), key.WithHelp("^s", "save"))

	// esc means something different per context (abandon a connection
	// attempt, close the dialog, close help), so matching uses one shared
	// binding while each context supplies its own help text below.
	keyEsc              = key.NewBinding(key.WithKeys("esc"))
	keyCancelConnecting = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "abandon"))
	keyCancelConnection = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "close"))
	keyCancelHelp       = key.NewBinding(key.WithKeys("esc", "?"), key.WithHelp("esc", "close"))
	keyCancelFileInfo   = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "close"))

	// Display copies for the connection dialog's favorites modes; the matching
	// bindings live in favorites.go.
	keyListMove    = key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑/↓", "select"))
	keyListFill    = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "connect"))
	keyListChange  = key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit"))
	keyListRemove  = key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete"))
	keySaveConfirm = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "save"))
	keySavePass    = key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "password"))
	keyReplaceOK   = key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "replace"))
	keyBack        = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back"))

	// The cancel-transfer dialog: Enter picks a job, Enter again cancels it.
	keyCancelPick    = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "cancel it"))
	keyCancelConfirm = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "yes, cancel"))
	keyCancelClose   = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "close"))

	// The question before quitting with transfers in flight.
	keyQuitConfirm = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "quit"))
	keyQuitStay    = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "stay"))

	keyPendingRequeue = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "re-queue"))
	keyPendingDiscard = key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "discard"))
	keyPendingLater   = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "later"))
	keyQuitNow        = key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "quit now"))

	// The question about entries that already exist at the destination.
	keyConflictOverwrite = key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "overwrite"))
	keyConflictSkip      = key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "skip"))
	keyConflictRename    = key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "rename"))
	keyConflictPerFile   = key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "file by file"))
	keyConflictAll       = key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "apply to all"))
	keyConflictRest      = key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "apply to folder"))
	keyConflictEscSkip   = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "skip"))
	keyConflictAbandon   = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "abandon"))

	keyHostKeyTrust  = key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "trust host"))
	keyHostKeyReject = key.NewBinding(key.WithKeys("n", "esc"), key.WithHelp("n/esc", "reject"))
)

// footerKeyMap drives the always-visible footer: only what's actionable
// from where the user is right now, never the full reference — that's ?.
type footerKeyMap struct {
	focus        focus
	connecting   bool
	helpOpen     bool
	fileInfoOpen bool
	cancelling   bool
	confirming   bool
	quitting     bool
	pending      bool
	stopping     bool
	hostKey      bool
	conflict     []key.Binding
	barMode      barMode
	jumping      bool
	creatingDir  bool
	renaming     bool
	chmodding    bool
	deleting     bool
}

func (k footerKeyMap) ShortHelp() []key.Binding {
	switch {
	case k.quitting && k.stopping:
		return []key.Binding{keyQuitNow}
	case k.quitting:
		return []key.Binding{keyQuitConfirm, keyQuitStay}
	case k.pending:
		return []key.Binding{keyPendingRequeue, keyPendingDiscard, keyPendingLater}
	case k.hostKey:
		return []key.Binding{keyHostKeyTrust, keyHostKeyReject}
	case k.conflict != nil:
		return k.conflict
	case k.connecting:
		return []key.Binding{keyCancelConnecting}
	case k.helpOpen:
		up, down, pageUp, pageDown := scrollKeys()
		return []key.Binding{keyCancelHelp, up, down, pageUp, pageDown}
	case k.fileInfoOpen:
		return []key.Binding{keyCancelFileInfo}
	case k.confirming:
		return []key.Binding{keyCancelConfirm, keyBack}
	case k.cancelling:
		return []key.Binding{keyListMove, keyCancelPick, keyCancelClose}
	case k.jumping:
		return []key.Binding{keyJumpGo, keyJumpCancel}
	case k.creatingDir:
		return []key.Binding{keyMkdirConfirm, keyMkdirCancel}
	case k.renaming:
		return []key.Binding{keyRenameConfirm, keyRenameCancel}
	case k.chmodding:
		return []key.Binding{keyChmodConfirm, keyChmodCancel}
	case k.deleting:
		return []key.Binding{keyDeleteConfirm, keyDeleteCancel}
	case k.focus == focusConnectionBar && k.barMode == modeList:
		return []key.Binding{keyListMove, keyListFill, keyListChange, keyListRemove, keyBack}
	case k.focus == focusConnectionBar && k.barMode == modeHistory:
		return []key.Binding{keyListMove, keyListFill, keyListChange, keyBack}
	case k.focus == focusConnectionBar && k.barMode == modeSave:
		return []key.Binding{keySaveConfirm, keySavePass, keyBack}
	case k.focus == focusConnectionBar && k.barMode == modeReplace:
		return []key.Binding{keyReplaceOK, keyBack}
	case k.focus == focusConnectionBar:
		return []key.Binding{keySubmit, keyFavorites, keyHistory, keySaveFavorite, keyCancelConnection}
	case k.focus == focusLog || k.focus == focusProcesses:
		up, down, pageUp, pageDown := scrollKeys()
		return []key.Binding{up, down, pageUp, pageDown, keySwitch}
	default:
		return []key.Binding{keyOpen, keyUp, keyMark, keyTransfer, keyHelp}
	}
}

func (footerKeyMap) FullHelp() [][]key.Binding { return nil }

// helpGroups is the complete reference the help screen renders, grouped by
// context; helpGroupTitles names each group in the same order.
var helpGroupTitles = []string{"Global", "File panels", "Log & Processes", "Connection dialog"}

func helpGroups() [][]key.Binding {
	up, down, pageUp, pageDown := scrollKeys()
	return [][]key.Binding{
		{keyQuit, keyHelp, keyConnect, keyDisconnect, keySwitch, keySwitchZone, keyUpload, keyDownload, keyCancelTransfers},
		{keyOpen, keyUp, keyMark, keyTransfer, keyRefresh, keySortNext, keySortFlip, keyJump, keyToggleHidden, keyMkdir, keyRename, keyDelete, keyChmod},
		{up, down, pageUp, pageDown},
		{keyNextField, keyPrevField, keyProtocol, keySubmit, keyFavorites, keyHistory, keySaveFavorite, keyCancelConnection},
	}
}
