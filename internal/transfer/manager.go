package transfer

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/MawCeron/lazyftp/internal/client"
	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/shared"
)

// transferSeq hands out the ID that ties a transfer's Start/Progress/Error/Done
// messages together. Filename alone can't do this: re-transferring a file
// that shares a name with an earlier (possibly already-finished) row would
// update both by matching on Filename.
var transferSeq atomic.Int64

var jobSeq atomic.Int64

type Direction int

const (
	Upload Direction = iota
	Download
)

type Job struct {
	File       model.FileInfo
	LocalPath  string
	RemotePath string
	Direction  Direction

	OnExisting OnExisting
	// DestName is the name at the destination; empty means File.Name.
	DestName string

	id  int64
	ctx context.Context

	// row is the Processes row Enqueue gave a single-file job; 0 means run
	// makes its own.
	row int64

	// existing is the destination listing a folder job read for this level,
	// name to whether it is a folder; nil means the job looks for itself.
	existing map[string]bool
	// policy is the OnExisting a folder job's files share.
	policy *OnExisting
	// walk is the folder job's progress against its limits; depth is the
	// level of this folder in it, the top one being 1.
	walk  *walk
	depth int
}

func (j Job) direction() shared.TransferDirection {
	if j.Direction == Download {
		return shared.DirectionDownload
	}
	return shared.DirectionUpload
}

// context is Background for a Job built by hand rather than through Enqueue.
func (j Job) context() context.Context {
	if j.ctx == nil {
		return context.Background()
	}
	return j.ctx
}

type Manager struct {
	client  client.Client
	program func() *tea.Program
	active  atomic.Int32

	mu      sync.Mutex
	jobs    map[int64]liveJob
	limit   int
	limits  Limits
	running int
	queue   []queued
	parts   map[string]struct{}

	// freeSpace is replaced in tests.
	freeSpace func(dir string) (uint64, error)
}

// liveJob is a job that has been enqueued and has not ended yet.
type liveJob struct {
	cancel context.CancelFunc
	info   ActiveJob
	job    Job
}

// ActiveJob describes a job that is running or waiting for a slot.
type ActiveJob struct {
	ID        int64
	Name      string
	Dir       bool
	Direction Direction
	Queued    bool
}

// queued is a job waiting for a free slot, with the function that runs it.
type queued struct {
	job Job
	run func(Job)
}

// Active counts jobs still running, a recursive directory transfer being one
// job for its whole tree, including the moments between its files.
func (m *Manager) Active() int { return int(m.active.Load()) }

// NewManager runs at most limit jobs at once and queues the rest; a limit
// below one is taken as one.
func NewManager(c client.Client, p func() *tea.Program, limit int) *Manager {
	return &Manager{
		client:  c,
		program: p,
		limit:   max(limit, 1),
		limits:  DefaultLimits,

		freeSpace: freeSpace,
	}
}

func (m *Manager) Limit() int { return m.limit }

// Enqueue returns the ID of each job, in order, which Cancel takes, and the
// queued row of each single-file job. The rows are returned, not sent, because
// Enqueue runs inside Update and Program.Send would wait for the very loop that
// is calling it. The caller shows them before returning to the loop, which
// keeps them ahead of the first progress message of the job they belong to.
func (m *Manager) Enqueue(jobs []Job) ([]int64, []shared.Transfer) {
	ids := make([]int64, len(jobs))
	var rows []shared.Transfer
	for i, job := range jobs {
		job.id, job.ctx = m.register(job)
		ids[i] = job.id
		m.active.Add(1)
		if row, ok := m.queuedRow(job); ok {
			job.row = row.ID
			rows = append(rows, row)
		}

		run := m.run
		switch {
		case job.File.IsDir() && job.Direction == Upload:
			run = m.runDir
		case job.File.IsDir() && job.Direction == Download:
			run = m.runDirDownload
		}

		m.mu.Lock()
		m.queue = append(m.queue, queued{job, run})
		m.mu.Unlock()
	}
	m.dispatch()
	return ids, rows
}

