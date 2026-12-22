# Keybindings

The keys in lazyftp, by where they work. Press `?` in the app for the same list. A `/` between two keys means either one works.

## Anywhere

| Key | What it does |
|-----|--------------|
| `Ctrl+L` | Open the connection dialog |
| `Ctrl+X` | Disconnect without quitting. Refused while a transfer is running |
| `?` | Open the help screen. Scroll with `j` and `k` or `PgUp` and `PgDn`. `Esc` or `?` closes it |
| `Tab` | Switch panel within the current group: Local and Remote, or Log and Processes |
| `Shift+Tab` | Switch between the Local and Remote group and the Log and Processes group |
| `U` / `D` | Upload or download whichever side has marked files, whatever panel has the focus |
| `c` | Cancel a transfer: pick one from those running or queued, then confirm |
| `q` / `Q` | Quit. Asks first if transfers are running |
| `Ctrl+C` | Quit from anywhere, including dialogs. With transfers running it asks first, and pressed again it quits at once |

## File panels

These work in both the Local and the Remote panel.

| Key | What it does |
|-----|--------------|
| `j` / `↓`, `k` / `↑` | Move down, move up |
| `l` / `Enter` | Open a folder, or show a file's exact size and full timestamp |
| `h` / `-` / `Backspace` | Go up one level |
| `Space` | Mark or unmark a file or folder |
| `t` | Transfer: upload from Local, download from Remote |
| `r` | Read the current folder again |
| `s` / `S` | Cycle the sort column, reverse the sort direction |
| `:` | Jump to a path. `Enter` goes, `Esc` cancels |
| `/` | Filter the listing by fuzzy match. `Esc` clears the filter |
| `Ctrl+H` | Show or hide hidden files, for this panel only |
| `Ctrl+N` | Create a folder. `Enter` confirms, `Esc` cancels |
| `F2` | Rename the file or folder under the cursor. `Enter` confirms, `Esc` cancels |
| `d` | Delete the selected or marked files. `Enter` confirms, `Esc` cancels |
| `m` | Change permissions of the selected or marked files, over SFTP only. Type the mode in octal, `Enter` applies, `Esc` cancels |

## Log and Processes

| Key | What it does |
|-----|--------------|
| `↑` / `k`, `↓` / `j` | Scroll up, scroll down |
| `b` / `PgUp`, `f` / `PgDn` | Page up, page down |
| `Tab` | Switch between Log and Processes |

## Connection dialog

| Key | What it does |
|-----|--------------|
| `Tab` | Next field |
| `Shift+Tab` | Previous field |
| `←` / `→` / `Space` | Change the protocol, on the Proto field |
| `Enter` | Connect |
| `Ctrl+S` | Save the connection as a favorite |
| `Ctrl+O` | Open the favorites list, which also shows servers from `~/.ssh/config` |
| `Ctrl+R` | Open the recent connections |
| `Esc` | Close the dialog, or give up on an attempt in progress |

In the favorites and recent lists, `Enter` connects and `e` fills the form so you can edit it first. In the favorites list, `d` deletes one.

## Dialogs about files that exist

| Key | What it does |
|-----|--------------|
| `o` | Overwrite |
| `s` | Skip |
| `r` | Rename: transfer under the first free numbered name |
| `f` | For a folder, ask about each file that exists |
| `a` | Apply the answer to the rest of the batch or folder |
| `c` | Cancel the transfer, in one-by-one mode |
| `Esc` | Abandon the batch, or skip the file in one-by-one mode |

See [Transfers](transfers.md) for what each answer does.

## Pending transfers dialog

| Key | What it does |
|-----|--------------|
| `Enter` | Queue the listed transfers again |
| `d` | Discard them |
| `Esc` | Keep them for the next connection |
