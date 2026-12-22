# Connecting

How to connect to a server with FTP, FTPS or SFTP, and how to reconnect to it later without typing everything again.

## Open the connection dialog

Press `Ctrl+L`, or run `lazyftp` with no destination.

| Field | What to enter |
|-------|---------------|
| Proto | `FTP`, `FTPS` or `SFTP`. Change it with `←`, `→` or `Space` |
| Host | The server's name or IP address |
| User | Your user name |
| Pass | Your password |
| Port | Leave it empty to use the protocol's default: `21` for FTP and FTPS, `22` for SFTP |
| Key | SFTP only. The path to a private key (`~` works) |

`Tab` and `Shift+Tab` move between fields. `Enter` connects. `Esc` closes the dialog, or gives up on an attempt that is taking too long.

Changing the host, the user or the protocol empties the Pass field, so a password you typed for one server is never sent to another.

Once connected, the status line shows the protocol, user, host and state. The Remote panel opens in the directory the server puts you in, usually your home. If the server cannot say, it opens `/` and the Log explains why.

## Connect from the command line

```bash
lazyftp                              # opens the connection dialog
lazyftp nas                          # a favorite, or a Host from ~/.ssh/config
lazyftp ana@nas.lan                  # user@host, FTP unless the port or scheme says otherwise
lazyftp ana@nas.lan:22               # port 22 means SFTP, 990 means FTPS
lazyftp sftp://ana@nas.lan:2222      # the scheme is explicit: ftp, ftps or sftp
lazyftp -i ~/.ssh/work sftp://nas    # a private key for this connection
```

lazyftp connects at once when nothing more is needed: a stored password, or SFTP with an agent or key. Otherwise the dialog opens filled in, on the Pass field. A saved name wins over a host of the same name.

The password is never accepted on the command line, so it stays out of your shell history. `user:pass@host` is refused. Flags go before the destination. The flags are listed in [Configuration](configuration.md).

## Connect with SFTP

lazyftp tries these, in order:

1. The key named in the Key field. If it cannot be used, lazyftp says so, because you asked for it.
2. The keys held by your ssh-agent, and the default keys `id_ed25519`, `id_ecdsa` and `id_rsa` under `~/.ssh`.
3. The password, if you typed one.

If a key is encrypted, type its passphrase in the Pass field. The Log records which method worked, for example `Authenticated with …`. On Windows the ssh-agent is not used, so name a key file instead.

The first time you connect to a host, lazyftp shows its key type and fingerprint and waits for `y` or `n`. Accepting adds the key to `~/.ssh/known_hosts`, the same file `ssh` and `scp` use. If a known host presents a different key, the connection is refused and the message names the line in `known_hosts` that disagrees.

If the server drops the session, lazyftp reopens it and writes a line in the Log. If it cannot, the dialog comes back with what you typed, and `Enter` is all it takes to reconnect.

## Connect with FTPS

FTPS certificates are verified, so a server with a self-signed certificate is refused. Port `990` is implicit FTPS: TLS starts as soon as the connection opens. On any other port, `21` included, lazyftp connects in plaintext and asks for TLS with `AUTH TLS`. If the server does not offer TLS, connect with FTP instead.

## Connect with plain FTP

Plain FTP sends your user name, your password and every file unencrypted, so anyone on the network path can read them. The dialog starts on it, and any port other than 22 or 990 selects it. lazyftp warns about it in the dialog, in the status line while it connects, and in the Log.

Use it only when the server offers nothing else, as some older hosting plans and network devices do. On a network you trust, such as a home LAN, the risk is smaller. Prefer SFTP or FTPS whenever you can.

## Reuse a connection

### Servers from `~/.ssh/config`

Every concrete `Host` entry in `~/.ssh/config` appears in the `Ctrl+O` list after your favorites, tagged `ssh`, with its `HostName`, `User`, `Port` and `IdentityFile` filled in. `Include` is followed, and wildcard blocks such as `Host *` apply the way `ssh` applies them. lazyftp only reads the file, and a missing or broken one is ignored. You cannot delete these entries from lazyftp, but `Ctrl+S` after filling one saves your own copy. `ProxyJump`, `ProxyCommand` and `Match` are not supported.

### Recent connections

Every successful connection is remembered: protocol, host, port and user, never the password. In the dialog, `Ctrl+R` lists the last ten, most recent first. `Enter` connects and `e` fills the form so you can edit it first. They are kept in `history.toml` next to `config.toml`. A server that is also a favorite gets its keyring password filled in too.

### Favorites

In the dialog, `Ctrl+S` saves the current host, user, port and protocol under a name. The suggested name never collides with an existing one. If you type a name that exists, lazyftp asks before replacing it and shows the old favorite next to the new one. `Ctrl+O` lists your favorites: `Enter` connects, `e` fills the form to edit it first, and `d` deletes one. Favorites live in `config.toml` under your config directory, `~/.config/lazyftp/` on Linux.

The password is never written to that file. While saving, `Tab` toggles "remember password", which stores it in the system keyring (Secret Service, Keychain or Credential Manager) so the favorite connects without asking. Saving with it off removes the stored password, unless another favorite uses the same server. `Enter` on a favorite with no stored password opens the form on the Pass field, except for SFTP, which tries the agent and your keys first. Without a keyring the favorite is still saved and the password is asked each time, and the Log says so.