// queuedRow gives a waiting file job its row up front, so it shows as queued
// instead of being absent. A directory has no row of its own, and a download
// whose name run will refuse never gets one.
func (m *Manager) queuedRow(job Job) (shared.Transfer, bool) {
	if m.program() == nil || job.File.IsDir() || (job.Direction == Download && !safeName(job.File.Name)) {
		return shared.Transfer{}, false
	}
	return shared.Transfer{
		ID:        transferSeq.Add(1),
		Filename:  job.File.Name,
		Total:     job.File.Size,
		Direction: job.direction(),
		Status:    shared.StatusQueued,
	}, true
}

// dispatch starts queued jobs, oldest first, while a slot is free.
func (m *Manager) dispatch() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for m.running < m.limit && len(m.queue) > 0 {
		q := m.queue[0]
		m.queue = m.queue[1:]
		m.running++
		go m.guard(q.job, q.run)
	}
}

// release hands the slot of a job that ended, however it ended, to the next.
func (m *Manager) release() {
	m.mu.Lock()
	m.running--
	m.mu.Unlock()
	m.dispatch()
}

func (m *Manager) register(job Job) (int64, context.Context) {
	ctx, cancel := context.WithCancel(context.Background())
	id := jobSeq.Add(1)

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.jobs == nil {
		m.jobs = map[int64]liveJob{}
	}
	m.jobs[id] = liveJob{cancel, ActiveJob{
		ID:        id,
		Name:      job.File.Name,
		Dir:       job.File.IsDir(),
		Direction: job.Direction,
	}, Job{
		File:       job.File,
		LocalPath:  job.LocalPath,
		RemotePath: job.RemotePath,
		Direction:  job.Direction,
		DestName:   job.DestName,
	}}
	return id, ctx
}

// Cancel reports whether the job was still registered: false for an unknown
// job, one that already finished, or one already cancelled.
//
// A job still in the queue is taken out under the lock dispatch uses, so it is
// either started or removed, never both.
func (m *Manager) Cancel(id int64) bool {
	m.mu.Lock()
	live, ok := m.jobs[id]
	delete(m.jobs, id)
	var waiting *Job
	for i, q := range m.queue {
		if q.job.id == id {
			waiting = &q.job
			m.queue = slices.Delete(m.queue, i, i+1)
			break
		}
	}
	m.mu.Unlock()

	if ok {
		live.cancel()
	}
	if waiting != nil {
		m.dropQueued(*waiting)
	}
	return ok
}

// Jobs lists the jobs that are running or waiting, in the order they were
// enqueued.
func (m *Manager) Jobs() []ActiveJob {
	m.mu.Lock()
	defer m.mu.Unlock()

	waiting := map[int64]bool{}
	for _, q := range m.queue {
		waiting[q.job.id] = true
	}
	jobs := make([]ActiveJob, 0, len(m.jobs))
	for id, live := range m.jobs {
		live.info.Queued = waiting[id]
		jobs = append(jobs, live.info)
	}
	slices.SortFunc(jobs, func(a, b ActiveJob) int { return cmp.Compare(a.ID, b.ID) })
	return jobs
}

// Pending returns the jobs that were enqueued and have not ended, queued or
// running, in the order they were enqueued, as plain jobs ready to enqueue
// again. A folder is one job.
func (m *Manager) Pending() []Job {
	m.mu.Lock()
	defer m.mu.Unlock()

	ids := make([]int64, 0, len(m.jobs))
	for id := range m.jobs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	jobs := make([]Job, len(ids))
	for i, id := range ids {
		jobs[i] = m.jobs[id].job
	}
	return jobs
}

