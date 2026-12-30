# Architecture

How lazyftp is put together, for anyone changing it.

The first two sections are the map and are worth reading before any change. The last one says
how to build and test it. The three in between (the client package, the rules, the traps) matter
once you touch the network or the update loop, and can wait until you do.

[style.md](style.md) is the companion to this one: it covers what the patch itself should look
like, where this covers where it goes.

## The shape of the program

lazyftp moves files between the local machine and a server, from the keyboard. It is a single
binary with no daemon. What it keeps on disk is small and all optional: `config.toml` (favorites
and the theme name), `history.toml`, `pending.toml`, the themes directory, and the user's own `~/.ssh/known_hosts`.
Passwords are never among it; they live in the operating system keyring. Everything else lives in
memory for as long as it runs.

Eight packages, all under `internal/` because none of them is meant to be imported by anything
else:

| Package | Holds | Depends on |
|---|---|---|
| `ui` | The screen and every keystroke. The `App` model, the panels, the connection bar | `client`, `transfer`, `model`, `shared`, `config`, `theme` |
| `client` | Reaching servers. The `Client` interface and its FTP/FTPS and SFTP implementations | `model`, `shared` |
| `transfer` | Running uploads and downloads in the background, reporting progress | `client`, `model`, `shared` |
| `config` | Everything persisted between runs: `config.toml`, the history, themes by name, the keyring | `theme` |
| `theme` | The theme file format, its validation, and the themes shipped in the binary | nothing |
| `sshconfig` | Reading the `Host` entries of `~/.ssh/config` as connections | `config` |
| `model` | `FileInfo`, one entry in a listing, local or remote, with the same shape either way | nothing |
| `shared` | Types that would otherwise cause an import cycle: messages, the progress wrappers, `LineBuffer` | nothing |

```mermaid
flowchart TD
    ui --> client
    ui --> transfer
    ui --> config
    ui --> theme
    ui --> model
    ui --> shared
    transfer --> client
    transfer --> model
    transfer --> shared
    client --> model
    client --> shared
    config --> theme
    sshconfig --> config
```

`shared` is not a utility drawer. It exists because `transfer` sends messages that `ui` consumes,
and `ui` starts transfers: putting the messages in either package makes the two import each other.
If something belongs to one package, it goes in that package.

### Where things are

`main.go` parses the flags and the destination, loads the configuration, the history, the
`~/.ssh/config` servers and the theme, opens the log file if asked, and starts the program. It
only wires those together; the parsing of a destination lives in `config.ParseTarget`.

Inside `ui`, `app.go` is the largest file in the project and the one to read first: it holds the
model, the message dispatch, the layout arithmetic and the handlers. `panel.go` is the file
browser used for both sides. `connectionbar.go` is the form at the top. `processes.go` and
`log.go` are the two bottom panels. `canceldialog.go` is the list `c` opens, which reads
`Manager.Jobs` and cancels through `Manager.Cancel`. `conflictdialog.go` holds the two questions
about files that already exist: the one asked before a batch is queued, and the one a running job
asks. `quitdialog.go` asks before quitting with transfers in flight. `helpers.go` draws the
borders everything else sits inside.

`q` and `Ctrl+C` both go through `App.askToQuit`: with `Manager.Active()` at zero it quits at once,
and otherwise it opens the quit dialog. Confirming runs `Manager.Stop` in a command, never in
`Update`, since it blocks. `Stop` cancels every job and waits up to five seconds for them to delete
their parts; the client disconnects only afterwards, because removing a remote part needs the
connection. `Manager.Leftovers` lists what may remain: the parts of transfers still in progress,
which `run` tracks until its cleanup ends, and the part of an upload kept because it could not be
moved into place. `main` reads it from the final model and prints it to stderr, because the Log
disappears with the screen. A second `Ctrl+C` skips the wait.

Quitting also records what was unfinished. `Manager.Pending` lists the jobs that were enqueued and
have not ended, a folder counting as one, and `App.recordPending` appends them to `pending.toml`
before `Stop` runs, because `Stop` cancels every job and the manager forgets them. `quitNow` records
them too when the confirmation did not, as with a second `Ctrl+C`, and `pendingRecorded` keeps a
quit from writing them twice.
Each entry carries the server it belongs to. On connecting, `offerPending` keeps the entries whose
server matches by `Connection.SameServer` and opens `pendingDialog`. `Enter` and `d` remove that
server's entries from the file, `Esc` leaves them, and entries of other servers are never touched.
Re-queued jobs go through `App.enqueue` as new jobs with no resume state.

