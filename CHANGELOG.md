# Changelog

All notable changes to lazyftp are recorded here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Fixed

- The text on the colored pills in the top and bottom bars (`SFTP`, the version, `3 MARKED`, `OFFLINE`) was hard to read on some colors, such as the yellow of the marked count. It is now near black or near white, whichever contrasts more with the pill.
- On a light terminal, the log lines written at startup kept the dark theme's colors and looked faded, because the terminal reports its background after they are drawn. The Log is now drawn again when the colors change.
- Under a Chinese, Japanese or Korean locale, a file name with a character such as `°` or `×` moved the size and date of its row to the left, and shortened paths could lose a character too many. Widths no longer depend on the locale. If your terminal draws such characters two cells wide, set `RUNEWIDTH_EASTASIAN=1`.

## [0.5.1] - 2026-12-22

A fix for SFTP on Windows: a dropped connection now reopens the session.

### Fixed

- On Windows, SFTP did not reopen the session after a dropped connection. Windows words its socket errors differently, so the loss went unrecognised and the operation failed with the socket error. It now recognises them and reopens the session, as on other systems.

## [0.5.0] - 2026-12-22

Transfers can be cancelled, and by default five run at once. lazyftp asks before overwriting a file, writes each transfer to a temporary file first, shows speed and time left, and logs how long each one took. Folder transfers have limits on depth, entries and size. The Remote panel opens in your login directory, and over SFTP you can change permissions. Transfers left unfinished when you quit are offered back the next time you connect to the same server. The documentation now has its own guides under `docs/`.

### Added

