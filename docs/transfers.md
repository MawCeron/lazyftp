# Transfers

How to upload and download files, follow their progress, answer questions about files that already exist, cancel a transfer, and quit or reconnect with transfers unfinished.

## Upload and download

1. Put the cursor on the file or folder you want to send, or press `Space` on several to mark them.
2. Press `t`. In the Local panel, the files are uploaded to the folder the Remote panel shows. In the Remote panel, they are downloaded to the folder the Local panel shows.

`U` and `D` do the same from either panel: `U` uploads and `D` downloads whichever side has marked files, whatever panel has the focus. A folder is transferred with everything inside it.

Every transfer is written to a hidden `.<name>.part` file next to its destination and renamed when it is complete. If a transfer fails or is cancelled, the file it was replacing stays as it was.

## Follow the progress

The Processes panel has one row per file. A running transfer shows its speed and, after a few seconds, the time left, for example `4.2 MB/s  1m 20s`. Both update once a second. A transfer that has moved no data for 5 seconds shows `stalled`.

The panel's title counts the transfers it lists, for example `Processes · 31/38 done`, plus `· 2 failed` when some failed. Cancelled transfers are left out.

The Log records the result. A file ends with a line such as `Uploaded report.pdf: 45.2 MB in 3.2s`. A folder ends with one line for the whole tree, such as `Uploaded photos: 42 files, 1.2 GB in 3m 10s`, with `, 2 failed` and `, 1 skipped` added when there are any. Queueing more than one file or folder at once logs how many, as in `Queued 12 files and 1 folder`.

## Run several transfers at once

At most 5 transfers run at the same time. The rest wait their turn, in the order they were queued, and show as `queued` in the Processes panel. A folder counts as one transfer. You can raise the limit to 10 in `config.toml`; see [Configuration](configuration.md).

## Answer questions about existing files

When a file you transfer already exists at the destination, lazyftp asks before it writes anything. Nothing is queued until you answer.

| Key | What it does |
|-----|--------------|
| `o` | Overwrite the file |
| `s` | Skip it |
| `r` | Transfer it under the first free numbered name: `report.pdf.1`, then `report.pdf.2` |
| `a` | Give the same answer to every file in the batch that exists |
| `Esc` | Abandon the batch. Nothing is queued |

A folder that already exists gets one question: overwrite or skip the files that exist inside it, press `f` to be asked about them one by one, or rename the whole folder (`photos.1`). Subfolders that exist are merged into.

In one-by-one mode the transfer pauses at each file that exists while the other transfers keep running. There `Esc` skips the file, `a` applies the answer to the rest of the folder, and `c` cancels the transfer. A file that appeared after the panel was listed is asked about in the same way.

A file never replaces a folder of the same name, or the reverse, so only skip and rename are offered. Skipped and renamed files are written to the Log.

When you download on Windows and macOS, names that differ only in case count as the same file. So do two remote files, such as `a.txt` and `A.txt`, that would land on one local name.

## Cancel a transfer

1. Press `c`. A list opens with the transfers that are running or queued.
2. Choose one and press `Enter`. lazyftp asks you to confirm.
3. Press `Enter` again to cancel it, or `Esc` to go back.

Cancelling a folder stops it at its next file and keeps the files already done. A cancelled transfer deletes the partial file it left behind and shows as cancelled in the Processes panel, not as an error.

## Stop a folder that is too large

A folder transfer stops when it goes deeper than 64 folder levels or past 100,000 files and folders, so a server that lists a folder inside itself cannot keep it running forever. It can also stop past a total size, which has no limit unless you set one. Files already transferred stay, and the Log names the limit, for example `Stopped photos: more than 64 folder levels (max_transfer_depth)`. You set the limits in [Configuration](configuration.md).

Before each download, lazyftp checks the free space on the local disk. A file that does not fit fails with `Not enough space for <name>`, and the rest of a folder goes on.

## Quit with transfers running

Press `q` or `Ctrl+C`. If transfers are running or queued, lazyftp says how many and asks first.

- `Enter` cancels them, waits up to 5 seconds for each to delete its partial file, and quits.
- `Esc` goes back.
- A second `Ctrl+C` quits at once.

If a partial file may remain, because it could not be deleted in time or an upload could not be moved into place, lazyftp prints its path when the screen closes. With nothing in flight, `q` quits immediately.

## Resume after a restart

Transfers that were still queued or running when you quit are written to `pending.toml`, next to `history.toml` in the config directory. The next time you connect to the same server, lazyftp lists them:

- `Enter` queues them again as new transfers. A file that already exists is asked about as usual.
- `d` discards them.
- `Esc` keeps them for the next connection.

To disconnect without quitting, press `Ctrl+X`. It is refused while a transfer is running, and nothing is written when you disconnect that way. A missing or unreadable file never stops lazyftp from starting.

## Unsafe names

A name the server sends that is not a single file name, such as `..` or one with a slash in it, is skipped and written to the Log, and the rest of the folder goes on. Control characters and bidirectional overrides in names, paths and messages are shown as `?`.