```mermaid
flowchart TD
    Q(["q or Ctrl+C"]) --> A{"Manager.Active()<br/>is zero?"}
    A -->|yes| N["quitNow"]
    A -->|no| D["quit dialog"]
    D -->|Enter| R["App.recordPending"]
    D -->|Esc| B(["back to the app"])
    D -->|"second Ctrl+C"| N
    R --> S["Manager.Stop<br/>cancel jobs, wait up to 5 s"]
    S --> X["disconnect the client"]
    N -->|"not yet recorded"| R2["App.recordPending"]
    N --> E(["quit, print Manager.Leftovers"])
    R2 --> E
    X --> E
```

Inside `client`, `client.go` declares the interface and the dial timeout, `protocol.go` holds the
protocol type and the factory, and `ftp.go` and `sftp.go` are the two implementations. `sftp.go`
also owns session recovery, with `sshauth.go` (how to authenticate) and `hostkey.go` (who to trust)
beside it.

### Where to make a change

- **A key binding or something on screen** → `internal/ui`, usually `panel.go` or `app.go`.
- **Something a server must do that it cannot do today** → add it to the `Client` interface in
  `client.go` and implement it twice, in `ftp.go` and `sftp.go`. The compiler will find every
  caller; there is no dynamic dispatch to chase.
- **How a transfer runs** → `internal/transfer/manager.go`.
- **A new field on a listed file** → `internal/model/file.go`, then populate it in both clients
  and in `ui/local.go` for the local side.

### One thing that is not obvious

There is no separate model layer between the UI and the network. `App` holds a `client.Client`
directly and calls it. For a program of this size that is deliberate: the interface is the seam
that keeps them apart, and adding a layer between them would buy indirection rather than
isolation.

## From a keystroke to a transfer

lazyftp is a Bubble Tea program, which means the whole application is one value. `App` in
`internal/ui/app.go` is the only `tea.Model`: it holds every piece of state, `Update` returns a
new `App` for each message that arrives, and `View` draws the screen from whatever `App` currently
holds. Nothing draws itself and nothing mutates in place.

The panels (`Panel`, `ConnectionBar`, `ProcessesPanel`, `LogPanel`) look like models and have
`Update` and `View` methods, but they are not registered with Bubble Tea and never receive a
message on their own. `App` passes messages down to them and stores what they return. They are a
way of splitting one large `Update` into readable pieces, not independent components.

`ProcessesPanel` keeps a `pace` for each running row and refreshes it from `paceTickMsg`, a
one-second tick. `App` schedules the tick when the first row goes in progress and stops re-arming
it when none is, so an idle app has no timer; `App.pacing` records whether one is scheduled. The
rate is the bytes since the last tick, smoothed with a weight of 0.3 for the newest sample. The
time left shows after 3 ticks, and 5 seconds without a byte reads as stalled. The title's counts
come from the rows at draw time, so they cannot drift from the panel.

```mermaid
flowchart TD
    K([keystroke]) --> U["App.Update"]
    U -->|"the focused panel"| P["Panel.Update"]
    P -->|"NavigateMsg / TransferMsg<br/>returned as a Cmd"| Q(["message queue"])
    U -->|"tea.Cmd: connect, list,<br/>load a directory"| Q
    T["transfer goroutine<br/>outside Bubble Tea"] -->|"p.Send"| Q
    Q --> U
    U --> V["App.View"]
```

`App.Update` reads a message in two passes. First a type switch handles the messages that concern
the application as a whole (window resizes, global keys, connection results, directory listings)
and returns early. Whatever survives that switch falls through to the bottom, where it is handed
to the panel that currently has focus. A key that means something globally is therefore handled
before any panel can see it, which is why `Ctrl+L` works from anywhere.

**Panels do not act, they state an intention.** When you press `Enter` on a directory,
`Panel.Update` does not list anything: it returns a command that produces a `NavigateMsg` naming
the panel and the path. `App` receives that message and decides what it means: a local
navigation reads the filesystem, a remote one calls the client, and neither happens if there is no
connection. The panel does not know which side it is on beyond a `local` flag, and knows nothing
about clients at all. `TransferMsg` is the same shape: marking files and pressing the transfer key
produces a message naming the source panel and the files, which `App` hands to the transfer
manager.

Messages that cross a package boundary live in `internal/shared/messages.go`; the transfer manager
runs in its own package and needs to reach the UI, so its messages live there. Everything else is
declared where it is produced: `ConnectMsg` in `connectionbar.go`, `NavigateMsg` in `panel.go`.
The export status of the UI's own messages carries no meaning: `connectedMsg` is unexported and
`NavigateMsg` is exported, yet neither is used outside `internal/ui`. That inconsistency is
historical. New UI-only messages should be unexported.

### Two ways to leave the update loop

Anything slow has to run somewhere else, and there are two mechanisms with different rules:

| | `tea.Cmd` | bare goroutine |
|---|---|---|
| Started by | returning it from `Update` | `go` in `transfer.Manager` |
| Owned by | Bubble Tea | us |
| On panic | recovered, terminal restored | kills the process unless we recover |
| Delivers by | returning a `Msg` | calling `p.Send` |
| Used for | connecting, listing, loading a directory | file transfers |