// dropQueued closes the books on a job that never ran: no guard will do it.
// Cancel is called from Update, so the messages go out from another goroutine.
func (m *Manager) dropQueued(job Job) {
	m.active.Add(-1)

	p := m.program()
	if p == nil {
		return
	}
	message := "Cancelled transfer: " + job.File.Name
	if job.File.IsDir() {
		message = "Cancelled: " + job.File.Name
	}
	go func() {
		if job.row != 0 {
			p.Send(shared.TransferCancelledMsg{ID: job.row, Filename: job.File.Name})
		}
		p.Send(shared.LogMsg{Message: message, Level: shared.LogInfo})
	}()
}

// forget releases the job's context once its transfer has returned.
func (m *Manager) forget(id int64) {
	m.mu.Lock()
	live, ok := m.jobs[id]
	delete(m.jobs, id)
	m.mu.Unlock()

	if ok {
		live.cancel()
	}
}

// These goroutines run outside Bubble Tea, whose own panic recovery never sees
// them. Recursive directory transfers share these frames, so one guard covers
// the whole tree.
func (m *Manager) guard(job Job, run func(Job)) {
	defer m.active.Add(-1)
	defer m.release()
	defer m.forget(job.id)
	defer func() {
		r := recover()
		if r == nil {
			return
		}

		p := m.program()
		if p == nil {
			return
		}

		p.Send(shared.LogMsg{
			Message: fmt.Sprintf("Transfer of %s failed: %v", job.File.Name, r),
			Level:   shared.LogError,
		})
	}()

	run(job)

	if job.File.IsDir() && job.context().Err() != nil {
		if p := m.program(); p != nil {
			p.Send(shared.LogMsg{
				Message: fmt.Sprintf("Cancelled: %s", job.File.Name),
				Level:   shared.LogInfo,
			})
		}
	}
}

func (m *Manager) runDir(job Job) {
	p := m.program()
	if p == nil {
		return
	}
	if job.context().Err() != nil {
		return
	}
	job = m.begin(job)
	if !job.walk.enter(p, job.depth) {
		return
	}
	job, ok := m.settle(p, job)
	if !ok || job.context().Err() != nil {
		return
	}
	if job.policy == nil {
		policy := job.OnExisting
		job.policy = &policy
	}

	localDirPath := filepath.Join(job.LocalPath, job.File.Name)
	remoteDirPath := path.Join(job.RemotePath, job.destName())
	existing := map[string]bool{}

	// MKD/Mkdir refuses a directory that already exists. Uploading into one
	// merges with it, and settle decides each file inside against OnExisting.
	if mkErr := m.client.Mkdir(remoteDirPath); mkErr != nil {
		if !m.remoteDirExists(job.RemotePath, job.File.Name) {
			p.Send(shared.LogMsg{
				Message: fmt.Sprintf("Error creating remote directory %s: %v", job.File.Name, mkErr),
				Level:   shared.LogError,
			})
			job.walk.fail()
			return
		}
		p.Send(shared.LogMsg{
			Message: fmt.Sprintf("Directory already exists, merging: %s", remoteDirPath),
			Level:   shared.LogInfo,
		})
		existing = nil
		if entries, err := m.client.List(remoteDirPath); err == nil {
			existing = listing(entries)
		}
	} else {
		p.Send(shared.LogMsg{
			Message: fmt.Sprintf("Directory created: %s", remoteDirPath),
			Level:   shared.LogInfo,
		})
	}

	entries, err := os.ReadDir(localDirPath)
	if err != nil {
		p.Send(shared.LogMsg{
			Message: fmt.Sprintf("Error reading directory %s: %v", localDirPath, err),
			Level:   shared.LogError,
		})
		job.walk.fail()
		return
	}
	if job.depth == 1 {
		defer job.walk.finish(p, job.context(), Upload)
	}

	for _, entry := range entries {
		if job.context().Err() != nil || job.walk.stopped {
			return
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}

		fileType := model.FileTypeFile
		if entry.IsDir() {
			fileType = model.FileTypeDir
		}

		subJob := Job{
			File: model.FileInfo{
				Name: entry.Name(),
				Size: info.Size(),
				Type: fileType,
			},
			LocalPath:  localDirPath,
			RemotePath: remoteDirPath,
			Direction:  Upload,
			OnExisting: job.OnExisting,
			id:         job.id,
			ctx:        job.ctx,
			existing:   existing,
			policy:     job.policy,
			walk:       job.walk,
			depth:      job.depth + 1,
		}

		if !job.walk.next(p, subJob.File) {
			return
		}
		if entry.IsDir() {
			m.runDir(subJob)
		} else {
			m.run(subJob)
		}
	}
}