- Transfers can be cancelled. `c` opens a list of the transfers running or queued; `Enter` picks
  one and a second `Enter` cancels it. A cancelled folder stops at its next file, and the partial
  file a cancellation leaves is deleted. ([#44](https://github.com/MawCeron/lazyftp/issues/44))
- At most 5 transfers run at once and the rest wait, shown as `queued` in the Processes panel. A
  folder counts as one. The limit is `max_transfers` in `config.toml`, up to 10.
  ([#44](https://github.com/MawCeron/lazyftp/issues/44))
- lazyftp asks before a transfer replaces a file that already exists at the destination. Before
  anything is queued, you choose to overwrite it, skip it or transfer it under a numbered name
  (`report.pdf.1`), and can give one answer to the whole batch. A folder that exists gets one
  question, which can also ask file by file while the transfer runs. Skipped and renamed files are
  written to the Log. ([#45](https://github.com/MawCeron/lazyftp/issues/45))
- A folder transfer stops past 64 folder levels or 100,000 entries, so a server that lists a folder
  inside itself cannot keep it running forever. A limit on the total size is also available, off
  by default. The limits are `max_transfer_depth`, `max_transfer_entries` and `max_transfer_bytes`
  in `config.toml`. Before each download, lazyftp checks that the file fits on the local disk.
  ([#104](https://github.com/MawCeron/lazyftp/issues/104))
- The Processes panel title shows how many transfers are done out of all it lists, for example
  `Processes · 31/38 done`, and how many failed. Queueing a batch logs how many files and folders
  it holds. ([#88](https://github.com/MawCeron/lazyftp/issues/88))
- Running transfers show their speed and the estimated time left in the Processes panel, refreshed
  once a second. A transfer that moves no data for 5 seconds shows `stalled`.
  ([#46](https://github.com/MawCeron/lazyftp/issues/46))
- The Remote panel opens in the working directory the server reports after login, usually the
  user's home, instead of always `/`. If the server does not report one, it opens `/` and the Log
  says why. ([#94](https://github.com/MawCeron/lazyftp/issues/94))
- `m` in the Remote panel changes the permissions of the selected or marked files over SFTP. Type
  the mode in octal, such as `644` or `0644`, and press `Enter`. FTP and FTPS report that the
  operation is unavailable. ([#10](https://github.com/MawCeron/lazyftp/issues/10))
- Transfers still queued or running when you quit are remembered. The next time you connect to the
  same server, lazyftp lists them and `Enter` queues them again as new transfers, `d` discards
  them, and `Esc` keeps them for later.
  ([#6](https://github.com/MawCeron/lazyftp/issues/6))

### Changed

- The Log line for a finished transfer now says whether it was an upload or a download, how large
  the file was and how long it took, for example `Uploaded report.pdf: 45.2 MB in 3.2s`. A folder
  transfer ends with one summary line that counts its files, its failures and its skipped files.
  ([#87](https://github.com/MawCeron/lazyftp/issues/87))
- Updated `golang.org/x/crypto` to 0.62.0, `charm.land/bubbletea/v2` to 2.4.1,
  `github.com/mattn/go-runewidth` to 0.0.33 and `github.com/zalando/go-keyring` to 0.2.9.
  ([#133](https://github.com/MawCeron/lazyftp/pull/133),
  [#134](https://github.com/MawCeron/lazyftp/pull/134),
  [#135](https://github.com/MawCeron/lazyftp/pull/135),
  [#138](https://github.com/MawCeron/lazyftp/pull/138),
  [#139](https://github.com/MawCeron/lazyftp/pull/139),
  [#140](https://github.com/MawCeron/lazyftp/pull/140),
  [#141](https://github.com/MawCeron/lazyftp/pull/141))

### Fixed

- A transfer that failed or was cancelled while replacing a file destroyed the original, and
  could leave a partial file under the final name. Files are now written to a hidden
  `.<name>.part` next to the destination and moved into place only when complete. A transfer whose
  byte count differs from the file's size at that moment is an error. If the server will not
  rename over the old file, lazyftp deletes it and renames again; if that also fails, the new file
  stays as `.<name>.part` and the Log says so. Over SFTP, a replaced file keeps its permissions.
  ([#103](https://github.com/MawCeron/lazyftp/issues/103))
- Quitting with transfers running killed them without asking and left their partial files behind.
  `q` and `Ctrl+C` now ask first and say how many are affected. Confirming cancels them, waits up
  to 5 seconds for each to delete its partial file, and lists any that remain when lazyftp exits.
  ([#47](https://github.com/MawCeron/lazyftp/issues/47))
- A transfer that crashed stayed "in progress" in the Processes panel for the rest of the
  session. Its row is now marked as failed.
- On Windows and macOS, a download replaced a file whose name differed only in case, such as
  `Report.pdf` over `report.pdf`, without asking, and two remote files such as `a.txt` and `A.txt`
  ended up as one local file. Both now get the same question as any file that exists, and renaming
  picks a name that is free whichever the case. Uploads are not affected.
  ([#137](https://github.com/MawCeron/lazyftp/issues/137))

## [0.4.4] - 2026-12-08

FTPS fixes on top of v0.4.3. FTPS works with servers that require TLS session resumption, such as
vsftpd and FileZilla Server, and port 990 now speaks implicit TLS. When a certificate is rejected,
the error says so. The dependencies are updated.

### Fixed

- FTPS data connections now resume the control connection's TLS session. Each one used to start
  a new session, which vsftpd (by default) and FileZilla Server refuse, so login worked but every
  listing and transfer failed with `522 session reuse required`.
  ([#131](https://github.com/MawCeron/lazyftp/issues/131))
- FTPS on port 990 now uses implicit TLS, which is what servers on that port speak. Port 990 was
  already taken to mean FTPS, but the client connected in plaintext and sent `AUTH TLS`, so an
  implicit server saw no TLS handshake and the connection failed or waited until it timed out.
  TLS now starts as soon as the connection opens on 990, with the certificate verified as before;
  on any other port FTPS stays explicit. ([#108](https://github.com/MawCeron/lazyftp/issues/108))
- When an FTPS server's certificate fails verification, the error now says only that. It used to
  suggest first that the credentials might be wrong or that the server might not offer TLS, which
  sent people to check their password for a certificate problem.

### Changed

- Dependencies updated: Bubble Tea 2.2.0, Bubbles 2.2.2, Lip Gloss 2.1.1, pkg/sftp 1.13.13,
  golang.org/x/crypto 0.59.0 and goftp 0.1.2. goftp's errors now keep their cause, which is how
  lazyftp tells a rejected certificate from a wrong password.
  ([#124](https://github.com/MawCeron/lazyftp/pull/124),
  [#126](https://github.com/MawCeron/lazyftp/pull/126),
  [#127](https://github.com/MawCeron/lazyftp/pull/127),
  [#128](https://github.com/MawCeron/lazyftp/pull/128),
  [#129](https://github.com/MawCeron/lazyftp/pull/129))

## [0.4.3] - 2026-11-04

Hardening on top of v0.4.2. A server can no longer use the Unicode text-direction controls to
disguise a file's extension, and the interface libraries are brought up to date.

### Security

- The Unicode bidirectional controls (U+202A to U+202E, U+2066 to U+2069) are invisible but
  reverse the order of everything drawn after them, so a server could name a file
  `report` + U+202E + `gpj.exe` and it would read as `reportexe.jpg`: a picture on screen,
  an executable on disk. They are now replaced with `?` wherever a server-supplied name,
  path or message is drawn or logged, alongside the control characters from #99. Ordinary
  right-to-left names are unchanged, and so are the zero-width characters, which do not
  redirect layout — thanks to [@lhy8889](https://github.com/lhy8889).
  ([#114](https://github.com/MawCeron/lazyftp/issues/114))

### Changed

- The interface libraries are updated. Bubble Tea goes from 2.0.8 to 2.1.1, which fixes leftover
  screen artifacts when switching terminal tabs, a deadlock on shutdown and a terminal that reports
  a size of 0x0, and closes a denial of service from a forged window-size report that affected only
  2.1.0. Bubbles goes to 2.2.1, and go-runewidth to 0.0.31, which measures combining marks in Indic
  scripts and multi-rune grapheme clusters correctly, so names in those scripts line up in the
  panels. ([#118](https://github.com/MawCeron/lazyftp/pull/118),
  [#119](https://github.com/MawCeron/lazyftp/pull/119),
  [#120](https://github.com/MawCeron/lazyftp/pull/120))

## [0.4.2] - 2026-11-04

Security fixes for v0.4.1. A hostile server could make a download write outside its directory,
inject FTP commands through a file name, point the passive data connection at another host and
draw on your terminal. Those are fixed and the dependencies with known vulnerabilities are updated.
A saved password no longer outlives "remember" or the server it was for, and plain FTP now warns
that it is unencrypted. Building lazyftp needs Go 1.26.10.

### Security

- `--log-file` was created with mode `0644`, so on a shared machine any local user could read
  it: host names, user names, local and remote paths, and with `--verbose` most of the FTP
  control dialogue. It is now created `0600`, and an existing log with wider permissions is
  tightened the next time it is opened — thanks to
  [@lhy8889](https://github.com/lhy8889). ([#107](https://github.com/MawCeron/lazyftp/issues/107))
- `golang.org/x/crypto` moves from v0.24.0 to v0.58.0, which fixes a panic in the host key check,
  an authentication bypass through an unenforced `@revoked` entry, and several denial-of-service
  cases in the SSH client. These releases need Go 1.26, and the standard library of earlier 1.26
  patches has vulnerabilities fixed up to 1.26.10, so that is now the minimum version to build
  lazyftp. `pkg/sftp` moves to v1.13.12, CI scans for reachable vulnerabilities with
  `govulncheck`, and Dependabot proposes updates every week.
  ([#101](https://github.com/MawCeron/lazyftp/issues/101))
- A server could name a file or folder `../..` or `../../outside` and make a download create
  folders and write files outside the download directory. Names that are not a single file name
  are now skipped and logged, and the rest of the folder goes on.
  ([#98](https://github.com/MawCeron/lazyftp/issues/98))
- What a server sends was drawn as it came, so a file name or message with an escape sequence in
  it could retitle the window, write to the clipboard or redraw the screen. Control characters are
  now replaced with `?` in the panels, the Log and the log file.
  ([#99](https://github.com/MawCeron/lazyftp/issues/99))
- A file name with a line break or a NUL could inject extra FTP commands. Such names are now
  refused before anything is sent. ([#100](https://github.com/MawCeron/lazyftp/issues/100))
- Passive FTP now connects to the host you logged in to and ignores the address in the server's
  PASV reply, which a hostile server could point anywhere and a server behind NAT sets to a private
  address. This needs a fix that upstream goftp does not have, so lazyftp uses the
  [MawCeron/goftp](https://github.com/MawCeron/goftp) fork.
  ([#102](https://github.com/MawCeron/lazyftp/issues/102))
- Turning off "remember password" when saving a favorite now removes the password from the
  keyring, unless another favorite uses the same server. Before, it stayed there and filled the
  field again. ([#105](https://github.com/MawCeron/lazyftp/issues/105))
- The password field is cleared when you change the host, the user or the protocol, so a password
  typed or loaded for one server is not sent to another.
  ([#106](https://github.com/MawCeron/lazyftp/issues/106))

### Added

- A security policy in `docs/SECURITY.md`: how to report a vulnerability privately, which versions
  get fixes, and what lazyftp does with passwords and the log.
  ([#113](https://github.com/MawCeron/lazyftp/issues/113))

### Changed

- The connection dialog warns when the protocol is plain FTP, which sends the password and the
  files unencrypted. The status line and the Log say so as well while it connects.
  ([#112](https://github.com/MawCeron/lazyftp/issues/112))

## [0.4.1] - 2026-09-30

A fix for the question lazyftp asks the first time it sees an SFTP server, which was never on
screen when a connection started from the connection dialog.

### Fixed

- The "Unknown Host" question, with the server's fingerprint and the `y` and `n` to answer it,
  was not drawn while the connection dialog was open, which is how every connection starts. The
  screen showed `CONNECTING` while the connection waited, with no time limit, on an answer nobody
  knew was wanted. It is now drawn over the dialog, and the footer shows the keys that answer it.
  ([#97](https://github.com/MawCeron/lazyftp/issues/97), [#38](https://github.com/MawCeron/lazyftp/issues/38))

## [0.4.0] - 2026-09-30

Connections and authentication. lazyftp now remembers the servers you use, reads the ones in
`~/.ssh/config`, reaches key-only SFTP servers and checks who it is talking to, reopens an SFTP
session the server dropped, and takes its colors from a theme file if you want.

Two behavior changes to know before upgrading: SFTP now asks you to confirm a server's host key the
first time it sees it, and hidden (dot) files are hidden until `Ctrl+H`.

### Added

- SFTP authenticates with the ssh-agent and the default keys in `~/.ssh` before falling back to
  the password, and the Log says which method worked. Encrypted keys take their passphrase from
  the password field. ([#37](https://github.com/MawCeron/lazyftp/issues/37))
- SFTP checks host keys against `~/.ssh/known_hosts`. An unknown host asks for confirmation,
  showing its fingerprint, and a changed key refuses the connection.
  ([#38](https://github.com/MawCeron/lazyftp/issues/38))
- A configuration layer: `config.toml` in the per-platform config directory, with passwords kept
  in the operating system keyring and never in the file.
  ([#36](https://github.com/MawCeron/lazyftp/issues/36))
- SFTP can use a private key at any path: a new Key field in the connection dialog, saved with
  favorites and history. ([#37](https://github.com/MawCeron/lazyftp/issues/37))
- Servers from `~/.ssh/config` appear in the favorites list, tagged `ssh`, with hostname, user,
  port and identity file resolved the way `ssh` resolves them, `Include` included. The file is
  never written. ([#53](https://github.com/MawCeron/lazyftp/issues/53))
- Connect from the command line: `lazyftp [destination]`, where the destination is a favorite, a
  `~/.ssh/config` Host, or `[ftp|ftps|sftp://][user@]host[:port]`, with `-i` for a key and
  `--protocol`. It connects at once when a password is stored or the protocol is SFTP, and opens
  the filled-in dialog otherwise. Passwords are refused as arguments, and an invalid destination
  prints the usage and exits with status 2.
  ([#39](https://github.com/MawCeron/lazyftp/issues/39))
- Favorite connections: `Ctrl+S` in the connection dialog saves one under a name, and `Ctrl+O`
  lists them. `Enter` connects to one, `e` fills the form to edit it first, and `d` deletes it.
  The password is kept in the system keyring only if asked, and never in `config.toml`. Saving
  over an existing name asks first. ([#4](https://github.com/MawCeron/lazyftp/issues/4))
- Recent connections: `Ctrl+R` in the connection dialog lists the last ten servers connected to,
  kept in `history.toml`. `Enter` connects, and `e` fills the form to edit it first.
  ([#3](https://github.com/MawCeron/lazyftp/issues/3))
- `Ctrl+X` disconnects without quitting: the app goes OFFLINE with an empty remote panel, and the
  status line shows the key while connected. It is refused while a transfer is running, since
  transfers cannot be cancelled yet and would keep writing to a closed connection. Connecting to
  another server is refused the same way. ([#80](https://github.com/MawCeron/lazyftp/issues/80))
- Creating a directory and renaming now log a confirmation on success, and a delete logs how many
  went through (`Remote: 2 of 3 deleted`), on both panels.
  ([#90](https://github.com/MawCeron/lazyftp/issues/90))
- `--verbose` now says something for SFTP: one line per request (connect, host key,
  authentication, `READDIR`, `PUT`, `GET`, `MKDIR`, `RENAME`, `REMOVE`, a session being reopened)
  with its result. Verbose lines, FTP's control dialogue included, are marked `DEBUG` and dimmed
  so they read apart from the app's own entries.
  ([#92](https://github.com/MawCeron/lazyftp/issues/92))
- Loadable color themes. A TOML file in the `themes` directory next to `config.toml`, chosen with
  `theme = "name"`, replaces any of the interface's colors, with separate `[dark]` and `[light]`
  palettes and a `background` token for themes that need a specific terminal background.
  Catppuccin Mocha and Latte are built in, and `docs/themes/` has a reference of every token and
  a Borland example. Adding a theme needs no code; one that cannot be loaded is explained on the
  console, which waits three seconds and then starts with the default colors. `NO_COLOR` wins
  over any theme, and a palette that sets `background` stops the terminal being asked whether it
  is light or dark. ([#42](https://github.com/MawCeron/lazyftp/issues/42))

### Fixed

- The help screen scrolls. It was one fixed box cut off at the terminal's height, so at small
  sizes the last groups of bindings could not be reached. It now wraps to the box width, scrolls
  with the same keys as Log and Processes, shows them in the footer and its scroll position in the
  title. ([#95](https://github.com/MawCeron/lazyftp/issues/95))
- Reloading a panel, which happens after every completed transfer and on refresh, no longer sends
  the cursor back to the top. Reloading the same directory keeps it on the same file, or near its
  row if the file is gone; entering another directory still starts at the top, and marks still
  clear. With a filter active the cursor goes to the top of the results.
  ([#93](https://github.com/MawCeron/lazyftp/issues/93))
- A dropped SFTP session is reopened instead of leaving every operation failing until a manual
  reconnect. A keepalive every 30 seconds notices a session that died while idle, and an operation
  that hits a dead connection reopens it and, if it is safe to repeat (listings, transfers,
  `mkdir`), runs again; a rename or delete reports the loss and leaves the session ready. The
  credentials are reused and the remote directory is untouched. If the server cannot be reached
  again the app goes offline with the connection dialog ready, so Enter reconnects.
  ([#41](https://github.com/MawCeron/lazyftp/issues/41))
- Connecting while already connected closed the old session without a word, and any error from
  closing it was thrown away. Both are now logged, and the SFTP client reports the error it used to
  swallow. ([#89](https://github.com/MawCeron/lazyftp/issues/89))
- A remote listing arriving after a disconnect no longer repopulates the remote panel.

### Changed

- Log lines say what was being attempted. `No active connection` now names the blocked action
  (`No active connection: cannot rename`), and directory, rename and listing errors include the
  path or paths involved. ([#91](https://github.com/MawCeron/lazyftp/issues/91))
- Hidden (dot) files are now hidden by default in both panels, and `Ctrl+H` shows them. They were
  visible by default and `Ctrl+H` hid them.
- SFTP no longer accepts any host key silently.

## [0.3.1] - 2026-09-07

Two Windows-consistency fixes and two layout/discoverability fixes, found in a post-release
review of v0.3.0.

### Added

- Enter on a file -- previously a no-op -- shows its exact byte count and full-precision
  timestamp in a small overlay, for when the panel is too narrow to show the size/date columns.
  It composites over the real view instead of blanking it like the help screen and connection
  dialog do, so the listing stays visible (and can be partially covered) behind it.
  ([#71](https://github.com/MawCeron/lazyftp/issues/71))

### Fixed

- Processes and Log claimed a flat 10 rows regardless of terminal height, so at the 60x20 floor
  Local and Remote were already down to their own 8-row minimum while the two panels most often
  showing idle placeholder text ("no transfers", "no logs") got more space. File panels now get
  priority for extra height, and Processes/Log still grow on a tall terminal instead of staying
  pinned at a constant. ([#70](https://github.com/MawCeron/lazyftp/issues/70))
- Renaming a local file or directory onto an already-existing destination was inconsistent across
  platforms: POSIX silently replaced an existing empty directory, Windows refused it outright with
  a raw API error. Both now refuse with one clear message, matching how SFTP's own rename already
  behaves; a plain capitalization fix (`README.md` -> `Readme.md`) still works.
- A bare `~` or a `~/`-prefixed path in jump-to-path expanded to the home directory; `~\`, what a
  Windows user actually types, did not.

## [0.3.0] - 2026-09-07

File operations. Create, rename and delete now work from the keyboard on both panels, hidden
files can be toggled off, and the last directory-recursion gap (downloading) is closed. Create,
rename and delete share one inline pattern -- `Enter` confirms, `Esc` cancels, the panel
refreshes on success.

### Added

- Create directories with `Ctrl+N`: an inline input appears, `Enter` creates it and reloads the
  panel, `Esc` or an empty name cancels. ([#9](https://github.com/MawCeron/lazyftp/issues/9))
- Rename files and directories with `F2`, pre-filled with the current name -- `r` was already
  bound to refresh, so this doesn't reuse the letter the issue originally asked for.
  ([#7](https://github.com/MawCeron/lazyftp/issues/7))
- Delete files and directories with `d`. A confirmation prompt names the file or the count of
  marked files being deleted; deleting a directory removes its contents recursively on both FTP
  and SFTP. A failure on one target doesn't abandon the rest of a multi-file delete.
  ([#8](https://github.com/MawCeron/lazyftp/issues/8))
- Toggle hidden (dot) file visibility per panel with `Ctrl+H`. Visible by default, matching the
  behavior before this existed. ([#5](https://github.com/MawCeron/lazyftp/issues/5))
- Downloading a marked directory now recurses into it, the same way uploading one already did.
  ([#35](https://github.com/MawCeron/lazyftp/issues/35))
- A bare `~` or a `~/`-prefixed path typed into jump-to-path expands to the home directory, on
  the local panel only -- `~` has no universal meaning over FTP/SFTP.
  ([#78](https://github.com/MawCeron/lazyftp/issues/78))

### Fixed

- Listing a directory failed against Windows/IIS FTP servers, which return `LIST` output in DOS
  format instead of Unix and don't support `MLSD`. Falls back to parsing the DOS format only when
  the normal path fails, so a Unix server pays no extra cost.
  ([#86](https://github.com/MawCeron/lazyftp/issues/86))
- Remote paths were built with `filepath.Join`/`Dir`/`Base`, which use the host's own separator.
  Harmless on Linux and macOS, this sent backslash-separated paths to the server and broke every
  transfer on a Windows client. ([#77](https://github.com/MawCeron/lazyftp/issues/77))
- Re-uploading a directory that already exists on the remote errored and abandoned the whole
  subtree, instead of merging into it the way a single file upload already overwrites an existing
  one.

## [0.2.1] - 2026-08-31

Theme accuracy and connection-bar polish, plus fixes to how transfers and SFTP connections
recover from the unexpected.

### Added

- The interface now reacts live to the terminal's light/dark setting changing mid-session,
  instead of only resolving it once at startup.

### Fixed

- Both palettes are now truecolor hex, each value checked with WCAG contrast against a
  representative dark and light background; `colorMuted` (readable secondary text) and
  `colorBorder` (structural lines) no longer share one value tuned for neither role well.
  ([#76](https://github.com/MawCeron/lazyftp/issues/76))
- `colorMuted` on the light theme cleared WCAG AA by only 0.07:1 -- technically passing but too
  close to the line to read comfortably in practice. Darkened for a real margin.
- A terminal or multiplexer that never answers the background-color query (tmux without
  passthrough, some SSH paths) left the theme silently stuck on its dark default forever; it now
  falls back explicitly after 300ms, and a late real reply still overrides it.
- `q`/`Q` now quit from the connection bar's Protocol and Port fields -- neither can hold literal
  text, so both had nothing to lose the way Host/User/Pass do.
- The Port field now rejects anything but digits, instead of accepting arbitrary text that a
  later conversion to a number would silently fall back from.
- Processes rows were matched by filename alone, so re-transferring a file that shared a name
  with an earlier (possibly already-finished) row corrupted both progress bars. Each transfer
  now gets a unique ID, and a 0-byte transfer -- which could never trip the old "current reached
  total" threshold -- gets an explicit completion signal instead of sitting at "in progress"
  forever. ([#43](https://github.com/MawCeron/lazyftp/issues/43))
- An SFTP server that accepted the SSH handshake but never answered the SFTP subsystem request
  could hang the connection attempt forever; the connect timeout now covers that negotiation too.
- Bordered panels rendered 2 columns narrower than the width they were asked for; side by side,
  Local and Remote came out 4 columns short of the terminal's real width.
  ([#82](https://github.com/MawCeron/lazyftp/issues/82))
- A selected or marked file row's highlight broke into visible gaps at each column boundary,
  because the separating spaces between name/size/date were never rendered through the row's own
  style. ([#83](https://github.com/MawCeron/lazyftp/issues/83))

## [0.2.0] - 2026-08-28

The TUI overhaul. The connection form no longer eats a fifth of the screen, panels are usable
down to the 80x24 floor, and file listings finally show more than a name: size, date, sort,
filter, and a diff view between both sides.

### Added

- The connection form is now an overlay summoned with `Ctrl+L`, instead of a permanently
  bordered panel. `Esc` dismisses it without disturbing panel state. Connected, a segmented
  status line shows protocol, user, host, connection state and, once anything is marked, a
  marked-file count -- visibility that previously meant opening Processes or counting checkmarks
  by eye. ([#24](https://github.com/MawCeron/lazyftp/issues/24),
  [#74](https://github.com/MawCeron/lazyftp/issues/74))
- The status line and footer render as solid, full-width bars instead of loose text on the
  terminal's own background, matching every other bordered element in the interface.
  ([#72](https://github.com/MawCeron/lazyftp/issues/72))
- The layout responds to terminal size instead of assuming a large window: the full two-panel
  view above 120 columns, a narrower baseline layout down to 80, a single Tab-switched panel
  below that, and a clear "terminal too small" message below 60x20 instead of a broken render.
  ([#23](https://github.com/MawCeron/lazyftp/issues/23))
- Panels show file size and modification date alongside the name, right-aligned and
  fixed-width, degrading gracefully as the panel narrows.
  ([#29](https://github.com/MawCeron/lazyftp/issues/29))
- Sort by name, size or modification date, reversible, with the active column and direction
  shown in the panel header. Directories still group first, and the choice is kept per panel
  for the session. ([#30](https://github.com/MawCeron/lazyftp/issues/30))
- Fuzzy filtering with `/`, with a live match counter (`12/340`) and `Esc` to clear -- thanks to
  [@OdaloV](https://github.com/OdaloV). ([#31](https://github.com/MawCeron/lazyftp/issues/31))
- Jump directly to a path by typing it with `:`, on either panel, using that panel's own path
  conventions. ([#33](https://github.com/MawCeron/lazyftp/issues/33))
- The Log and Processes panels can take focus and scroll through their full retained history,
  instead of only ever showing whatever fits on screen.
  ([#32](https://github.com/MawCeron/lazyftp/issues/32),
  [#75](https://github.com/MawCeron/lazyftp/issues/75))
- `--highlight-diff` marks, in both panels, entries that exist on only one side or that share a
  name but differ in size -- comparison by name and exact byte count only, nothing timestamp-based
  that plain FTP can't guarantee. Off by default. ([#52](https://github.com/MawCeron/lazyftp/issues/52))
- `U`/`D` upload or download whichever side has marked files, regardless of which panel has
  focus, alongside the existing focus-dependent `t`.
  ([#67](https://github.com/MawCeron/lazyftp/issues/67))
- A help screen (`?`) lists every keybinding grouped by context; the footer now shows only the
  handful most useful for the focused panel instead of eight hints fighting for 80 columns.
  ([#26](https://github.com/MawCeron/lazyftp/issues/26))
- Success and error log entries carry a label alongside their color, readable in monochrome or
  with `NO_COLOR` set. ([#64](https://github.com/MawCeron/lazyftp/issues/64))

### Changed

- Keybindings realigned to standard TUI convention: `Ctrl+C` now quits cleanly from anywhere,
  `Space` toggles a mark (replacing `x`), `h`/`l` are aliases for up/open instead of silently
  triggering the file list's own pagination, and `r` refreshes the focused panel.
  ([#66](https://github.com/MawCeron/lazyftp/issues/66))
- Migrated to Bubble Tea v2, Lipgloss v2 and Bubbles v2 -- the infrastructure the overlay
  connection dialog needed, since only v2's layer compositor can float a form over the panels
  without a full-view swap. No visible behavior change on its own.
  ([#65](https://github.com/MawCeron/lazyftp/issues/65))
- Colors moved from raw 256-palette codes scattered across six files to named semantic tokens,
  and per-row style objects are now built once instead of every frame. Groundwork for loadable
  themes; no visual change from this alone. ([#25](https://github.com/MawCeron/lazyftp/issues/25))

### Fixed

- A marked file that was also under the cursor lost its checkmark, because both shared one
  character slot -- marking was then only visible as a background color, invisible in
  monochrome or with `NO_COLOR` set. Cursor and mark now have their own columns.
  ([#28](https://github.com/MawCeron/lazyftp/issues/28))
- Filenames with accents or other multi-byte characters could be truncated mid-character in the
  Processes and Log panels, rendering a replacement character. Truncation and column alignment
  now go by display width everywhere, not byte length.
  ([#27](https://github.com/MawCeron/lazyftp/issues/27))
- A long path could wrap to two lines instead of truncating at the 80-column floor, misaligning
  a panel's bottom border against its neighbor -- content width was computed two cells short of
  what a bordered, padded box actually has available.
  ([#68](https://github.com/MawCeron/lazyftp/issues/68))
- The connection dialog let panel text behind it show through at its edges instead of owning a
  clean space; the panels now render blank while the dialog has focus.
  ([#69](https://github.com/MawCeron/lazyftp/issues/69))
- **Every panel rendered one row short of the height it was given**, which pushed the footer up
  off the true bottom of the terminal in normal view. `Height(N)` on a bordered box is the box's
  total row count, not the content area on top of its border.
  ([#73](https://github.com/MawCeron/lazyftp/issues/73))

## [0.1.2] - 2026-08-13

The release that makes plain FTP work. Connecting to an FTP server on port 21 was not possible,
and the surrounding crashes and silences made every failure harder to understand than it needed
to be.

### Added

- Protocol selector in the connection bar — FTP, FTPS or SFTP, cycled with `←` / `→`. SFTP on a
  non-standard port is now reachable. ([#14](https://github.com/MawCeron/lazyftp/issues/14))
- FTPS support over explicit TLS. Certificates are verified, so a server with a self-signed
  certificate is refused rather than silently accepted.
  ([#14](https://github.com/MawCeron/lazyftp/issues/14))
- `--verbose` writes the FTP control dialogue to the Log panel. Passwords are masked.
  ([#12](https://github.com/MawCeron/lazyftp/issues/12))
- `--log-file <path>` writes the log to a file as well, so it can be searched, kept or attached
  to a bug report. ([#56](https://github.com/MawCeron/lazyftp/issues/56))
- A connection attempt now shows a spinner and the elapsed time, and `Esc` hands the interface
  back without waiting for it to finish.
  ([#15](https://github.com/MawCeron/lazyftp/issues/15))
- Prebuilt binaries for Linux, macOS and Windows, on x86-64 and arm64. Installing no longer
  requires a Go toolchain. ([#21](https://github.com/MawCeron/lazyftp/issues/21))
- Continuous integration on Linux and Windows.
  ([#20](https://github.com/MawCeron/lazyftp/issues/20))
- `--version` prints the version and exits, so a downloaded binary can be identified.

### Changed

- The local panel opens in the directory lazyftp was launched from instead of the home
  directory. ([#55](https://github.com/MawCeron/lazyftp/issues/55))
- Connecting and listing a remote directory no longer block the interface.
  ([#15](https://github.com/MawCeron/lazyftp/issues/15))
- Leaving the port field empty uses the selected protocol's default — 21 for FTP and FTPS, 22
  for SFTP — instead of always 22.
  ([#14](https://github.com/MawCeron/lazyftp/issues/14))
- The FTP client moved from `jlaffaye/ftp` to `secsy/goftp`, for connections through NAT.

### Removed

- Dead code: an unreachable hints module, two client interface methods nothing called, and a size
  formatter with no callers. Nothing changes for users — thanks to
  [@OdaloV](https://github.com/OdaloV). ([#22](https://github.com/MawCeron/lazyftp/issues/22))

### Fixed

- **Plain FTP servers on port 21 could not be connected to.** An empty port field selected SFTP
  against a server that only speaks FTP, and the attempt then hung with no error.
  ([#11](https://github.com/MawCeron/lazyftp/issues/11))
- Connecting over FTP reported success before reaching the server, so a wrong host or a refused
  login surfaced later as an empty panel.
  ([#61](https://github.com/MawCeron/lazyftp/issues/61))
- Going up a directory from the local panel crashed on Windows.
  ([#16](https://github.com/MawCeron/lazyftp/issues/16))
- Rendering crashed on very narrow terminals — thanks to
  [@OdaloV](https://github.com/OdaloV). ([#18](https://github.com/MawCeron/lazyftp/issues/18))
- A failing transfer took the whole program down and left the terminal unusable.
  ([#17](https://github.com/MawCeron/lazyftp/issues/17))
- The Processes panel computed its visible rows incorrectly — thanks to
  [@IzzaldinSamir](https://github.com/IzzaldinSamir).
  ([#19](https://github.com/MawCeron/lazyftp/issues/19))
- Interrupted uploads started again from zero instead of resuming, even against servers that
  support it. ([#54](https://github.com/MawCeron/lazyftp/issues/54))

### Security

- SSH connections had no timeout at all, and the handshake had none even after one was added.
  A host accepting on port 22 without speaking SSH — an FTP server sharing the port, for
  instance — held the program indefinitely.
  ([#58](https://github.com/MawCeron/lazyftp/issues/58),
  [#60](https://github.com/MawCeron/lazyftp/issues/60))

## [0.1.1] - 2026-04-21

### Added

- Uploading a directory now uploads its contents recursively, creating the remote directories as
  it goes. ([#1](https://github.com/MawCeron/lazyftp/issues/1))

### Changed

- Interface messages and log output translated to English.

### Fixed

- The Processes and Log panels showed the oldest entries and never scrolled to the newest.
  ([#2](https://github.com/MawCeron/lazyftp/issues/2))
- A narrow window crashed the Processes panel while drawing a progress bar.

## [0.1.0] - 2026-04-13

First working release.

### Added

- Dual-pane layout, local and remote side by side.
- FTP and SFTP connections from a form at the top of the screen.
- Uploads and downloads with real-time progress and a direction indicator.
- Marking several files for a batch transfer.
- Keyboard navigation, vim-style keys and arrows.
- A hints bar reflecting the focused panel, and a panel logging transfers and connections.

[Unreleased]: https://github.com/MawCeron/lazyftp/compare/v0.5.1...HEAD
[0.5.1]: https://github.com/MawCeron/lazyftp/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/MawCeron/lazyftp/compare/v0.4.4...v0.5.0
[0.4.4]: https://github.com/MawCeron/lazyftp/compare/v0.4.3...v0.4.4
[0.4.3]: https://github.com/MawCeron/lazyftp/compare/v0.4.2...v0.4.3
[0.4.2]: https://github.com/MawCeron/lazyftp/compare/v0.4.1...v0.4.2
[0.4.1]: https://github.com/MawCeron/lazyftp/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/MawCeron/lazyftp/compare/v0.3.1...v0.4.0
[0.3.1]: https://github.com/MawCeron/lazyftp/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/MawCeron/lazyftp/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/MawCeron/lazyftp/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/MawCeron/lazyftp/compare/v0.1.2...v0.2.0
[0.1.2]: https://github.com/MawCeron/lazyftp/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/MawCeron/lazyftp/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/MawCeron/lazyftp/releases/tag/v0.1.0
