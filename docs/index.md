# lazyftp documentation

lazyftp is a terminal client for FTP, FTPS and SFTP. It shows your local files and the server's side by side, and you move files between them with the keyboard.

## Your first transfer

This takes about five minutes. You need lazyftp installed (see [Getting started](getting-started.md)) and an account on a server.

1. Run `lazyftp`. The connection dialog opens.
2. Pick the protocol with `←` and `→`, then fill in Host, User and Pass. Leave Port empty to use the protocol's default. Press `Enter`. You can also name the server on the command line, as in `lazyftp ana@nas.lan:22`. lazyftp then opens the dialog already filled in, or connects at once if a saved password or an SSH key is enough.
3. When the status line shows the connection, the Local panel holds your files and the Remote panel holds the server's, starting in the directory the server puts you in.
4. Move around with `j` and `k`. `l` or `Enter` opens a folder and `h` goes up. `Tab` switches between the Local and Remote panels.
5. In the Local panel, put the cursor on a file and press `t`. The file is uploaded to the folder the Remote panel shows. To send several files together, press `Space` on each one first, then `t`.
6. Watch the Processes panel at the bottom: each transfer has a row with its progress, speed and time left. The Log panel records the result, for example `Uploaded report.pdf: 45.2 MB in 3.2s`.
7. To download, press `Tab` to move to the Remote panel, put the cursor on a file and press `t`. It lands in the folder the Local panel shows.
8. Press `q` to quit. If transfers are still running, lazyftp asks first.

If a file with the same name already exists at the destination, lazyftp asks before it replaces anything. Press `?` at any time for the list of keys.

## Guides and reference

| Page | Use it to |
|------|-----------|
| [Getting started](getting-started.md) | Install lazyftp, open it and check that it works |
| [Connecting](connecting.md) | Connect with FTP, FTPS or SFTP, save favorites, and use the servers in `~/.ssh/config` |
| [Working with files](files.md) | Move around the panels, sort, filter, create, rename, delete and change permissions |
| [Transfers](transfers.md) | Upload and download, answer questions about existing files, cancel, and quit with transfers running |
| [Keybindings](keybindings.md) | Look up any key |
| [Configuration](configuration.md) | Set `config.toml` options and command line flags, and find where lazyftp keeps its files |
| [Themes](theming.md) | Change the colors |
| [Troubleshooting](troubleshooting.md) | Find out why a connection fails |

## For contributors

- [Architecture](architecture.md): where things live and the rules that are easy to break.
- [Style](style.md): what a patch is expected to look like.
- [Contributing](../.github/CONTRIBUTING.md): picking up an issue, branching and commits.
- [Security](../.github/SECURITY.md): how to report a vulnerability privately.
