# Troubleshooting

Finding out why a connection or a transfer fails.

## See what lazyftp and the server are saying

Start lazyftp with both flags to put the whole exchange in a file you can attach to an issue. Passwords are masked.

```bash
lazyftp --verbose --log-file lazyftp.log
```

Verbose lines are marked `DEBUG` and drawn dimmer than the app's own entries. For FTP and FTPS they are the raw control dialogue, command by command. SFTP has no equivalent, because it runs as a subsystem inside an encrypted SSH channel. Its verbose output is at the level of requests: connecting, the host key and authentication method, then `READDIR`, `PUT`, `GET`, `MKDIR`, `RENAME` and `REMOVE`, each with its result, and a lost session being reopened.

## FTPS is refused and the credentials are right

The server most likely does not offer TLS. Connect over FTP instead. Certificates are verified, so a server with a self-signed certificate is refused as well.

## The Remote panel opens in `/`

When the server cannot say where your home folder is, the Remote panel opens `/` and the Log says `Could not read the server's working directory (<error>); opening /`. Use `:` to jump to the folder you want.

## A password is asked every time

A favorite connects without asking only if its password is in the system keyring. Save it again with `Ctrl+S` and turn on "remember password" with `Tab`. Without a working keyring the favorite is still saved and the Log says the password will be asked each time. For SFTP, an agent or a key avoids the prompt. See [Connecting](connecting.md).

## A transfer stops or fails

| What you see | What it means |
|--------------|---------------|
| `stalled` in the Processes panel | No data has moved for 5 seconds |
| `Not enough space for <name>` | The local disk cannot hold the file. The rest of a folder goes on |
| `Stopped <folder>: more than 64 folder levels (max_transfer_depth)` | The folder hit a limit. Raise it in [Configuration](configuration.md) |
| A `.<name>.part` file left next to a destination | lazyftp could not delete the partial file, and printed its path when the screen closed. Delete it by hand |

## lazyftp starts with the wrong colors

A theme that fails to load is explained on the console, and lazyftp starts with the default colors. See [Theming](theming.md).

## Report a problem

Open an issue at [github.com/MawCeron/lazyftp/issues](https://github.com/MawCeron/lazyftp/issues) with the log file from the command above and the version from `lazyftp --version`.
