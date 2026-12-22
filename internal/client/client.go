package client

import (
	"context"
	"io/fs"
	"time"

	"github.com/MawCeron/lazyftp/internal/model"
)

// dialTimeout bounds how long establishing a connection may take. Left unset,
// a dial waits out the operating system's TCP timeout instead.
const dialTimeout = 10 * time.Second

type Client interface {
	Connect(host, user, pass string, port int) error
	Disconnect() error
	List(path string) ([]model.FileInfo, error)
	// Upload and Download take both ends as full file paths: the destination
	// may be named differently from the source.
	Upload(ctx context.Context, localPath, remotePath string, progress func(int64)) error
	Download(ctx context.Context, remotePath, localPath string, progress func(int64)) error
	Mkdir(path string) error
	// Getwd is the directory the server puts a session in after login.
	Getwd() (string, error)
	Rename(oldPath, newPath string) error
	// Chmod sets the permission bits of path. Only SFTP can; FTP returns an error.
	Chmod(path string, mode fs.FileMode) error
	// KeepMode gives replacement the permission bits of original, if original
	// exists. Only SFTP can; on FTP it does nothing.
	KeepMode(original, replacement string) error
	Delete(path string, isDir bool) error
}
