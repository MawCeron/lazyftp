package transfer

import (
	"path"
	"path/filepath"
)

func (j Job) destName() string {
	if j.DestName != "" {
		return j.DestName
	}
	return j.File.Name
}

func (j Job) destPath() string {
	if j.Direction == Download {
		return filepath.Join(j.LocalPath, j.destName())
	}
	return path.Join(j.RemotePath, j.destName())
}