A command is the default and the safer one. Transfers are the exception: they report progress many
times over a long period rather than returning a single result, so they run as goroutines and push
messages in. That is also why `transfer.Manager` installs its own `recover`, because Bubble Tea's does
not reach code it did not start. Several commands can be started at once with `tea.Batch`.

### The things that bite

**`p.Send` blocks.** Bubble Tea's message channel is created with `make(chan Msg)`, with no
buffer, so a send waits until the loop is free to receive. Send a message from inside `Update` and
it waits for an `Update` that cannot finish.

That is not hypothetical: goftp writes its control dialogue while a call is in progress, and those
calls used to happen inside `Update`. Turning each log line into a message would have deadlocked
the program. `shared.LineBuffer` exists for that: an `io.Writer` that parks complete lines under a
mutex until someone collects them. `App.drainProtoLog` collects them at the top of every `Update`,
where sending is safe.

Which raises the second point: **the drain only runs when a message arrives.** During a connection
attempt nothing would arrive for ten seconds, and the dialogue would appear all at once at the end.
The spinner's tick is what keeps `Update` running while an attempt is in flight, so the log fills
as it happens. The spinner is not only decoration.

**`program` is a function, not a `*tea.Program`.** `App` needs the program to push messages from
transfer goroutines, but the program is built from the model, so neither exists before the other.
`main.go` closes over a variable that is filled in immediately afterwards:

```go
var p *tea.Program
app := ui.NewApp(func() *tea.Program { return p }, *verbose, logWriter, version, *highlightDiff)
p = tea.NewProgram(app)
```

Callers must therefore expect `nil` until the program is running, which is what the `p == nil`
guards in `transfer.Manager` are for, and they are what lets tests construct an `App` with no program at
all.

### Where state lives

`App` holds the client, the transfer manager, the focus and the connection status. The current
directory of each side lives in `Panel.path`, not in the client. The client is told which path to
list on every call and keeps no notion of where the user is. Selection and marks live in the panel
that owns them.

Connection attempts carry a number. `App.connectSeq` is incremented when an attempt starts and
again when `Esc` abandons one, and the result carries the number it was started with. A result
whose number no longer matches is dropped and its connection closed, which is what stops an
abandoned attempt from connecting the application after the user has moved on.

`Client.Getwd` is on the interface because all three clients can answer it, so none can lack it
unnoticed. The connect command calls `remoteStartDir` once `Connect` succeeds and carries the
directory, and a note when it had to fall back to `/`, in `connectedMsg`. `handleConnected` logs the
note and opens the directory. A directory that answers but cannot be listed is not retried at `/`:
the usual listing error names it.

### When the destination exists

A `transfer.Job` carries what to do when its destination exists. `OnExisting` is `Ask`,
`Overwrite` or `Skip`, and `DestName` is the name to write under when it differs from the
source's. The zero value is `Ask`, so a job built without a decision never overwrites.

The first question is plain UI state. `handleTransfer` compares the batch with the destination
panel's `files`, hidden files included, and if anything collides it opens a `conflictDialog` and
queues nothing. The answers set `OnExisting` and `DestName` on each job, and a skipped file is
left out of the batch.

The second question comes from a job goroutine. Before writing each file, `Manager.settle` looks
for it at the destination: one `List` per remote directory level, `os.Lstat` on the local side.
This also catches a file the panel did not show because its listing was old. When the policy is
`Ask`, the job sends a `ConflictMsg` with a buffered `Reply` channel and waits on that channel or
on its context. `App` keeps the questions in `conflicts` and shows the oldest; answering sends on
`Reply`, which never blocks `Update`. A question whose job has ended is dropped on the next
`Update`, since nothing reads its channel any more. With `Reply.All`, an overwrite or a skip
becomes the policy for the rest of the folder: the files of one folder job share the policy
through a pointer, so the answer reaches every level below. A rename always answers one file.

Downloads compare names through `transfer.Fold`, which lowercases them on Windows and macOS and
leaves them as they are elsewhere. The conflict dialog, the level listing a folder download reads
and `lookup` all key their maps by the folded name, and `settle` adds each file it lets through to
that listing, so a later name that folds to the same one asks. It can ask when a case-sensitive
volume would not need it, and it never overwrites unasked. Uploads keep exact names, because the
server's filesystem decides.