// remoteDirExists reports whether parent already lists a directory entry
// named name -- the only way to tell "already exists" apart from a real
// Mkdir failure (permission denied, disk full, connection dropped) without
// depending on server-specific error codes.
func (m *Manager) remoteDirExists(parent, name string) bool {
	entries, err := m.client.List(parent)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.Name == name && e.IsDir() {
			return true
		}
	}
	return false
}

// runDirDownload mirrors runDir for the opposite direction: it recreates the
// directory locally instead of remotely, and lists the remote side instead of
// walking the local filesystem. m.client.List already returns []model.FileInfo,
// so unlike runDir there's no os.DirEntry to convert.
func (m *Manager) runDirDownload(job Job) {
	p := m.program()
	if p == nil {
		return
	}
	if !m.acceptName(p, job.File.Name) {
		job.walk.skip()
		return
	}
	if job.context().Err() != nil {
		return
	}
	job = m.begin(job)
	if !job.walk.enter(p, job.depth) {
		return
	}
	job, ok := m.settle(p, job)
	if !ok || job.context().Err() != nil {
		return
	}
	if job.policy == nil {
		policy := job.OnExisting
		job.policy = &policy
	}

	localDirPath := filepath.Join(job.LocalPath, job.destName())
	remoteDirPath := path.Join(job.RemotePath, job.File.Name)

	if err := os.MkdirAll(localDirPath, 0o755); err != nil {
		p.Send(shared.LogMsg{
			Message: fmt.Sprintf("Error creating local directory %s: %v", job.File.Name, err),
			Level:   shared.LogError,
		})
		job.walk.fail()
		return
	}

	p.Send(shared.LogMsg{
		Message: fmt.Sprintf("Directory created: %s", localDirPath),
		Level:   shared.LogInfo,
	})

	var existing map[string]bool
	if local, err := os.ReadDir(localDirPath); err == nil {
		existing = map[string]bool{}
		for _, e := range local {
			existing[Fold(e.Name())] = e.IsDir()
		}
	}

	entries, err := m.client.List(remoteDirPath)
	if err != nil {
		p.Send(shared.LogMsg{
			Message: fmt.Sprintf("Error listing remote directory %s: %v", remoteDirPath, err),
			Level:   shared.LogError,
		})
		job.walk.fail()
		return
	}
	if job.depth == 1 {
		defer job.walk.finish(p, job.context(), Download)
	}

	for _, entry := range entries {
		if job.context().Err() != nil || job.walk.stopped {
			return
		}
		subJob := Job{
			File:       entry,
			LocalPath:  localDirPath,
			RemotePath: remoteDirPath,
			Direction:  Download,
			OnExisting: job.OnExisting,
			id:         job.id,
			ctx:        job.ctx,
			existing:   existing,
			policy:     job.policy,
			walk:       job.walk,
			depth:      job.depth + 1,
		}

		if !job.walk.next(p, entry) {
			return
		}
		if entry.IsDir() {
			m.runDirDownload(subJob)
		} else {
			m.run(subJob)
		}
	}
}

// safeName is true for a name that, joined to a directory, lands directly
// inside it. filepath.Join cleans ".." instead of refusing it, so the check has
// to happen before the join.
func safeName(name string) bool {
	return name != "." && filepath.IsLocal(name) && !strings.ContainsAny(name, "/"+string(filepath.Separator))
}

