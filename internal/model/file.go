package model

import (
	"io/fs"
	"time"
)

type FileType int

const (
	FileTypeFile FileType = iota
	FileTypeDir
	FileTypeSymlink
)

type FileInfo struct {
	Name     string
	Size     int64
	ModTime  time.Time
	Type     FileType
	IsHidden bool

	// Mode holds the permission bits only. Only SFTP listings fill it.
	Mode fs.FileMode
}

func (f FileInfo) IsDir() bool {
	return f.Type == FileTypeDir
}