Whatever the answer, a job writes to `partPath()`, a hidden `.<destName>.part` in the destination
directory. `place` moves it to `destPath()` once the client returns without an error and the last
count the progress callback reported matches `expectedSize`. An upload stats the local file at
that moment, through any link, and a lone download lists its directory again, since the panel's
listing may be old; a folder walk's files use the walk's own listing. A symlink a server listed is
not checked, because its size is the link's. Locally `place` uses `os.Rename`, after copying the
replaced file's permission bits. Remotely it first calls `KeepMode`, which gives the part the
replaced file's permissions (only SFTP can), then uses `Rename`, and when the server will not
rename over a file it deletes the file and renames again. By then the part is complete, so if the
second rename fails the part is kept and the Log says where it is. On a cancel or any other
failure, `discardPartial` removes the part and leaves the destination alone. `Rename` does not use
`posix-rename`, because F2 uses the same method and must not overwrite.

```mermaid
flowchart TD
    E["Manager.Enqueue"] --> W["queue"]
    W -->|"a slot is free"| G["guard, then run"]
    G --> T["settle: does the destination exist?"]
    T -->|"policy Ask"| C["ConflictMsg to App,<br/>wait for Reply"]
    C --> T2["answer: overwrite, skip or rename"]
    T -->|"no conflict"| P
    T2 -->|"skip"| Z(["job ends"])
    T2 -->|"overwrite or rename"| P["upload or download<br/>to the .part file"]
    P -->|"error or cancel"| F["discardPartial"]
    P -->|"size matches"| L["place: rename the part<br/>to the destination"]
    F --> Z
    L --> Z
```

A folder job also carries a `walk`, shared by pointer like the policy, which counts the entries
and listed bytes seen so far; each subjob carries its depth, the top folder being 1. `runDir` and
`runDirDownload` check the depth when they enter a folder and count each entry before handling it.
Past a limit the walk is marked stopped and logs one line, and every level returns at its next
check, so nothing starts after that line. The subjobs run one after another on the job's
goroutine, so the walk needs no lock. `run` also checks a download's listed size against
`Manager.freeSpace` (`statfs`, or `GetDiskFreeSpaceEx` on Windows) before calling the client. A
file that does not fit fails alone, and free space that cannot be read lets the download go on.

The walk also keeps what the folder's summary line reports: files done, failed and skipped, the
bytes moved and the start time. `run` and `settle` add to it through the job's walk pointer, which
is nil for a file outside a folder, so the calls are nil-safe. The top folder's function, at depth
1, defers `finish` once its listing is read. A cancelled folder logs no summary, and one stopped by
a limit logs it after the `Stopped` line.

### Adding to the loop

- **A key that only affects one panel** goes in that panel's `Update`. If it needs the application
  to do something, return a command producing a message rather than reaching outward.
- **A global key** goes in the type switch in `App.Update`, before the fall-through.
- **A new message** goes in the file that produces it, unexported, unless it has to cross a package
  boundary, and then it belongs in `internal/shared`.

## Talking to servers

Everything that reaches a server goes through one interface, `client.Client` in
`internal/client/client.go`. It declares what lazyftp needs a server to do: connect and
disconnect, list a directory, upload, download, make a directory, rename, change permissions
and delete, and nothing else. Paths are plain strings, listings come back as `[]model.FileInfo`, and progress is reported
through a `func(int64)` callback that fires as bytes move.

Two types implement it. `FTPClient` speaks FTP and FTPS, which are the same protocol with TLS
negotiated on top, so one type covers both with a `tls` field deciding whether to negotiate. The
port decides how: on 990 TLS starts with the connection (implicit FTPS), on any other port it is
asked for with `AUTH TLS` (explicit FTPS).
`SFTPClient` speaks SFTP, which is not FTP at all: it is a subsystem running over an SSH
connection, and it needs two libraries stacked to get there.

```mermaid
flowchart TD
    UI["internal/ui + internal/transfer"] --> C{{"client.Client<br/>interface"}}
    C --> F["FTPClient"]
    C --> S["SFTPClient"]
    F --> G["MawCeron/goftp"]
    S --> P["pkg/sftp"]
    P --> X["x/crypto/ssh"]
    G --> N(["network"])
    X --> N
```

`client.New(protocol, logger)` maps a protocol to an implementation and returns the interface, so
the application holds a `Client` and never a concrete type. The individual constructors are
exported as well, but going through `New` is what keeps the choice in one place. The protocol comes from the
user's choice in the connection bar, never from the port: a server is free to sit on a
non-standard port, and guessing from the port is what made plain FTP unreachable before v0.1.2. The one exception is a
destination typed on the command line, where nothing was chosen: `config.ParseTarget` takes the
scheme, then `--protocol`, and only then the port (22 is SFTP, 990 is FTPS, else FTP).
Adding a fourth protocol means a constant in `Protocol`, an entry in `protocolNames`, a case in
`New`, and a default port. The connection bar picks it up on its own.

That interface is also what makes the rest of the program testable. A struct returning canned
values stands in for a server, so the transfer manager and the update loop can be exercised
without a network; see `stubClient` in `internal/ui/app_test.go`.

Errors are wrapped with `%w` and name the address they failed against. The package returns
errors and never logs. What the user sees is the UI's decision.

