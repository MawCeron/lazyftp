# Getting started

Install lazyftp, open it for the first time and check that it works.

## Install

Packages and archives for Linux, macOS and Windows are on the [latest release](https://github.com/MawCeron/lazyftp/releases/latest), for both x86-64 and arm64. You do not need a Go toolchain.

On Debian and Ubuntu:

```bash
sudo dpkg -i lazyftp_*_linux_amd64.deb
```

On Fedora, RHEL and openSUSE:

```bash
sudo rpm -i lazyftp_*_linux_amd64.rpm
```

Anywhere else, unpack the archive and put `lazyftp` somewhere on your `PATH`.

### Build it yourself

With Go 1.26.10 or later:

```bash
go install github.com/MawCeron/lazyftp@latest
```

Or from a clone of the repository:

```bash
git clone https://github.com/MawCeron/lazyftp.git
cd lazyftp
go build -o lazyftp .
```

The standard library of earlier 1.26 releases has vulnerabilities, so `go.mod` requires the patched one. With the default settings the `go` command fetches that toolchain by itself.

## Check the install

```bash
lazyftp --version
```

It prints the version and exits.

## Open it

Run `lazyftp` with no arguments. The connection dialog opens. The Local panel shows the folder you ran it from.

Press `?` at any time for the list of keys, and `Ctrl+C` to quit.

## Make your first connection

Follow [Your first transfer](index.md#your-first-transfer) to connect to a server and send a file. When you want a specific protocol or a saved server, see [Connecting](connecting.md).
