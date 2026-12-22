<div align="center">

<img src="https://capsule-render.vercel.app/api?type=waving&color=0:1E1E1E,100:5DCAA5&height=200&text=lazyftp&fontSize=50&fontAlignY=35&desc=A%20keyboard-driven%20TUI%20client%20for%20FTP%2C%20FTPS%20and%20SFTP&descAlignY=55&fontColor=F5F5F0" width="100%" />

<!-- readme-gen:start:badges -->
[![Release](https://img.shields.io/github/v/release/MawCeron/lazyftp?style=for-the-badge)](https://github.com/MawCeron/lazyftp/releases/latest)
[![Go](https://img.shields.io/badge/Go-1.26.10+-00ADD8?style=for-the-badge&logo=go)](https://go.dev)
[![Build](https://img.shields.io/github/actions/workflow/status/MawCeron/lazyftp/ci.yml?style=for-the-badge)](https://github.com/MawCeron/lazyftp/actions)
[![License](https://img.shields.io/github/license/MawCeron/lazyftp?style=for-the-badge)](LICENSE)
<!-- readme-gen:end:badges -->

<!-- readme-gen:start:tech-stack -->
<p align="center">
  <img src="https://skillicons.dev/icons?i=go,linux,windows,apple&theme=dark" alt="Go on Linux, Windows and macOS" />
</p>
<!-- readme-gen:end:tech-stack -->

![Stars](https://img.shields.io/github/stars/MawCeron/lazyftp?style=flat&logo=github)
![Forks](https://img.shields.io/github/forks/MawCeron/lazyftp?style=flat)
![Issues](https://img.shields.io/github/issues/MawCeron/lazyftp?style=flat)
![Last commit](https://img.shields.io/github/last-commit/MawCeron/lazyftp?style=flat)

<img src="assets/demo.gif" alt="lazyftp connecting over SFTP, then uploading a local file and downloading a remote one, both panels refreshing live" width="100%">

<sub>Recorded with <a href="https://github.com/charmbracelet/vhs">VHS</a>, see <a href="assets/demo.tape">assets/demo.tape</a>.</sub>

</div>

If you live in the terminal and keep switching to a GUI client just to move files around, **lazyftp** is for you. It is inspired by [lazygit](https://github.com/jesseduffield/lazygit): two panels, real-time progress and everything from the keyboard.

<img src="https://capsule-render.vercel.app/api?type=rect&color=0:1E1E1E,100:5DCAA5&height=1" width="100%" />

## Built with

[![Bubbletea](https://img.shields.io/badge/bubbletea-v2.0.8-gray?style=for-the-badge)](https://github.com/charmbracelet/bubbletea)
[![Bubbles](https://img.shields.io/badge/bubbles-v2.1.1-gray?style=for-the-badge)](https://github.com/charmbracelet/bubbles)
[![Lipgloss](https://img.shields.io/badge/lipgloss-v2.0.6-gray?style=for-the-badge)](https://github.com/charmbracelet/lipgloss)

<img src="https://capsule-render.vercel.app/api?type=rect&color=0:1E1E1E,100:5DCAA5&height=1" width="100%" />

## Highlights

<table>
<tr>
<td width="50%" valign="top">

### Three protocols
FTP, FTPS and SFTP. SFTP works with the ssh-agent, key files and verified host keys, and a session that the server drops reopens itself.

</td>
<td width="50%" valign="top">

### Connect in a keystroke
Favorites, recent connections and the servers in `~/.ssh/config` from one dialog, or `lazyftp user@host` from the shell. Passwords stay in the system keyring.

</td>
</tr>
<tr>
<td width="50%" valign="top">

### Two panels
Local and remote side by side, down to an 80x24 terminal. Sort by name, size or date, filter by fuzzy match, jump to a path, and `--highlight-diff` marks what differs between the two.

</td>
<td width="50%" valign="top">

### Transfers you can watch
Real-time progress with the direction, speed and time left shown, recursive directories, and batches of selected files with `U` and `D`, whichever panel you are in.

</td>
</tr>
<tr>
<td width="50%" valign="top">

### File operations
Create, rename and delete files and directories on either panel. Over SFTP you can also change the permissions of remote files. Hidden files stay hidden until you toggle them, per panel.

</td>
<td width="50%" valign="top">

### Made for the keyboard
Vim-style keys and arrows, a help screen on `?`, a hints bar that follows the context, and themes from a file, with Catppuccin Mocha and Latte built in.

</td>
</tr>
</table>

A scrollable log keeps every transfer and connection event, and a process list shows what is running.


## Installation

### Download a binary

Packages and archives for Linux, macOS and Windows are on the
[latest release](https://github.com/MawCeron/lazyftp/releases/latest), for both x86-64 and arm64.
No Go toolchain needed.

Debian, Ubuntu:

```bash
sudo dpkg -i lazyftp_*_linux_amd64.deb
```

Fedora, RHEL, openSUSE:

```bash
sudo rpm -i lazyftp_*_linux_amd64.rpm
```

Anywhere else, unpack the archive and put `lazyftp` somewhere on your `PATH`.

### From source

```bash
git clone https://github.com/MawCeron/lazyftp.git
cd lazyftp
go build -o lazyftp .
```

Building needs Go 1.26.10 or later. The standard library of earlier 1.26 releases has
vulnerabilities, so `go.mod` requires the patched one; with the default settings the `go` command
fetches that toolchain by itself.

### With go install

```bash
go install github.com/MawCeron/lazyftp@latest
```

<img src="https://capsule-render.vercel.app/api?type=rect&color=0:1E1E1E,100:5DCAA5&height=1" width="100%" />

## Usage

```bash
lazyftp                              # opens the connection dialog
lazyftp nas                          # a favorite, or a Host from ~/.ssh/config
lazyftp ana@nas.lan                  # user@host, FTP unless the port or scheme says otherwise
lazyftp ana@nas.lan:22               # port 22 means SFTP, 990 means FTPS
lazyftp sftp://ana@nas.lan:2222      # the scheme is explicit: ftp, ftps or sftp
lazyftp -i ~/.ssh/work sftp://nas    # a private key for this connection
```

The local panel opens in the directory you ran it from.

A destination connects at once when nothing more is needed: a stored password, or SFTP with an
agent or key. Otherwise the connection dialog opens filled in, on the Pass field. The password is
never accepted on the command line, so it stays out of your shell history: `user:pass@host` is
refused. A saved name wins over a host of the same name. Flags go before the destination, and an
invalid one prints the usage and exits with status 2.

| Flag | What it does |
|------|--------------|
| `--verbose` | Show the FTP control dialogue in the Log panel. SFTP has no such dialogue, so it shows one line per request instead (see Troubleshooting) |
| `--log-file <path>` | Write the log to a file as well, appending to it. A new file is created readable only by you, and an existing one is tightened to match |
| `--no-nerd-fonts` | Use plain Unicode symbols instead of Nerd Font icons |
| `--highlight-diff` | Mark files that differ between Local and Remote (by name, and by size when both share a name) |
| `-i`, `--identity <path>` | SFTP private key to try first |
| `--protocol <ftp\|ftps\|sftp>` | Protocol for the destination, when it has no scheme |
| `--version` | Print the version and exit |

### Connecting

Press `Ctrl+L` to open the connection dialog:

| Field | Description |
|-------|-------------|
| Proto | `FTP`, `FTPS` or `SFTP` — cycle with `←` / `→` |
| Host | Server hostname or IP |
| User | Username |
| Pass | Password |
| Port | Leave empty for the protocol's default: `21` for FTP and FTPS, `22` for SFTP |
| Key | Optional, SFTP only: path to a private key (`~` works). Tried before the agent and the default keys. If it is encrypted, type its passphrase in Pass |

Press `Enter` to connect, `Esc` to close the dialog or give up on an attempt that is taking too
long. Once connected, the status line shows the protocol, user, host and connection state.

After login, the Remote panel opens in the directory the server puts you in, usually your home, instead of `/`. If the server cannot say, the panel opens `/` and the Log says so: `Could not read the server's working directory (<error>); opening /`.

Changing the host, the user or the protocol empties the Pass field, so a password typed or loaded
for one server is never sent to another.

FTPS certificates are verified, so a server with a self-signed certificate is refused.

FTPS on port `990` is implicit: TLS starts as soon as the connection opens, as servers on that port
expect. On any other port, `21` included, lazyftp connects in plaintext and asks for TLS with
`AUTH TLS` (explicit FTPS).

### Plain FTP

Plain FTP sends the user name, the password and every file unencrypted, so anyone on the network
path can read them. The dialog starts on it, and any port other than 22 or 990 selects it, because
it is what the most servers offer. lazyftp warns about it in the dialog, in the status line while
it connects, and in the Log. Prefer SFTP or FTPS whenever the server offers either.

Plain FTP is still the only choice for a server that offers nothing else, such as some older
hosting plans and network devices. On a network you trust, like a home LAN, the risk is smaller.

### Servers from `~/.ssh/config`

Every concrete `Host` entry in `~/.ssh/config` shows up in the `Ctrl+O` list after your favorites,
tagged `ssh`, with its `HostName`, `User`, `Port` and `IdentityFile` filled in. `Include` is
followed and wildcard blocks such as `Host *` apply the way `ssh` applies them. The file is only
read, never written, and a missing or broken one is ignored. These entries cannot be deleted from
lazyftp; `Ctrl+S` after filling one saves your own copy. `ProxyJump`, `ProxyCommand` and `Match`
are not supported.

### Recent connections

Every successful connection is remembered — protocol, host, port and user, never the password.
`Ctrl+R` in the dialog lists the last ten, most recent first; `Enter` connects and `e` fills the
form to edit it first. They live in `history.toml` next to `config.toml`. A server that is also a
favorite gets its keyring password filled in too.

### Favorites

`Ctrl+S` in the dialog saves the current host, user, port and protocol under a name. The
suggested name never collides with an existing one, and typing one that exists asks before
replacing it, showing the old favorite next to the new. `Ctrl+O` lists your favorites: `Enter`
connects, `e` fills the form to edit it first, `d` deletes one. Favorites live in `config.toml`
under your config directory (`~/.config/lazyftp/` on Linux).

The password is never written to that file. While saving, `Tab` toggles "remember password",
which stores it in the system keyring (Secret Service, Keychain or Credential Manager) so the
favorite connects without asking. Saving with it off removes the stored password, unless another
favorite uses the same server. `Enter` on a favorite with no stored password opens the form on the
Pass field, except for SFTP, which tries the agent and your keys first. Without a keyring the
favorite is still saved and the password is asked each time; the Log says so.

### Transferring files

1. Navigate to the file or directory you want to transfer
2. Optionally mark multiple files with `Space`
3. Press `t` to transfer, or `U`/`D` to upload/download whichever side has marked files
   regardless of which panel has focus

If you are in the **local panel**, the file will be uploaded to the current remote path. If you are
in the **remote panel**, it will be downloaded to the current local path.

At most 5 transfers run at once; the rest wait their turn, in the order they were queued, and show
as `queued` in the Processes panel. A folder counts as one transfer. To change the limit, set
`max_transfers` in `config.toml` (at most 10; a value outside the range is corrected and the
correction is written to the Log):

```toml
max_transfers = 3
```

A folder transfer stops when it goes deeper than 64 folder levels or past 100,000 files and
folders, so a server that lists a folder inside itself cannot keep it running forever. It can also
stop past a total size, which has no limit by default. Files already transferred stay, and the Log
names the limit, for example `Stopped photos: more than 64 folder levels (max_transfer_depth)`. The
limits go in `config.toml`; a negative value is replaced by the default and the Log says so:

```toml
max_transfer_depth = 64
max_transfer_entries = 100000
max_transfer_bytes = 10737418240  # 10 GB; 0 or absent means no limit
```

Before each download, lazyftp checks the free space on the local disk. A file that does not fit
fails with `Not enough space for <name>`, and the rest of a folder goes on.

When a transfer finishes, the Log says which way it went, how much moved and how long it took, for example `Uploaded report.pdf: 45.2 MB in 3.2s`. A folder ends with one line for the whole tree, such as `Uploaded photos: 42 files, 1.2 GB in 3m 10s`, with `, 2 failed` and `, 1 skipped` added when there are any. Queueing more than one file or folder at once logs how many: `Queued 12 files and 1 folder`.

The Processes panel's title counts the transfers it lists: `Processes · 31/38 done`, plus `· 2 failed` when some failed. Cancelled transfers are left out. A running transfer shows its speed and, after a few seconds, the time left, for example `4.2 MB/s  1m 20s`. The speed and the time update once a second. A transfer that has moved no data for 5 seconds shows `stalled` instead.

Press `c` to cancel a transfer. A list of the transfers running or queued opens: `Enter` on one
asks to confirm, a second `Enter` cancels it and `Esc` goes back. Cancelling a folder stops it at
its next file and keeps the files already done. A cancelled transfer deletes the partial file it
left behind and shows as cancelled in the Processes panel, not as an error. Every transfer is
written to a hidden `.<name>.part` file next to the destination and renamed when it is complete,
so a transfer that fails or is cancelled leaves the file it was replacing as it was.

Quitting with `q` or `Ctrl+C` while transfers are running or queued asks first and says how many.
`Enter` cancels them, waits up to 5 seconds for each to delete its partial file, then quits. `Esc`
goes back, and a second `Ctrl+C` quits at once. If a partial file may remain (one that could not be
deleted in time, or an upload that could not be moved into place), lazyftp prints its path when
the screen closes. With nothing in flight, `q` quits immediately.

Transfers that were still queued or running when you quit are written to
`pending.toml`, next to `history.toml` in the config directory. The next time you connect to the
same server, lazyftp lists them: `Enter` queues them again as new transfers, `d` discards them, and
`Esc` keeps them for the next connection. Nothing is written when you disconnect with `Ctrl+X`, and
a missing or unreadable file never stops lazyftp from starting.

When a file you transfer already exists at the destination, lazyftp asks before writing anything:
`o` overwrites it, `s` skips it and `r` transfers it under the first free numbered name
(`report.pdf.1`, then `report.pdf.2`). When several files in a batch exist, `a` gives the same
answer to all of them. `Esc` abandons the batch and nothing is queued. A folder that already
exists gets one question: overwrite or skip the files that exist inside it, ask about them one by
one (`f`), or rename the whole folder (`photos.1`). Subfolders that exist are merged into.

In one-by-one mode the transfer pauses at each file that exists while the other transfers keep
running. There `Esc` skips the file, `a` applies the answer to the rest of the folder and `c`
cancels the transfer. A file that appears after the panel was listed is asked about the same way.
A file never replaces a folder of the same name, or the reverse, so only skip and rename are
offered. Skipped and renamed files are written to the Log. When downloading on Windows and macOS,
names that differ only in case count as the same file, and so do two remote files that would land
on one local name.

A name the server sends that is not a single file name, such as `..` or one with a slash in it, is
skipped and written to the Log, and the rest of the folder goes on. Control characters and
bidirectional overrides in names, paths and messages are shown as `?`.

### Themes

Colors can be replaced by a theme: a TOML file in a `themes` directory next to `config.toml`
(`~/.config/lazyftp/themes/` on Linux). Pick one by name in `config.toml`, without the extension,
and restart:

```toml
theme = "catppuccin-mocha"   # built in, like "catppuccin-latte"; a file of the same name in your
                             # themes directory replaces it
```

Adding a theme is adding a file, no code involved. A theme has a `[dark]` and a `[light]` table,
used according to your terminal's background, and each names any of the 13 tokens as `#RGB` or
`#RRGGBB`; one it leaves out keeps the built-in color, and it may define only one table.
[`docs/themes/default.toml`](docs/themes/default.toml) lists every token with its current value and
what it colors, and [`docs/themes/borland.toml`](docs/themes/borland.toml) is a complete example.

`background` is the one token that is not a color lazyftp draws with: it asks the terminal for that
background while lazyftp runs, for themes that need one (Borland's blue). When a palette sets it,
lazyftp stops asking the terminal whether it is light or dark, since the theme has already chosen;
if both palettes set it, the terminal is asked once to pick between them. Terminals that ignore
the request keep their own background.

A theme that cannot be loaded, because it is missing or has a bad color or a misspelled key, is
explained on the console before anything else, which then waits three seconds and starts lazyftp
with the default colors; the Log keeps the line too. Nothing else is limited. `NO_COLOR` wins over
any theme, background included.

<img src="https://capsule-render.vercel.app/api?type=rect&color=0:1E1E1E,100:5DCAA5&height=1" width="100%" />

## Keybindings

The full reference — every binding, grouped by context — is also one keystroke away in the app:
press `?`.

### Global

| Key | Action |
|-----|--------|
| `Ctrl+L` | Open the connection dialog |
| `Ctrl+X` | Disconnect without quitting; refused while a transfer is running |
| `?` | Help screen; scroll with `j`/`k` and `PgUp`/`PgDn`, `Esc` or `?` closes it |
| `Tab` | Switch panel within the current group (Local/Remote, or Log/Processes) |
| `Shift+Tab` | Switch between the Local/Remote group and the Log/Processes group |
| `U` / `D` | Upload / download whichever side has marked files, regardless of focus |
| `c` | Cancel a transfer: pick it from the ones running or queued, then confirm |
| `q` / `Q` | Quit; asks first if transfers are running |
| `Ctrl+C` | Quit from anywhere, including the dialogs. With transfers running it asks first; pressed again, it quits at once |

### File panels (Local, Remote)

| Key | Action |
|-----|--------|
| `j` / `↓`, `k` / `↑` | Move down / up |
| `l` / `Enter` | Open directory, or show a file's exact size and full timestamp |
| `h` / `-` / `Backspace` | Go up one level |
| `Space` | Mark / unmark file or directory |
| `t` | Transfer (upload or download depending on active panel) |
| `r` | Refresh the current directory listing |
| `s` / `S` | Cycle sort column / reverse sort direction |
| `:` | Jump to a path by typing it — `Enter` to go, `Esc` to cancel |
| `/` | Fuzzy-filter the listing — `Esc` to clear |
| `Ctrl+H` | Show / hide hidden (dot) files; hidden by default |
| `Ctrl+N` | Create a directory — `Enter` to confirm, `Esc` to cancel |
| `F2` | Rename the selected file or directory — `Enter` to confirm, `Esc` to cancel |
| `d` | Delete the selected or marked files — `Enter` to confirm, `Esc` to cancel |
| `m` | Change the permissions of the selected or marked files (SFTP only) — type the mode in octal, `Enter` to apply, `Esc` to cancel |

### Log & Processes

| Key | Action |
|-----|--------|
| `↑`/`k`, `↓`/`j` | Scroll up / down |
| `b`/`pgup`, `f`/`pgdn` | Page up / down |
| `Tab` | Switch between Log and Processes |

### Connection dialog

| Key | Action |
|-----|--------|
| `Tab` | Next field |
| `Shift+Tab` | Previous field |
| `←` / `→` / `Space` | Change protocol (on the Proto field) |
| `Enter` | Connect |
| `Ctrl+S` / `Ctrl+O` | Save the connection as a favorite / open the favorites list |
| `Ctrl+R` | Open the recent connections |
| `Esc` | Close, or abandon an attempt in progress |

<img src="https://capsule-render.vercel.app/api?type=rect&color=0:1E1E1E,100:5DCAA5&height=1" width="100%" />

## Troubleshooting

**A connection fails and you want to know why.** Both flags together put the whole exchange in a
file you can attach to an issue. Passwords are masked.

```bash
lazyftp --verbose --log-file lazyftp.log
```

Verbose lines are marked `DEBUG` and drawn dimmer than the app's own entries. For FTP and FTPS they
are the raw control dialogue, command by command. SFTP has no equivalent, since it runs as a
subsystem inside an encrypted SSH channel, so its verbose output is at the level of requests, not
of the wire: connecting, the host key and authentication method, then `READDIR`, `PUT`, `GET`,
`MKDIR`, `RENAME` and `REMOVE` each with its result, and a lost session being reopened.

**FTPS is refused and the credentials are right.** The server most likely does not offer TLS.
Connect over `FTP` instead.

<img src="https://capsule-render.vercel.app/api?type=rect&color=0:1E1E1E,100:5DCAA5&height=1" width="100%" />

## Architecture

<!-- readme-gen:start:architecture -->
```mermaid
graph LR
    UI["ui<br/>screen and keystrokes"] --> Client["client<br/>FTP, FTPS, SFTP"]
    UI --> Transfer["transfer<br/>background uploads and downloads"]
    Transfer --> Client
    UI --> Config["config<br/>config.toml, history, keyring"]
    Config --> Theme["theme<br/>file format and built-in themes"]
    SSH["sshconfig<br/>~/.ssh/config hosts"] --> Config
    UI --> Model["model<br/>FileInfo"]
    Client --> Model
```
<!-- readme-gen:end:architecture -->

## Project structure

```
lazyftp/
├── .github/
│   ├── workflows/     CI on Linux and Windows, the vulnerability scan, and the release build
│   └── dependabot.yml Weekly updates for the modules and the actions
├── assets/            The demo recording, its fixtures and the throwaway SFTP server it uses
├── docs/              Contributor documentation, the security policy, and example themes
├── internal/
│   ├── client/        FTP, FTPS and SFTP behind one interface
│   ├── config/        config.toml, the history, themes by name, the keyring
│   ├── model/         FileInfo — one entry in a listing, local or remote
│   ├── shared/        Messages and progress wrappers used across packages
│   ├── sshconfig/     Hosts from ~/.ssh/config, read as connections
│   ├── theme/         The theme file format, and the themes built into the binary
│   ├── transfer/      Uploads and downloads, running in the background
│   └── ui/            The Bubble Tea model, the panels and every keystroke
├── CHANGELOG.md
├── LICENSE
├── ROADMAP.md
├── go.mod
└── main.go
```

<img src="https://capsule-render.vercel.app/api?type=rect&color=0:1E1E1E,100:5DCAA5&height=1" width="100%" />

## Project health

<!-- readme-gen:start:health -->
| Category | Status | Score |
|:---------|:------:|------:|
| Tests | ████████████████████ | 100% |
| CI/CD | ████████████████████ | 100% |
| Security | ████████████████████ | 100% |
| Type safety | ████████████████████ | 100% |
| Documentation | ████████████████████ | 100% |

> **Overall: 100%.** About 480 test functions, CI on Linux and Windows, a vulnerability scan workflow and a release build, a security policy, and architecture, style and contributing guides. There is no coverage report.
<!-- readme-gen:end:health -->

<img src="https://capsule-render.vercel.app/api?type=rect&color=0:1E1E1E,100:5DCAA5&height=1" width="100%" />

## Roadmap

| Release | Focus |
|---------|-------|
| v0.1.2 | FTP connectivity and stability |
| v0.2.0 | TUI overhaul — responsive layout, sort/filter/jump, help screen |
| v0.3.0 | File operations — rename, delete, create directories |
| v0.4.0 | Connections and authentication — favorites, history, SSH keys, themes |
| v0.5.0 | Transfer queue, safe writes and permissions |
| v0.6.0 | Interoperability — implicit FTPS, the rest of ssh_config, keyboard-interactive, UTF-8 over FTP |

See [ROADMAP.md](ROADMAP.md) for what each release contains and why, or the
[milestones](https://github.com/MawCeron/lazyftp/milestones) for progress.

<img src="https://capsule-render.vercel.app/api?type=rect&color=0:1E1E1E,100:5DCAA5&height=1" width="100%" />

## Documentation

| Resource | What it covers |
|----------|----------------|
| [CHANGELOG.md](CHANGELOG.md) | What changed in each release |
| [ROADMAP.md](ROADMAP.md) | What each release is for, and why the issues are ordered as they are |
| [docs/architecture.md](docs/architecture.md) | Where things live, how a keystroke becomes a transfer, the rules that are easy to break |
| [docs/style.md](docs/style.md) | What a patch is expected to look like — comments, naming, errors, tests |
| [.github/CONTRIBUTING.md](.github/CONTRIBUTING.md) | Picking up an issue, branching, commits, and what is in scope |
| [.github/SECURITY.md](.github/SECURITY.md) | How to report a vulnerability privately, and which versions get fixes |

<img src="https://capsule-render.vercel.app/api?type=rect&color=0:1E1E1E,100:5DCAA5&height=1" width="100%" />

## Contributing

Pull requests are welcome — see [CONTRIBUTING.md](.github/CONTRIBUTING.md).

For anything larger than a fix, open an issue before writing code.

To report a vulnerability, do not open an issue: follow [SECURITY.md](.github/SECURITY.md).

<a href="https://github.com/MawCeron/lazyftp/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=MawCeron/lazyftp" alt="Contributors" />
</a>

<img src="https://capsule-render.vercel.app/api?type=rect&color=0:1E1E1E,100:5DCAA5&height=1" width="100%" />

## License

Distributed under the MIT License. See [LICENSE](LICENSE) for more information.

<!-- readme-gen:start:footer -->
<div align="center">

<img src="https://capsule-render.vercel.app/api?type=waving&color=0:1E1E1E,100:5DCAA5&height=100&section=footer" width="100%" />

Built by [Mauricio Cerón Medina](https://github.com/MawCeron)

</div>
<!-- readme-gen:end:footer -->