### What goftp already does, so you don't

Reading the library before writing code has repeatedly turned planned work into no work. These
are worth knowing before touching the FTP path.

**Dialling connects to nothing.** `goftp.DialConfig` builds a connection pool and returns; the
first real command is what opens a connection. Taken at face value it means every `Connect`
succeeds, and the true failure (wrong host, refused login, no TLS) surfaces later as a failed
listing over an interface already claiming to be connected. `FTPClient.Connect` therefore issues
one round trip of its own so the failure lands where it happened.

**The pool heals itself.** Connections flagged as broken are dropped and replaced on the next
call, so plain FTP survives an idle timeout with nothing on our side to handle. SFTP holds a
single SSH connection and one session, and has no equivalent, which is why reconnection work is
scoped to SFTP alone, in `SFTPClient` itself (see "A dropped SFTP session" below).

**Uploads resume, conditionally.** goftp restarts an interrupted upload with `REST STREAM`, but
only after asserting the source to an `io.Seeker`. `shared.ProgressReader` consequently wraps an
`io.ReadSeeker` and forwards `Seek`; wrapping a file in something that cannot seek disables
resuming silently, with no error to notice.

**Listing degrades on its own.** `MLSD` is tried first and `LIST` used when the server rejects
it. Nothing to detect or configure. What goftp does *not* handle is a server's `LIST` output
using DOS/IIS format instead of Unix. goftp's parser only understands the latter and returns an
error for the former. `FTPClient.readDir` catches that specific parse error and falls back to
`readDirDOS`, which reissues `LIST` over a raw connection outside the pool and parses it itself;
Unix-style listings never take this path, so the fallback costs nothing when it isn't needed.
([#86](https://github.com/MawCeron/lazyftp/issues/86))

**There is no chmod.** `SITE CHMOD` sits outside the FTP standard and goftp does not implement
it, so changing permissions is an SFTP-only feature rather than one with an FTP gap.

**One fallback that is narrower than it looks.** goftp tries EPSV and drops to PASV when the
server *rejects the command or answers something unparseable*. It does not drop to PASV when
EPSV is accepted and the data connection then fails to open. That case hangs, and it is the
reason the library exposes `DisableEPSV` at all. A hung transfer is not evidence that the
fallback is broken; it may be a fallback that was never going to run.

**PASV connects to the host you logged in to.** The address in a PASV reply is the server's
word for where to connect: a server behind NAT announces a private one, and a hostile one can name
any host and port. EPSV never had the problem, because it reuses the control connection's host.
`FTPClient.Connect` sets `IgnorePASVHost`, which the fork described below adds, so PASV does the
same.

The FTP client was originally `jlaffaye/ftp`, replaced by `secsy/goftp` for its handling of
connections through NAT. That library has had no commit since 2020, so lazyftp now depends on
[MawCeron/goftp](https://github.com/MawCeron/goftp), a fork that keeps its API and adds what
lazyftp needs. It is an ordinary module with its own path, not a `replace` directive, which
`go install` refuses.

### What SSH does not do for you

`ssh.Dial` passes `ClientConfig.Timeout` to the TCP dial and nowhere else. The handshake that
follows has no deadline, so a host that accepts the connection and never announces itself as SSH
waits forever, and an FTP server sharing port 22 does exactly that. Worse, a host that completes the
SSH handshake but never answers the `sftp` subsystem request would hang the same way one layer up.
`SFTPClient.Connect` consequently dials by hand, sets a deadline, and only clears it once
`sftp.NewClient` has actually finished negotiating the subsystem. That covers both handshakes, not
just the first, and left in place any longer it would expire in the middle of a transfer.

Addresses are assembled with `net.JoinHostPort`. `fmt.Sprintf("%s:%d", …)` produces something
unusable for IPv6 hosts, and `go vet` will tell you so.

### A dropped SFTP session

`SFTPClient` gives itself what FTP's pool gives for free. Two things find a dead session: a
`keepalive@openssh.com` request every 30 seconds, which also keeps idle timeouts away, and any
operation failing with a connection-lost error (`sftp.ErrSSHFxConnectionLost`, EOF, a closed or
reset socket). Either one calls `reconnect`, which dials again from the host, user and credentials
kept in the client, so nothing is asked twice, and swaps the session in.

Operations run through `do`. One that is safe to repeat (a listing, a transfer that starts over,
`MkdirAll`) runs again on the new session. One that is not (a rename or a delete, which the
server may have finished before the drop) reports the loss instead and leaves the session ready
for the next try. Remote paths are absolute, so the panel's current directory survives untouched.

```mermaid
flowchart TD
    O["SFTPClient.do"] --> F["run the operation"]
    F -->|"no connection-lost error"| OK(["return the result"])
    F -->|"connection lost"| R["reconnect: dial again, swap the session in"]
    R -->|"failed"| OFF(["report it: the app goes offline"])
    R -->|"reopened"| Q{"safe to repeat?"}
    Q -->|"yes"| F2["run it again on the new session"]
    Q -->|"no"| LOST(["report the loss,<br/>session ready for the next try"])
    F2 --> OK
```

`Client.Chmod` is on the interface, and `FileInfo.Mode` carries the permission bits an SFTP listing
reports. FTP has no standard command for it, so `FTPClient.Chmod` returns an error, and the Remote
panel opens the permissions input only when the App has marked the connection as SFTP. Applying a
mode is safe to repeat, so `SFTPClient.Chmod` runs again on a new session after a drop. The command
tries every target and returns one result per target, so one refusal does not hide the others.

Several goroutines usually see the same failure, since every transfer is its own goroutine.
`recMu` lets the first dial while the rest wait and then find the new session already installed;
a session is told apart by its `*ssh.Client`. `Disconnect` sets `closed`, so a keepalive that fires
afterwards does not dial.

The client never logs, so `SetSessionNotifier` reports each outcome. Reopened is a line in the Log.
Not reopened takes the app offline and puts the connection dialog up with what was typed still in
it: Enter is the whole recovery. FTP is not touched.

### How SFTP authenticates and who it trusts

**Authentication** (`internal/client/sshauth.go`) offers a key the user named in the Key field
first, and reports it when it cannot be used, since that was a choice and not a default that
happens to be missing. Then come the ssh-agent and the default keys
(`id_ed25519`, `id_ecdsa`, `id_rsa` under `~/.ssh`), and last the password if one was typed.
`ssh` tries one `publickey` method per connection, so the agent's signers and the key files are
handed over together. It reports which methods failed but never which one succeeded, so
`sshAuth` records what it offered and the UI logs it as "Authenticated with …". The password field
doubles as the passphrase for encrypted keys: the connection form has no second secret, and a key
that stays locked is named in the error. The Windows agent's named pipe is not reached.

**Host keys** (`internal/client/hostkey.go`) are checked against the user's own
`~/.ssh/known_hosts`, the file `ssh` and `scp` already share. A changed key refuses the connection
and names the line that disagrees. An unknown host is never trusted silently: the client calls a
`HostKeyPrompt`, the UI shows the fingerprint and blocks the handshake until `y` or `n`, and
accepting appends the key to the file. With no prompt installed an unknown host is refused. The
handshake deadline is lifted while the question is open, because the user is reading, not stalling.

**`~/.ssh/config`** (`internal/sshconfig`) is read with `kevinburke/ssh_config`, which resolves
wildcards and first-value-wins. It resolves values through `Include` but does not list the hosts
an included file defines, so `aliases` reads those files again to enumerate them. Only concrete
`Host` names become entries; patterns with `*`, `?` or `!` are not servers.

### Choices that look arbitrary

- **`dialTimeout` is a constant.** Anything a user must configure before they can connect is a
  bug, not an option. Nothing lazyftp accepts on the command line is required to connect:
  `--verbose` and `--log-file` are diagnostic, `--no-nerd-fonts` and `--highlight-diff` change
  what's drawn but never what a server needs, and `--version` prints and exits.
- **FTPS certificates are verified.** The absence of `InsecureSkipVerify` is deliberate: a
  self-signed certificate fails loudly rather than being waved through.
- **A refused FTPS connection names two causes.** Servers without TLS refuse `AUTH TLS` with a
  `530`, the same reply they give a bad login, and the two cannot be told apart from the reply.
  Naming only one would send people to check a password that was never wrong.
- **The control dialogue goes to an injected `io.Writer`**, which `--verbose` points at a
  `shared.LineBuffer`. SFTP has no control dialogue to capture, so `SFTPClient` writes one line
  per request to the same writer (`> READDIR /x`, then `< READDIR /x ok` or `failed: …`): verbose
  is request-level there, wire-level for FTP. The UI drains both as `LogVerbose`, shown as `DEBUG`
  and dimmed, so neither reads like the app's own entries.

## Configuration and secrets

`internal/config` owns everything persisted between runs.

- **Location:** `config.toml` under `os.UserConfigDir()/lazyftp/`, so `$XDG_CONFIG_HOME` or
  `~/.config` on Linux, `%AppData%` on Windows, `~/Library/Application Support` on macOS.
- **Format:** TOML, hand-editable. A missing file is the first run and a malformed one yields
  the defaults plus an error for the Log; neither stops startup.
- **`max_transfers` caps simultaneous transfers.** Default 5, at most 10. `Config.TransferLimit`
  corrects a negative or oversized value and returns a note, which `App.WithConfig` writes to the
  Log; zero is the default, since an integer cannot be told from a missing key. The same number
  sizes the transfer queue and, for FTP, the connection pool (plus one, so browsing never waits).
- **Folder limits.** `max_transfer_depth` (64), `max_transfer_entries` (100000) and
  `max_transfer_bytes` (0, no limit) bound one folder job. `Config.WalkLimits` corrects a negative
  value to its default and returns a note per correction, which `App.WithConfig` logs;
  `handleConnected` passes the limits to `Manager.SetLimits`.
- **History is a separate file.** `history.toml` holds the last ten connections, rewritten after
  every successful connect; `config.toml` is the one people edit, and an app rewriting it that
  often would fight them. Both use the same `Config` type.
- **Secrets never touch the file.** `Connection` has no password field. Passwords live in the
  operating system keyring (Secret Service, Keychain, Credential Manager), keyed by
  `protocol://user@host:port`, so a favorite connects without asking. With no keyring available,
  `Secret` returns `ErrNoSecret` and the caller asks for the password as it does today.
- **A password lasts as long as something remembers it.** Saving a favorite with "remember" off
  removes the keyring entry, unless another favorite names the same server, since they share it.
  The connection form empties its password field when the host, the user or the protocol changes,
  so a password typed or loaded for one server is never sent to another.

## Themes

Colors are semantic tokens in `internal/ui/theme.go`, resolved against the terminal's light or dark
background by `SetTheme`. A user theme (`internal/theme`, loaded by `config.LoadTheme`) is laid over
that result token by token, so nothing a theme leaves out is lost, and every theme file is data:
adding one touches no code. `LoadTheme` looks for `<config dir>/lazyftp/themes/<name>.toml` first
and then at the themes embedded in the binary (`internal/theme/builtin`), so a user's file replaces
a shipped one of the same name.

`Parse` rejects what would otherwise do nothing silently: an unknown key, a color that is not
`#RGB` or `#RRGGBB`, a theme with no colors. A theme name becomes a file name, so `ThemePath`
refuses anything but letters, digits, `.`, `_` and `-`, and a leading dot, which keeps `theme =
"../config"` inside the directory.

`background` is applied through `tea.View.BackgroundColor`, which asks the terminal to change its
own background: the app still paints no background, and a terminal that ignores the request is not
an error. Two things depend on it. Light/dark detection re-asks the terminal on a 200 ms poll, and a
theme that changes the background would answer its own question, so a palette that names one stops
the detection (`themeFixed`); a theme naming a background in both palettes asks once to choose
(`themeOnce`), never again, so it cannot flip. And `NO_COLOR` is checked in `terminalBackground`,
because the renderer strips color escapes for it but the background is a terminal setting that
would slip past that.

`internal/theme/shipped_test.go` parses every shipped theme, the embedded ones and `docs/themes/`,
and holds `default.toml` to the contrast rule the built-in palette was chosen by: 4.5:1 for text,
also on the status bar, and 3:1 for borders. A ui test keeps that file identical to the palette in
`theme.go`, which makes the rule the palette's. Other themes are not held to it: a custom theme is
the user's taste, and Catppuccin Latte keeps its own pastels.

## Rules that are easy to break

Each of these was learned by breaking it. Some restate, as a rule you can scan, what earlier
sections explain at length. The code holds to all of them today.

**Nothing slow runs inside `Update`.** A network call in the update loop freezes the whole
interface for as long as the server takes, drawing nothing and accepting no keys, and a dial
against an unreachable host takes ten seconds. Return a `tea.Cmd` instead. The same applies to
`View`, which should only read state and never compute anything expensive.

**Never call `p.Send` from inside `Update`.** The channel is unbuffered, so it waits for a loop
that is waiting for you. If you need to hand data to the loop from code that runs inside it, park
it. `shared.LineBuffer` is the existing example.

**Recover in any goroutine you start yourself.** Bubble Tea recovers panics in the update loop
and in the goroutines it starts for commands, and restores the terminal on the way out. It knows
nothing about a goroutine started with `go`, and a panic there kills the process with the
terminal still in raw mode, leaving the user with an unusable shell. `transfer.Manager.guard` is
the pattern: it recovers, sends a `TransferErrorMsg` so the row stops reading as in progress, and
logs which file failed.

**Local and remote paths do not share code.** Remote paths are POSIX regardless of the machine
lazyftp runs on; local paths follow the host, which on Windows means backslashes and a `C:\` root
with no leading separator. `Panel` carries a `local` flag and picks `path/filepath` or `path`
accordingly. Using one for the other crashes on Windows the moment someone presses `-` in the
home directory.

**Every derived width and height can go negative.** The layout divides the terminal and subtracts
for borders and titles, so a narrow enough window produces negative numbers that reach
`strings.Repeat`, which panics, and slice expressions, which panic differently. Clamp at the point
of derivation. The current code does, and `TestRenderingSurvivesAnyTerminalSize` is what keeps it
that way.

**Widths do not follow the locale.** Unicode leaves the width of characters such as `…`, `°` and
`─` open: one cell, or two in an East Asian setting. go-runewidth decides by the locale. Lipgloss
and Bubble Tea count one, or two when `RUNEWIDTH_EASTASIAN=1` is set. A string truncated with one
and laid out with the other shifts columns and borders, so `internal/ui/helpers.go` makes
go-runewidth count as Lipgloss does. The cost is a terminal that draws them two cells wide, which
some do in those locales: lazyftp looks misaligned there until the variable is set.

**The `client` package returns errors and never prints.** What the user is told, and whether it
reaches the log panel or a file, is the UI's decision.

**`Update` returns a new `App`.** The model is a value; the panels are values inside it. Storing
a pointer to a panel or mutating one in place will appear to work and then lose changes, because
the loop keeps whatever `Update` returned rather than whatever you modified.

**Text from a server is never drawn as it came.** Lipgloss and the terminal act on the escape
sequences they find in a string, so a file name with one in it can retitle the window, write to the
clipboard or redraw the screen. Names, paths and messages go through `printable`
(`internal/ui/helpers.go`) before they are rendered or logged. `LogPanel.Add` applies it to every
message, which covers the Log panel and `--log-file` at once; the file rows, the path line, the
file info box and the Processes rows call it where they draw a name. The names themselves are not
changed, so a file with such a name can still be transferred.

**A name from a server is one path component.** A download builds its local path with
`filepath.Join`, and Join cleans `..` instead of refusing it, so a listing entry called
`../../outside` writes outside the download directory. `safeName` in `internal/transfer/manager.go`
has to accept a name before any path is built from it; a refused entry is logged and skipped.

**An FTP path cannot hold a line break or a NUL.** goftp ends each command with CRLF but does not
look inside the path, so a name with a line break in it becomes two commands. `checkPath` in
`internal/client/ftp.go` refuses such a path in every `FTPClient` method before anything is sent.
SFTP is binary and has no such problem.

## Known traps

Defects that exist today, listed because building on top of one is expensive to undo. Each has an
issue; when it is fixed, its entry here goes with it.

None at present.

## Running and testing it

```bash
go build -o lazyftp . && ./lazyftp
go build ./... && go vet ./... && go test ./...
```

CI runs those three on Linux and Windows for every pull request and for pushes to `main` and
`develop`, plus `go test -race` and a `gofmt` check on Linux. The race detector needs cgo, which
is not available on every runner. Windows is in the matrix deliberately: path handling differs
there, and the crash that put it in the matrix was reachable on the first keystroke of a fresh
install.

A second workflow runs `govulncheck` on the same events and every Monday, and fails when a
vulnerability is reachable from the code. The Go version is the one `go.mod` names, so it names a
release whose standard library is already patched. Pushing a tag builds the release with
GoReleaser, and Dependabot opens weekly pull requests for the modules and the actions.

`--verbose` puts the FTP control dialogue, or SFTP's request lines, in the Log panel, and `--log-file <path>` writes
everything the panel shows to a file as well. Together they are how a connection problem becomes
something readable, including one against a server you cannot reach yourself.

### What the tests cover, and how

There is no mocking framework and no fixtures. Three patterns carry almost everything:

**A stub for the `Client` interface.** `stubClient` in `internal/ui/app_test.go` implements the
interface with canned returns, which makes the update loop and the transfer manager testable with
no network. Whatever you add to the interface, add it there too.

**Driving the model with messages.** An `App` is a value, so a test constructs one, sends messages
through `Update`, and asserts on what comes back, with no terminal and no program required. The
connection tests work this way: they send an `Esc` key, then a `connectedMsg` carrying a stale
sequence number, and assert that the application did not connect.

Some tests are worth knowing about before changing what they guard:

- `TestRenderingSurvivesAnyTerminalSize` renders the whole application at every size from 0×0 to
  24×24. It asserts nothing about appearance, and reaching the end without a panic is the assertion.
  Layout changes should be run against it first.
- `TestTabbingReachesEveryFieldAndWrapsAround` walks the connection bar's focus cycle. The
  protocol field has no text input behind it, and focusing the empty slot standing in for one
  panics.
- `protocol_test.go` and `progress_test.go` cover pure logic: default ports, cycling, and the
  progress wrapper's seeking.

**A fake server, where the protocol itself is the subject.** `fakeFTP` in
`internal/client/ftpserver_test.go` is a small FTP server that records every command line it
receives, serves a chosen `LIST` and can announce another address in a PASV reply, so a test can say
which commands did and did not reach the wire. The SFTP side has `testServer` in
`sftp_recover_test.go`, which can also cut its connections on demand.

Tests are worth writing where logic is pure or reachable by message. Anything that needs a real
server is verified by hand against one, and said plainly when it has not been.
