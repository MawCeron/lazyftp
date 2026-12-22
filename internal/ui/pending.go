package ui

import (
	"github.com/MawCeron/lazyftp/internal/config"
	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/transfer"
	"slices"
)

// pendingFrom turns unfinished jobs into the entries written to disk.
func pendingFrom(server config.Connection, jobs []transfer.Job) []config.PendingJob {
	entries := make([]config.PendingJob, len(jobs))
	for i, j := range jobs {
		direction := "upload"
		if j.Direction == transfer.Download {
			direction = "download"
		}
		entries[i] = config.PendingJob{
			Host: server.Host, User: server.User, Port: server.Port, Protocol: server.Protocol,
			Direction: direction,
			LocalDir:  j.LocalPath,
			RemoteDir: j.RemotePath,
			Name:      j.File.Name,
			Size:      j.File.Size,
			Dir:       j.File.IsDir(),
			DestName:  j.DestName,
		}
	}
	return entries
}

// jobFrom is the inverse of pendingFrom. It refuses a direction it does not
// know, which only a hand-edited file can hold.
func jobFrom(p config.PendingJob) (transfer.Job, bool) {
	var direction transfer.Direction
	switch p.Direction {
	case "upload":
		direction = transfer.Upload
	case "download":
		direction = transfer.Download
	default:
		return transfer.Job{}, false
	}
	file := model.FileInfo{Name: p.Name, Size: p.Size}
	if p.Dir {
		file.Type = model.FileTypeDir
	}
	return transfer.Job{File: file, LocalPath: p.LocalDir, RemotePath: p.RemoteDir, Direction: direction, DestName: p.DestName}, true
}

// WithPendingPath installs where unfinished transfers are written.
func (a App) WithPendingPath(path string) App {
	a.pendingPath = path
	return a
}

// recordPending appends the unfinished jobs to the file. It runs before the
// transfers are stopped, because the stop cancels them and the manager forgets
// them. A failure is logged and never stops the quit.
func (a App) recordPending() App {
	if a.pendingPath == "" || a.manager == nil {
		return a
	}
	jobs := a.manager.Pending()
	if len(jobs) == 0 {
		return a
	}
	existing, err := config.LoadPending(a.pendingPath)
	if err != nil {
		a.log = a.log.Add("Ignoring pending transfers file: "+err.Error(), LogInfo)
		existing = nil
	}
	entries := existing
	for _, p := range pendingFrom(a.connServer, jobs) {
		// Esc on the dialog keeps entries, so the same job comes back next time.
		if !slices.Contains(entries, p) {
			entries = append(entries, p)
		}
	}
	if err := config.SavePending(a.pendingPath, entries); err != nil {
		a.log = a.log.Add("Could not save pending transfers: "+err.Error(), LogError)
		return a
	}
	a.pendingRecorded = true
	return a
}

// offerPending opens the dialog when a past session left transfers
// unfinished on the server just connected to.
func (a App) offerPending() App {
	if a.pendingPath == "" {
		return a
	}
	all, err := config.LoadPending(a.pendingPath)
	if err != nil {
		a.log = a.log.Add("Ignoring pending transfers file: "+err.Error(), LogInfo)
		return a
	}
	var mine []config.PendingJob
	for _, p := range all {
		if p.Server().SameServer(a.connServer) {
			mine = append(mine, p)
		}
	}
	if len(mine) > 0 {
		a.pending = &pendingDialog{jobs: mine}
		// The help screen would hide a dialog that takes the keys.
		a.helpOpen = false
	}
	return a
}
