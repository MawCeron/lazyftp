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

<img src="assets/demo.gif" alt="lazyftp connecting over SFTP, then uploading three large files one at a time: the running one shows its speed and time left, the others wait as queued, and one queued transfer is cancelled from the list" width="100%">

<sub>Recorded with <a href="https://github.com/charmbracelet/vhs">VHS</a>, see <a href="assets/demo.tape">assets/demo.tape</a>.</sub>

</div>

If you live in the terminal and keep switching to a GUI client just to move files around, **lazyftp** is for you. It is inspired by [lazygit](https://github.com/jesseduffield/lazygit): two panels, real-time progress and everything from the keyboard. The documentation is at [mawceron.dev/lazyftp/docs](https://mawceron.dev/lazyftp/docs).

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

Flags go before the destination. `--verbose` and `--log-file <path>` record what the server says, `-i <path>` picks an SFTP key, and `--highlight-diff` marks files that differ between the panels. The full list is in [Configuration](docs/configuration.md).

### Essential keys

| Key | Action |
|-----|--------|
| `Ctrl+L` | Open the connection dialog |
| `Tab` | Switch between the Local and Remote panels |
| `j` / `k`, `l` / `h` | Move, open a folder, go up |
| `Space` | Mark a file or folder |
| `t` | Transfer the marked files, or the one under the cursor |
| `?` | Help screen with every key |
| `q` | Quit |

Every key is listed in [Keybindings](docs/keybindings.md). Connecting, working with files, transfers, themes and troubleshooting each have a page in [docs/](docs/index.md).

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

The same guides are published at [mawceron.dev/lazyftp/docs](https://mawceron.dev/lazyftp/docs). The table links to the copies in this repository.

| Resource | What it covers |
|----------|----------------|
| [docs/getting-started.md](docs/getting-started.md) | Install lazyftp and check that it works |
| [docs/index.md](docs/index.md) | Your first transfer, and a map of the guides |
| [docs/connecting.md](docs/connecting.md) | FTP, FTPS and SFTP, favorites, recents and `~/.ssh/config` |
| [docs/files.md](docs/files.md) | Moving around, sorting, filtering and changing files |
| [docs/transfers.md](docs/transfers.md) | Uploading, downloading, existing files, cancelling and pending transfers |
| [docs/keybindings.md](docs/keybindings.md) | Every key |
| [docs/configuration.md](docs/configuration.md) | Flags, `config.toml` and where lazyftp keeps its files |
| [docs/theming.md](docs/theming.md) | Changing the colors |
| [docs/troubleshooting.md](docs/troubleshooting.md) | Why a connection or a transfer fails |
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
