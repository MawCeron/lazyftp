package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// Connection holds everything about a server except its secret. There is no
// password field on purpose: secrets live in the keyring, see Secret.
type Connection struct {
	Name     string `toml:"name"`
	Host     string `toml:"host"`
	User     string `toml:"user"`
	Port     int    `toml:"port"`
	Protocol string `toml:"protocol"`

	// A path, not a secret: the key stays where it is.
	IdentityFile string `toml:"identity_file,omitempty"`
}

type Config struct {
	// Theme names a file in the themes directory, without the .toml.
	Theme       string       `toml:"theme,omitempty"`
	Connections []Connection `toml:"connections"`

	// MaxTransfers caps simultaneous transfers; see TransferLimit. Zero cannot
	// be told from absent, so it means the default.
	MaxTransfers int `toml:"max_transfers,omitzero"`

	// Limits on one folder transfer; see WalkLimits. Zero means the default,
	// and no byte limit by default.
	MaxTransferDepth   int   `toml:"max_transfer_depth,omitzero"`
	MaxTransferEntries int   `toml:"max_transfer_entries,omitzero"`
	MaxTransferBytes   int64 `toml:"max_transfer_bytes,omitzero"`
}

const (
	DefaultTransferLimit = 5
	MaxTransferLimit     = 10

	DefaultTransferDepth   = 64
	DefaultTransferEntries = 100000
)

// TransferLimit is the cap to use. A negative or oversized value is corrected,
// and note says so for the caller to log; it is empty when nothing was changed.
func (c Config) TransferLimit() (limit int, note string) {
	switch {
	case c.MaxTransfers == 0:
		return DefaultTransferLimit, ""
	case c.MaxTransfers < 0:
		return DefaultTransferLimit, fmt.Sprintf("max_transfers = %d is negative; using %d", c.MaxTransfers, DefaultTransferLimit)
	case c.MaxTransfers > MaxTransferLimit:
		return MaxTransferLimit, fmt.Sprintf("max_transfers = %d is above %d; using %d", c.MaxTransfers, MaxTransferLimit, MaxTransferLimit)
	}
	return c.MaxTransfers, ""
}

// WalkLimits are the limits on one folder transfer, with a note per negative
// value corrected to its default. A bytes value of zero means no limit.
func (c Config) WalkLimits() (depth, entries int, bytes int64, notes []string) {
	depth, entries, bytes = c.MaxTransferDepth, c.MaxTransferEntries, c.MaxTransferBytes
	if depth < 0 {
		notes = append(notes, fmt.Sprintf("max_transfer_depth = %d is negative; using %d", depth, DefaultTransferDepth))
	}
	if depth <= 0 {
		depth = DefaultTransferDepth
	}
	if entries < 0 {
		notes = append(notes, fmt.Sprintf("max_transfer_entries = %d is negative; using %d", entries, DefaultTransferEntries))
	}
	if entries <= 0 {
		entries = DefaultTransferEntries
	}
	if bytes < 0 {
		notes = append(notes, fmt.Sprintf("max_transfer_bytes = %d is negative; using no limit", bytes))
		bytes = 0
	}
	return depth, entries, bytes, notes
}

// Path is os.UserConfigDir per platform: $XDG_CONFIG_HOME or ~/.config on
// Linux, %AppData% on Windows, ~/Library/Application Support on macOS.
func Path() (string, error) { return inConfigDir("config.toml") }

// HistoryPath is a file of its own: the app rewrites it after every
// connection, and config.toml is the one the user edits by hand.
func HistoryPath() (string, error) { return inConfigDir("history.toml") }

func inConfigDir(name string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "lazyftp", name), nil
}

// Push puts c first, dropping an earlier copy of the same server and whatever
// falls past max. The name is ignored: history entries are servers, not favorites.
func Push(list []Connection, c Connection, max int) []Connection {
	c.Name = ""
	out := []Connection{c}
	for _, x := range list {
		x.Name = ""
		if x != c && len(out) < max {
			out = append(out, x)
		}
	}
	return out
}

// Load never fails the caller: a missing file is the first run, and a
// malformed one returns the defaults together with the parse error to log.
func Load(path string) (Config, error) {
	var c Config
	_, err := toml.DecodeFile(path, &c)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, err
	}
	return c, nil
}

// Save writes through a temporary file so a crash never leaves half a config.
func Save(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := toml.NewEncoder(f).Encode(c); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