// acceptName logs and refuses a name a server sent that is not safe to build a
// local path from.
func (m *Manager) acceptName(p *tea.Program, name string) bool {
	if safeName(name) {
		return true
	}
	p.Send(shared.LogMsg{
		Message: fmt.Sprintf("Skipping %q: the server sent a name that is not a single file name", name),
		Level:   shared.LogError,
	})
	return false
}

// discardPartial removes the part a transfer that did not finish left behind.
func (m *Manager) discardPartial(p *tea.Program, job Job) {
	var err error
	switch job.Direction {
	case Upload:
		err = m.client.Delete(job.partPath(), false)
	case Download:
		err = os.Remove(job.partPath())
		if os.IsNotExist(err) {
			err = nil
		}
	}
	if err != nil {
		p.Send(shared.LogMsg{
			Message: fmt.Sprintf("Could not remove the partial file %s: %v", filepath.Base(job.partPath()), err),
			Level:   shared.LogError,
		})
	}
}

// expectedSize is the size a finished transfer must have moved, and whether
// there is one to check. The panel's listing may be old, so an upload asks the
// local file as it is now, through any link, and a download lists its
// directory again. A symlink a server listed reports the link's size, so it is
// not checked.
func (m *Manager) expectedSize(job Job) (int64, bool) {
	if job.Direction == Upload {
		info, err := os.Stat(filepath.Join(job.LocalPath, job.File.Name))
		if err != nil {
			return 0, false
		}
		return info.Size(), info.Mode().IsRegular()
	}
	file := job.File
	if job.policy == nil {
		// A folder walk listed its files moments ago; a lone file was listed
		// whenever the panel last was.
		if entries, err := m.client.List(job.RemotePath); err == nil {
			if i := slices.IndexFunc(entries, func(e model.FileInfo) bool { return e.Name == file.Name }); i >= 0 {
				file = entries[i]
			}
		}
	}
	return file.Size, file.Type == model.FileTypeFile
}

// fits refuses a download the local disk cannot hold. Free space that cannot
// be read does not stop it.
func (m *Manager) fits(job Job) error {
	size := job.File.Size
	if job.File.Type != model.FileTypeFile || size <= 0 {
		return nil
	}
	free, err := m.freeSpace(job.LocalPath)
	if err != nil || uint64(size) <= free {
		return nil
	}
	return fmt.Errorf("Not enough space for %s: %s needed, %s free", job.File.Name, shared.FormatSize(size), shared.FormatSize(int64(free)))
}

// movedNot is a finished upload that could not be moved into place: its part
// holds the only complete copy, so it stays.
type movedNot struct{ error }

func (e movedNot) Unwrap() error { return e.error }

// place moves a finished part to the destination, replacing what is there.
func (m *Manager) place(p *tea.Program, job Job) error {
	if job.Direction == Upload {
		if err := m.client.KeepMode(job.destPath(), job.partPath()); err != nil {
			p.Send(shared.LogMsg{
				Message: fmt.Sprintf("Could not keep the permissions of %s: %v", job.destPath(), err),
				Level:   shared.LogError,
			})
		}
		if m.client.Rename(job.partPath(), job.destPath()) == nil {
			return nil
		}
		// Not every server renames over a file. The part is complete, so
		// deleting the old one first loses nothing; its error is not news, as
		// the file may not exist.
		m.client.Delete(job.destPath(), false)
		if err := m.client.Rename(job.partPath(), job.destPath()); err != nil {
			return movedNot{err}
		}
		return nil
	}
	if info, err := os.Stat(job.destPath()); err == nil {
		if err := os.Chmod(job.partPath(), info.Mode().Perm()); err != nil {
			return err
		}
	}
	return os.Rename(job.partPath(), job.destPath())
}

func (m *Manager) run(job Job) {
	p := m.program()
	if p == nil {
		return
	}

	filename := job.File.Name
	if job.Direction == Download && !m.acceptName(p, filename) {
		job.walk.skip()
		return
	}
	job, ok := m.settle(p, job)
	if !ok {
		return
	}
	if job.context().Err() != nil {
		if job.row != 0 {
			p.Send(shared.TransferCancelledMsg{ID: job.row, Filename: filename})
		}
		p.Send(shared.LogMsg{
			Message: fmt.Sprintf("Cancelled transfer: %s", filename),
			Level:   shared.LogInfo,
		})
		return
	}
	id := job.row
	if id == 0 {
		id = transferSeq.Add(1)
	}

	// Only run knows the row's ID, and a row left at "in progress" stays so for
	// the rest of the session. The panic goes on to guard, which logs it.
	defer func() {
		if r := recover(); r != nil {
			p.Send(shared.TransferErrorMsg{ID: id, Filename: filename, Err: fmt.Errorf("%v", r)})
			panic(r)
		}
	}()

	if job.row != 0 {
		p.Send(shared.TransferProgressMsg{ID: id, Filename: filename})
	} else {
		p.Send(shared.TransferStartMsg{
			Transfer: shared.Transfer{
				ID:        id,
				Filename:  filename,
				Total:     job.File.Size,
				Direction: job.direction(),
				Status:    shared.StatusInProgress,
			},
		})
	}

	var moved atomic.Int64
	progress := func(current int64) {
		moved.Store(current)
		p.Send(shared.TransferProgressMsg{
			ID:       id,
			Filename: filename,
			Current:  current,
		})
	}

	// Dropped after the cleanup below, so what stays listed may be left behind.
	part := job.partPath()
	if job.Direction == Upload {
		part += " (on the server)"
	}
	m.track(part)
	// A part kept because it holds the only copy is still there at exit.
	keepPart := false
	defer func() {
		if !keepPart {
			m.untrack(part)
		}
	}()

	var err error
	if job.Direction == Download {
		err = m.fits(job)
	}
	start := time.Now()
	switch {
	case err != nil:
	case job.Direction == Upload:
		err = m.client.Upload(job.context(), filepath.Join(job.LocalPath, filename), job.partPath(), progress)
	case job.Direction == Download:
		err = m.client.Download(job.context(), path.Join(job.RemotePath, filename), job.partPath(), progress)
	}
	if want, ok := m.expectedSize(job); err == nil && ok && moved.Load() != want {
		err = fmt.Errorf("size mismatch: got %d bytes, expected %d", moved.Load(), want)
	}
	if err == nil {
		err = m.place(p, job)
	}

	if err != nil {
		// Checked before a cancel: the part may be the only copy left.
		var kept movedNot
		if errors.As(err, &kept) {
			keepPart = true
			job.walk.fail()
			err = kept.error
			p.Send(shared.TransferErrorMsg{ID: id, Filename: filename, Err: err})
			p.Send(shared.LogMsg{
				Message: fmt.Sprintf("Could not move %s into place: %v. The new file is kept as %s", job.destPath(), err, job.partPath()),
				Level:   shared.LogError,
			})
			return
		}
		if job.context().Err() != nil {
			m.discardPartial(p, job)
			p.Send(shared.TransferCancelledMsg{ID: id, Filename: filename})
			p.Send(shared.LogMsg{
				Message: fmt.Sprintf("Cancelled transfer: %s", filename),
				Level:   shared.LogInfo,
			})
			return
		}
		m.discardPartial(p, job)
		job.walk.fail()
		p.Send(shared.TransferErrorMsg{
			ID:       id,
			Filename: filename,
			Err:      err,
		})
		p.Send(shared.LogMsg{
			Message: fmt.Sprintf("Error: %s — %v", filename, err),
			Level:   shared.LogError,
		})
	} else {
		job.walk.done(moved.Load())
		p.Send(shared.LogMsg{
			Message: doneLine(job.Direction, filename, moved.Load(), time.Since(start)),
			Level:   shared.LogSuccess,
		})
		p.Send(shared.TransferDoneMsg{ID: id, Filename: filename})
	}
}
