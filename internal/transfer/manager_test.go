package transfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/MawCeron/lazyftp/internal/model"
	"github.com/MawCeron/lazyftp/internal/shared"
)

// noopModel is the minimal tea.Model a headless Program needs to run so that
// runDirDownload's p.Send calls -- gated behind m.program() being non-nil --
// have somewhere to land instead of blocking.
type noopModel struct{}

func (noopModel) Init() tea.Cmd                       { return nil }
func (noopModel) Update(tea.Msg) (tea.Model, tea.Cmd) { return noopModel{}, nil }
func (noopModel) View() tea.View                      { return tea.NewView("") }

// startHeadlessProgram runs a real, minimal tea.Program in the background so
// production code that only checks "is there a program to Send to" behaves as
// it would for real, without a terminal.
func startHeadlessProgram(t *testing.T) *tea.Program {
	t.Helper()
	p := tea.NewProgram(noopModel{},
		tea.WithInput(strings.NewReader("")),
		tea.WithOutput(io.Discard),
		tea.WithoutRenderer(),
		tea.WithoutSignalHandler(),
		tea.WithoutSignals(),
	)
	runProgram(t, p)
	return p
}

// dirClient is a stub Client backing a small in-memory remote directory tree,
// for exercising runDirDownload's recursion without a real server.
type dirClient struct {
	tree     map[string][]model.FileInfo
	fail     map[string]error // remote paths whose Download should fail
	mkdirErr map[string]error // remote paths whose Mkdir should fail

	mkdirCalls []string
	downloaded []string
	uploaded   []string
}

func (c *dirClient) Connect(string, string, string, int) error { return nil }
func (c *dirClient) Disconnect() error                         { return nil }
func (c *dirClient) List(path string) ([]model.FileInfo, error) {
	return c.tree[path], nil
}

// Upload sends the whole local file, as far as progress can tell.
func (c *dirClient) Upload(_ context.Context, localPath, remotePath string, progress func(int64)) error {
	c.uploaded = append(c.uploaded, remotePath)
	if info, err := os.Stat(localPath); err == nil {
		progress(info.Size())
	}
	return nil
}
func (c *dirClient) Download(_ context.Context, remotePath, _ string, _ func(int64)) error {
	c.downloaded = append(c.downloaded, remotePath)
	if err, ok := c.fail[remotePath]; ok {
		return err
	}
	return nil
}
func (c *dirClient) Getwd() (string, error)          { return "/", nil }
func (c *dirClient) Chmod(string, fs.FileMode) error { return nil }
func (c *dirClient) Mkdir(path string) error {
	c.mkdirCalls = append(c.mkdirCalls, path)
	return c.mkdirErr[path]
}

// Rename moves an upload to its final name, so uploaded lists where each file
// ended up.
func (c *dirClient) Rename(from, to string) error {
	if i := slices.Index(c.uploaded, from); i >= 0 {
		c.uploaded[i] = to
	}
	return nil
}
func (c *dirClient) Delete(string, bool) error     { return nil }
func (c *dirClient) KeepMode(string, string) error { return nil }

// Transfers run as bare goroutines, outside Bubble Tea's panic handling. An
// unrecovered panic in one of them ends the process with the terminal still in
// raw mode, so reaching the end of this test is the whole assertion.
func TestAPanickingTransferDoesNotTakeTheProcessDown(t *testing.T) {
	m := NewManager(nil, func() *tea.Program { return nil }, 5)

	m.guard(Job{File: model.FileInfo{Name: "report.pdf"}}, func(Job) {
		panic("the server hung up mid-write")
	})
}

// recorder is a tea.Model that hands every message to a channel, so a test can
// see what a transfer sent to the program.
type recorder struct {
	msgs chan tea.Msg
	// ready, when set, is closed once the program is running.
	ready chan struct{}
}

func (r recorder) Init() tea.Cmd {
	if r.ready == nil {
		return nil
	}
	return func() tea.Msg { close(r.ready); return nil }
}
func (r recorder) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	r.msgs <- msg
	return r, nil
}
func (recorder) View() tea.View { return tea.NewView("") }

type panickingClient struct{ dirClient }

func (panickingClient) Upload(context.Context, string, string, func(int64)) error {
	panic("the server hung up")
}

func TestAPanickingTransferMarksItsOwnRowAsFailed(t *testing.T) {
	r := recorder{msgs: make(chan tea.Msg, 16)}
	p := tea.NewProgram(r,
		tea.WithInput(strings.NewReader("")),
		tea.WithOutput(io.Discard),
		tea.WithoutRenderer(),
		tea.WithoutSignalHandler(),
		tea.WithoutSignals(),
	)
	runProgram(t, p)
	m := NewManager(&panickingClient{}, func() *tea.Program { return p }, 5)

	m.guard(Job{File: model.FileInfo{Name: "report.pdf"}, Direction: Upload}, m.run)

	var started, failed int64
	timeout := time.After(5 * time.Second)
	for failed == 0 {
		select {
		case msg := <-r.msgs:
			switch msg := msg.(type) {
			case shared.TransferStartMsg:
				started = msg.Transfer.ID
			case shared.TransferErrorMsg:
				failed = msg.ID
			}
		case <-timeout:
			t.Fatal("no TransferErrorMsg arrived for the panicking transfer")
		}
	}
	if started == 0 || failed != started {
		t.Errorf("error was attributed to row %d, want the started row %d", failed, started)
	}
}

// startRecordingProgram runs a headless program and hands back every message
// sent to it.
func startRecordingProgram(t *testing.T) (*tea.Program, <-chan tea.Msg) {
	t.Helper()
	r := recorder{msgs: make(chan tea.Msg, 64), ready: make(chan struct{})}
	p := tea.NewProgram(r,
		tea.WithInput(strings.NewReader("")),
		tea.WithOutput(io.Discard),
		tea.WithoutRenderer(),
		tea.WithoutSignalHandler(),
		tea.WithoutSignals(),
	)
	go p.Run()
	// Quitting a program that has not started yet races Run against Wait.
	select {
	case <-r.ready:
	case <-time.After(5 * time.Second):
		t.Fatal("the program never started")
	}
	t.Cleanup(func() {
		p.Quit()
		p.Wait()
	})
	return p, r.msgs
}

// waitFor returns the first message for which match is true.
func waitFor(t *testing.T, msgs <-chan tea.Msg, match func(tea.Msg) bool) tea.Msg {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case msg := <-msgs:
			if match(msg) {
				return msg
			}
		case <-timeout:
			t.Fatal("the message never arrived")
		}
	}
}

func waitForIdle(t *testing.T, m *Manager) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for m.Active() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("%d job(s) still active", m.Active())
		}
		time.Sleep(time.Millisecond)
	}
}

func isStart(msg tea.Msg) bool { _, ok := msg.(shared.TransferStartMsg); return ok }
func isDone(msg tea.Msg) bool  { _, ok := msg.(shared.TransferDoneMsg); return ok }

// isRunning is the first message of a file job that has left the queue: its
// row was made at Enqueue, so Start no longer says the transfer began.
func isRunning(msg tea.Msg) bool   { _, ok := msg.(shared.TransferProgressMsg); return ok }
func isCancelled(msg tea.Msg) bool { _, ok := msg.(shared.TransferCancelledMsg); return ok }
func endsRow(msg tea.Msg) bool {
	_, failed := msg.(shared.TransferErrorMsg)
	return failed || isCancelled(msg)
}

// ctxClient holds every transfer until its context is cancelled or release is
// closed, except the files named in pass, which finish at once, call
// afterPass and, on download, leave the file behind. It records the name of
// every file it was asked to transfer.
type ctxClient struct {
	dirClient
	pass      map[string]bool
	release   chan struct{}
	afterPass func()

	mu        sync.Mutex
	requested []string
}

func (c *ctxClient) hold(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.release:
		return nil
	}
}

func (c *ctxClient) record(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requested = append(c.requested, name)
}

func (c *ctxClient) asked() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.requested...)
}

func (c *ctxClient) finish() error {
	if c.afterPass != nil {
		c.afterPass()
	}
	return nil
}

func (c *ctxClient) Upload(ctx context.Context, localPath, _ string, progress func(int64)) error {
	name := filepath.Base(localPath)
	c.record(name)
	if c.pass[name] {
		if info, err := os.Stat(localPath); err == nil {
			progress(info.Size())
		}
		return c.finish()
	}
	return c.hold(ctx)
}

func (c *ctxClient) Download(ctx context.Context, remotePath, localPath string, _ func(int64)) error {
	name := path.Base(remotePath)
	c.record(name)
	if c.pass[name] {
		os.WriteFile(localPath, []byte("done"), 0o644)
		return c.finish()
	}
	return c.hold(ctx)
}

func TestCancellingAJobStopsItsTransfer(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	m := NewManager(&ctxClient{}, func() *tea.Program { return p }, 5)

	ids, rows := m.Enqueue([]Job{{File: model.FileInfo{Name: "report.pdf"}, Direction: Upload}})
	id, started := ids[0], rows[0]
	waitFor(t, msgs, isRunning)

	if !m.Cancel(id) {
		t.Fatal("Cancel did not find the running job")
	}

	cancelled, ok := waitFor(t, msgs, endsRow).(shared.TransferCancelledMsg)
	if !ok {
		t.Fatal("the cancelled transfer was reported as an error")
	}
	if cancelled.ID != started.ID {
		t.Errorf("cancelled row %d, want the started row %d", cancelled.ID, started.ID)
	}
	waitForIdle(t, m)
}

func TestCancellingOneJobLeavesTheOthersRunning(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	c := &ctxClient{release: make(chan struct{})}
	m := NewManager(c, func() *tea.Program { return p }, 5)

	ids := enqueue(m, []Job{
		{File: model.FileInfo{Name: "first.bin"}, Direction: Upload},
		{File: model.FileInfo{Name: "second.bin"}, Direction: Upload},
	})
	waitFor(t, msgs, isRunning)
	waitFor(t, msgs, isRunning)

	m.Cancel(ids[0])
	waitFor(t, msgs, isCancelled)

	// The second job only finishes as Done if the cancel did not reach it.
	close(c.release)
	waitFor(t, msgs, isDone)
	waitForIdle(t, m)
}

// partialClient leaves a half-written file behind and then holds, as a
// transfer cut mid-way does, and records what it is asked to delete.
type partialClient struct {
	ctxClient
	written chan struct{}
	dmu     sync.Mutex
	deleted []string
}

func (c *partialClient) Download(ctx context.Context, remotePath, localPath string, _ func(int64)) error {
	os.WriteFile(localPath, []byte("half"), 0o644)
	close(c.written)
	<-ctx.Done()
	return ctx.Err()
}

func (c *partialClient) Delete(p string, _ bool) error {
	c.dmu.Lock()
	defer c.dmu.Unlock()
	c.deleted = append(c.deleted, p)
	return nil
}

func TestACancelledDownloadLeavesNoPartialFile(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	c := &partialClient{written: make(chan struct{})}
	m := NewManager(c, func() *tea.Program { return p }, 5)
	local := t.TempDir()

	id := enqueue(m, []Job{{
		File:       model.FileInfo{Name: "big.iso"},
		LocalPath:  local,
		RemotePath: "/pub",
		Direction:  Download,
	}})[0]
	select {
	case <-c.written:
	case <-time.After(5 * time.Second):
		t.Fatal("the transfer never wrote its partial file")
	}

	m.Cancel(id)
	waitFor(t, msgs, isCancelled)

	gone(t, filepath.Join(local, ".big.iso.part"))
	gone(t, filepath.Join(local, "big.iso"))
}

func TestACancelledUploadDeletesTheRemotePartial(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	c := &partialClient{}
	m := NewManager(c, func() *tea.Program { return p }, 5)

	id := enqueue(m, []Job{{
		File:       model.FileInfo{Name: "big.iso"},
		LocalPath:  t.TempDir(),
		RemotePath: "/incoming",
		Direction:  Upload,
	}})[0]
	waitFor(t, msgs, isRunning)

	m.Cancel(id)
	waitFor(t, msgs, isCancelled)

	c.dmu.Lock()
	defer c.dmu.Unlock()
	if len(c.deleted) != 1 || c.deleted[0] != "/incoming/.big.iso.part" {
		t.Errorf("deleted %v, want [/incoming/.big.iso.part]", c.deleted)
	}
}

func isLog(text string) func(tea.Msg) bool {
	return func(msg tea.Msg) bool {
		l, ok := msg.(shared.LogMsg)
		return ok && l.Message == text
	}
}

func isLogWithPrefix(prefix string) func(tea.Msg) bool {
	return func(msg tea.Msg) bool {
		l, ok := msg.(shared.LogMsg)
		return ok && strings.HasPrefix(l.Message, prefix)
	}
}

// collectUntil returns every message up to and including the first that
// matches. A transfer's goroutine sends in order, so a message it sends last
// arrives after everything it sent before.
func collectUntil(t *testing.T, msgs <-chan tea.Msg, match func(tea.Msg) bool) []tea.Msg {
	t.Helper()
	var got []tea.Msg
	timeout := time.After(5 * time.Second)
	for {
		select {
		case msg := <-msgs:
			got = append(got, msg)
			if match(msg) {
				return got
			}
		case <-timeout:
			t.Fatal("the message never arrived")
		}
	}
}

func count(msgs []tea.Msg, match func(tea.Msg) bool) int {
	n := 0
	for _, msg := range msgs {
		if match(msg) {
			n++
		}
	}
	return n
}

func TestCancellingADirectoryStopsItsRemainingFiles(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	c := &ctxClient{dirClient: dirClient{tree: map[string][]model.FileInfo{
		"/pub/photos": {{Name: "a.jpg"}, {Name: "b.jpg"}, {Name: "c.jpg"}},
	}}}
	m := NewManager(c, func() *tea.Program { return p }, 5)

	id := enqueue(m, []Job{{
		File:       model.FileInfo{Name: "photos", Type: model.FileTypeDir},
		LocalPath:  t.TempDir(),
		RemotePath: "/pub",
		Direction:  Download,
	}})[0]
	waitFor(t, msgs, isStart)
	m.Cancel(id)

	got := collectUntil(t, msgs, isLog("Cancelled: photos"))
	waitForIdle(t, m)

	if n := count(got, isStart); n != 0 {
		t.Errorf("%d more file(s) started after the cancellation", n)
	}
	if n := count(got, isLogWithPrefix("Cancelled transfer:")); n != 1 {
		t.Errorf("%d files were visited after the cancellation, want only the one in flight", n)
	}
	if asked := c.asked(); len(asked) != 1 || asked[0] != "a.jpg" {
		t.Errorf("client was asked for %v, want [a.jpg]", asked)
	}
}

// Cancelling between two files leaves no transfer to fail, so the walk itself
// has to notice. The first file's transfer cancels the job as it finishes.
func TestCancellingBetweenFilesStopsTheDirectory(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	ids := make(chan int64, 1)
	local := t.TempDir()
	c := &ctxClient{
		pass: map[string]bool{"a.jpg": true},
		dirClient: dirClient{tree: map[string][]model.FileInfo{
			"/pub/photos": {{Name: "a.jpg"}, {Name: "b.jpg"}, {Name: "c.jpg"}},
		}},
	}
	m := NewManager(c, func() *tea.Program { return p }, 5)
	c.afterPass = func() { m.Cancel(<-ids) }

	ids <- enqueue(m, []Job{{
		File:       model.FileInfo{Name: "photos", Type: model.FileTypeDir},
		LocalPath:  local,
		RemotePath: "/pub",
		Direction:  Download,
	}})[0]

	got := collectUntil(t, msgs, isLog("Cancelled: photos"))
	waitForIdle(t, m)

	if count(got, isDone) != 1 || count(got, isCancelled) != 0 {
		t.Errorf("want the first file done and nothing cancelled, got %d done and %d cancelled",
			count(got, isDone), count(got, isCancelled))
	}
	if n := count(got, isLogWithPrefix("Cancelled transfer:")); n != 0 {
		t.Errorf("%d file(s) were visited after the cancellation", n)
	}
	if asked := c.asked(); len(asked) != 1 || asked[0] != "a.jpg" {
		t.Errorf("client was asked for %v, want [a.jpg]", asked)
	}
	if _, err := os.Stat(filepath.Join(local, "photos", "a.jpg")); err != nil {
		t.Errorf("the file that finished before the cancellation is gone: %v", err)
	}
}

func TestCancellingBetweenFilesStopsAnUploadedDirectory(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	ids := make(chan int64, 1)
	local := t.TempDir()
	for _, name := range []string{"a.jpg", "b.jpg", "c.jpg"} {
		os.MkdirAll(filepath.Join(local, "photos"), 0o755)
		os.WriteFile(filepath.Join(local, "photos", name), []byte(name), 0o644)
	}
	c := &ctxClient{pass: map[string]bool{"a.jpg": true}}
	m := NewManager(c, func() *tea.Program { return p }, 5)
	c.afterPass = func() { m.Cancel(<-ids) }

	ids <- enqueue(m, []Job{{
		File:       model.FileInfo{Name: "photos", Type: model.FileTypeDir},
		LocalPath:  local,
		RemotePath: "/pub",
		Direction:  Upload,
	}})[0]

	got := collectUntil(t, msgs, isLog("Cancelled: photos"))
	waitForIdle(t, m)

	if count(got, isDone) != 1 || count(got, isLogWithPrefix("Cancelled transfer:")) != 0 {
		t.Errorf("want one file done and none visited afterwards, got %d done and %d visited",
			count(got, isDone), count(got, isLogWithPrefix("Cancelled transfer:")))
	}
	if asked := c.asked(); len(asked) != 1 || asked[0] != "a.jpg" {
		t.Errorf("client was asked for %v, want [a.jpg]", asked)
	}
}

// Cancelling between two files leaves no transfer to fail, so the walk itself
// has to notice.
func TestACancelledDirectoryWalkStartsNothing(t *testing.T) {
	p, _ := startRecordingProgram(t)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	local := t.TempDir()
	os.MkdirAll(filepath.Join(local, "photos"), 0o755)
	os.WriteFile(filepath.Join(local, "photos", "a.jpg"), []byte("a"), 0o644)
	c := &dirClient{tree: map[string][]model.FileInfo{"/pub/photos": {{Name: "a.jpg"}}}}
	m := NewManager(c, func() *tea.Program { return p }, 5)
	dir := Job{
		File:       model.FileInfo{Name: "photos", Type: model.FileTypeDir},
		LocalPath:  local,
		RemotePath: "/pub",
		ctx:        cancelled,
	}

	dir.Direction = Download
	m.runDirDownload(dir)
	dir.Direction = Upload
	m.runDir(dir)

	if len(c.downloaded) != 0 || len(c.uploaded) != 0 {
		t.Errorf("a cancelled directory transferred %v and %v", c.downloaded, c.uploaded)
	}
}

// Truncating the destination is the first thing a transfer does, so one that
// starts after its job was cancelled would destroy a same-named file for nothing.
func TestAJobCancelledBeforeItStartsTouchesNothing(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	c := &dirClient{}
	m := NewManager(c, func() *tea.Program { return p }, 5)

	m.run(Job{File: model.FileInfo{Name: "report.pdf"}, Direction: Upload, ctx: cancelled})
	m.run(Job{File: model.FileInfo{Name: "report.pdf"}, Direction: Download, ctx: cancelled})

	waitFor(t, msgs, isLog("Cancelled transfer: report.pdf"))
	if len(c.uploaded) != 0 || len(c.downloaded) != 0 {
		t.Errorf("a cancelled job still transferred %v and %v", c.uploaded, c.downloaded)
	}
}

func TestCancellingAJobThatIsGoneDoesNothing(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	m := NewManager(&ctxClient{pass: map[string]bool{"fast.bin": true}}, func() *tea.Program { return p }, 5)

	if m.Cancel(12345) {
		t.Error("Cancel reported a job that never existed")
	}

	id := enqueue(m, []Job{{File: model.FileInfo{Name: "fast.bin"}, Direction: Upload}})[0]
	collectUntil(t, msgs, isDone)
	waitForIdle(t, m)

	if m.Cancel(id) {
		t.Error("Cancel reported a job that had already finished")
	}
	select {
	case msg := <-msgs:
		t.Errorf("cancelling a job that is gone sent %T", msg)
	default:
	}
}

func TestCancellingTheSameJobTwiceCancelsItOnce(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	m := NewManager(&ctxClient{}, func() *tea.Program { return p }, 5)

	id := enqueue(m, []Job{{File: model.FileInfo{Name: "stuck.bin"}, Direction: Upload}})[0]
	waitFor(t, msgs, isRunning)

	first, second := m.Cancel(id), m.Cancel(id)
	if !first || second {
		t.Errorf("Cancel returned %v then %v, want true then false", first, second)
	}
	waitForIdle(t, m)
}

func TestGuardRunsTheTransfer(t *testing.T) {
	m := NewManager(nil, func() *tea.Program { return nil }, 5)

	var got string
	m.guard(Job{File: model.FileInfo{Name: "report.pdf"}}, func(j Job) {
		got = j.File.Name
	})

	if got != "report.pdf" {
		t.Errorf("guard ran the transfer with %q, want \"report.pdf\"", got)
	}
}

// The download-side mirror of the existing upload directory recursion (#35):
// recreate the tree locally, walk the remote listing instead of the local
// filesystem, and reach files at any depth.
func TestRunDirDownloadRecreatesTheTreeLocally(t *testing.T) {
	tmp := t.TempDir()

	stub := &dirClient{
		tree: map[string][]model.FileInfo{
			"/remote/photos": {
				{Name: "a.jpg", Type: model.FileTypeFile, Size: 10},
				{Name: "nested", Type: model.FileTypeDir},
			},
			"/remote/photos/nested": {
				{Name: "b.jpg", Type: model.FileTypeFile, Size: 5},
			},
		},
	}
	prog := startHeadlessProgram(t)
	m := NewManager(stub, func() *tea.Program { return prog }, 5)

	m.runDirDownload(Job{
		File:       model.FileInfo{Name: "photos", Type: model.FileTypeDir},
		LocalPath:  tmp,
		RemotePath: "/remote",
		Direction:  Download,
	})

	for _, dir := range []string{"photos", filepath.Join("photos", "nested")} {
		if _, err := os.Stat(filepath.Join(tmp, dir)); err != nil {
			t.Errorf("local directory %s was not created: %v", dir, err)
		}
	}

	want := []string{"/remote/photos/a.jpg", "/remote/photos/nested/b.jpg"}
	if len(stub.downloaded) != len(want) {
		t.Fatalf("downloaded %v, want %v", stub.downloaded, want)
	}
	for i, path := range want {
		if stub.downloaded[i] != path {
			t.Errorf("downloaded[%d] = %q, want %q", i, stub.downloaded[i], path)
		}
	}
}

// A failure on one entry (a nested directory, here) must not stop its
// siblings at the same level from still being processed.
func TestRunDirDownloadContinuesPastAFailedEntry(t *testing.T) {
	tmp := t.TempDir()

	stub := &dirClient{
		tree: map[string][]model.FileInfo{
			"/remote/photos": {
				{Name: "broken.jpg", Type: model.FileTypeFile},
				{Name: "ok.jpg", Type: model.FileTypeFile},
			},
		},
		fail: map[string]error{
			"/remote/photos/broken.jpg": errors.New("connection reset"),
		},
	}
	prog := startHeadlessProgram(t)
	m := NewManager(stub, func() *tea.Program { return prog }, 5)

	m.runDirDownload(Job{
		File:       model.FileInfo{Name: "photos", Type: model.FileTypeDir},
		LocalPath:  tmp,
		RemotePath: "/remote",
		Direction:  Download,
	})

	want := []string{"/remote/photos/broken.jpg", "/remote/photos/ok.jpg"}
	if len(stub.downloaded) != len(want) {
		t.Fatalf("downloaded %v, want %v -- a failed entry must not abandon its siblings", stub.downloaded, want)
	}
}

func TestRunDirUploadsDirectoryTree(t *testing.T) {
	tmp := t.TempDir()
	if err := os.Mkdir(filepath.Join(tmp, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "a.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "nested", "b.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	stub := &dirClient{tree: map[string][]model.FileInfo{}}
	prog := startHeadlessProgram(t)
	m := NewManager(stub, func() *tea.Program { return prog }, 5)

	m.runDir(Job{
		File:       model.FileInfo{Name: filepath.Base(tmp), Type: model.FileTypeDir},
		LocalPath:  filepath.Dir(tmp),
		RemotePath: "/remote",
		Direction:  Upload,
	})

	remoteRoot := path.Join("/remote", filepath.Base(tmp))
	wantMkdir := []string{remoteRoot, path.Join(remoteRoot, "nested")}
	if len(stub.mkdirCalls) != len(wantMkdir) {
		t.Fatalf("mkdirCalls = %v, want %v", stub.mkdirCalls, wantMkdir)
	}

	wantUploaded := []string{path.Join(remoteRoot, "a.jpg"), path.Join(remoteRoot, "nested", "b.jpg")}
	if len(stub.uploaded) != len(wantUploaded) {
		t.Fatalf("uploaded %v, want %v", stub.uploaded, wantUploaded)
	}
	for _, want := range wantUploaded {
		found := false
		for _, got := range stub.uploaded {
			if got == want {
				found = true
			}
		}
		if !found {
			t.Errorf("uploaded %v, missing %q", stub.uploaded, want)
		}
	}
}

// Regression test for the bug this fix addresses: re-uploading a directory
// that already exists remotely must merge into it, the same overwrite
// semantics a single file upload already gets -- not abandon the whole
// subtree just because Mkdir refuses to recreate an existing directory.
func TestRunDirMergesIntoAnAlreadyExistingRemoteDirectory(t *testing.T) {
	tmp := t.TempDir()
	if err := os.Mkdir(filepath.Join(tmp, "photos"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "photos", "a.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	remoteRoot := "/remote/photos"
	stub := &dirClient{
		tree: map[string][]model.FileInfo{
			// "/remote" already lists "photos" as an existing directory --
			// what m.client.List("/remote") would return on a re-upload.
			"/remote": {{Name: "photos", Type: model.FileTypeDir}},
		},
		mkdirErr: map[string]error{
			remoteRoot: errors.New("550 Create directory operation failed"),
		},
	}
	prog := startHeadlessProgram(t)
	m := NewManager(stub, func() *tea.Program { return prog }, 5)

	m.runDir(Job{
		File:       model.FileInfo{Name: "photos", Type: model.FileTypeDir},
		LocalPath:  tmp,
		RemotePath: "/remote",
		Direction:  Upload,
	})

	want := path.Join(remoteRoot, "a.jpg")
	if len(stub.uploaded) != 1 || stub.uploaded[0] != want {
		t.Fatalf("uploaded %v, want [%q] -- Mkdir failing because the directory already exists must not abort the merge", stub.uploaded, want)
	}
}

// A Mkdir failure that ISN'T "already exists" (permission denied, disk
// full, connection dropped) must still abort instead of being silently
// treated as a pre-existing directory.
func TestRunDirAbortsOnARealMkdirError(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "a.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	remoteRoot := "/remote/photos"
	stub := &dirClient{
		tree: map[string][]model.FileInfo{"/remote": {}}, // "photos" is NOT listed
		mkdirErr: map[string]error{
			remoteRoot: errors.New("550 Permission denied"),
		},
	}
	prog := startHeadlessProgram(t)
	m := NewManager(stub, func() *tea.Program { return prog }, 5)

	m.runDir(Job{
		File:       model.FileInfo{Name: "photos", Type: model.FileTypeDir},
		LocalPath:  tmp,
		RemotePath: "/remote",
		Direction:  Upload,
	})

	if len(stub.uploaded) != 0 {
		t.Errorf("uploaded %v, want none -- a genuine Mkdir error must abort the transfer", stub.uploaded)
	}
}

// names lists a directory's entries, for checking that nothing else appeared.
func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestARemoteDirectoryCannotWriteOutsideTheDownloadDirectory(t *testing.T) {
	base := t.TempDir()
	dest := filepath.Join(base, "dl")
	os.Mkdir(dest, 0o755)

	hostile := []string{"..", "../..", "../../outside", "../escape.txt", "/tmp/absolute", "nested/deeper"}
	var entries []model.FileInfo
	for _, name := range hostile {
		typ := model.FileTypeDir
		if strings.HasSuffix(name, ".txt") || strings.HasPrefix(name, "/") {
			typ = model.FileTypeFile
		}
		entries = append(entries, model.FileInfo{Name: name, Type: typ})
	}
	entries = append(entries, model.FileInfo{Name: "ok.jpg", Type: model.FileTypeFile})
	stub := &dirClient{tree: map[string][]model.FileInfo{
		"/remote/photos": entries,
		"/outside":       {{Name: "inside.txt", Type: model.FileTypeFile}},
	}}
	prog, msgs := startRecordingProgram(t)
	m := NewManager(stub, func() *tea.Program { return prog }, 5)

	m.runDirDownload(Job{
		File:       model.FileInfo{Name: "photos", Type: model.FileTypeDir},
		LocalPath:  dest,
		RemotePath: "/remote",
		Direction:  Download,
	})

	if got := names(t, base); len(got) != 1 || got[0] != "dl" {
		t.Errorf("the download directory's parent holds %v, want only [dl]", got)
	}
	if got := names(t, dest); len(got) != 1 || got[0] != "photos" {
		t.Errorf("the download directory holds %v, want only [photos]", got)
	}
	if got := names(t, filepath.Join(dest, "photos")); len(got) != 0 {
		t.Errorf("the hostile entries created %v inside the downloaded directory", got)
	}
	if len(stub.downloaded) != 1 || stub.downloaded[0] != "/remote/photos/ok.jpg" {
		t.Errorf("downloaded %v, want only the well-named file", stub.downloaded)
	}

	logged := map[string]bool{}
	deadline := time.After(5 * time.Second)
	for len(logged) < len(hostile) {
		select {
		case msg := <-msgs:
			if l, ok := msg.(shared.LogMsg); ok && l.Level == shared.LogError {
				for _, name := range hostile {
					if strings.Contains(l.Message, fmt.Sprintf("%q", name)) {
						logged[name] = true
					}
				}
			}
		case <-deadline:
			t.Fatalf("only %v of the rejected names were logged", logged)
		}
	}
}

func TestARemoteFileNamedAsAPathIsNotDownloaded(t *testing.T) {
	stub := &dirClient{}
	prog := startHeadlessProgram(t)
	m := NewManager(stub, func() *tea.Program { return prog }, 5)

	for _, name := range []string{"../escape", "a/b", "..", "."} {
		m.run(Job{
			File:       model.FileInfo{Name: name, Type: model.FileTypeFile},
			LocalPath:  t.TempDir(),
			RemotePath: "/remote",
			Direction:  Download,
		})
	}

	if len(stub.downloaded) != 0 {
		t.Errorf("downloaded %v, want nothing", stub.downloaded)
	}
}

func TestOrdinaryRemoteNamesAreStillAccepted(t *testing.T) {
	for _, name := range []string{"report.pdf", "my file (1).txt", "résumé.pdf", ".hidden", "a..b", "...", "日本語"} {
		if !safeName(name) {
			t.Errorf("%q was rejected, but it is an ordinary file name", name)
		}
	}
	for _, name := range []string{"", ".", "..", "../x", "a/b", "/abs", "x/.."} {
		if safeName(name) {
			t.Errorf("%q was accepted", name)
		}
	}
}

// gateClient holds every transfer until release is closed or its context
// ends, and keeps the largest number in flight at once and the order in which
// it was asked for files.
type gateClient struct {
	dirClient
	release chan struct{}
	fail    map[string]error
	boom    map[string]bool

	mu        sync.Mutex
	inflight  int
	peak      int
	requested []string
}

func (c *gateClient) transfer(ctx context.Context, name string) error {
	c.mu.Lock()
	c.inflight++
	c.peak = max(c.peak, c.inflight)
	c.requested = append(c.requested, name)
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.inflight--
		c.mu.Unlock()
	}()

	if c.boom[name] {
		panic("the server hung up")
	}
	if err := c.fail[name]; err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.release:
		return nil
	}
}

func (c *gateClient) Upload(ctx context.Context, localPath, _ string, _ func(int64)) error {
	return c.transfer(ctx, filepath.Base(localPath))
}

func (c *gateClient) Download(ctx context.Context, remotePath, _ string, _ func(int64)) error {
	return c.transfer(ctx, path.Base(remotePath))
}

func (c *gateClient) state() (inflight, peak int, requested []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.inflight, c.peak, append([]string(nil), c.requested...)
}

func until(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("the condition never held")
		}
		time.Sleep(time.Millisecond)
	}
}

// enqueue drops the rows Enqueue returns: tests that need them call Enqueue.
func enqueue(m *Manager, jobs []Job) []int64 {
	ids, _ := m.Enqueue(jobs)
	return ids
}

func uploads(names ...string) []Job {
	jobs := make([]Job, len(names))
	for i, n := range names {
		jobs[i] = Job{File: model.FileInfo{Name: n}, Direction: Upload}
	}
	return jobs
}

func TestOnlyTheLimitRunsAtOnce(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	c := &gateClient{release: make(chan struct{})}
	m := NewManager(c, func() *tea.Program { return p }, 2)

	enqueue(m, uploads("a", "b", "c", "d", "e"))
	until(t, func() bool { in, _, _ := c.state(); return in == 2 })
	time.Sleep(50 * time.Millisecond)
	if _, peak, _ := c.state(); peak != 2 {
		t.Fatalf("%d transfers at once, want 2", peak)
	}

	close(c.release)
	for range 5 {
		waitFor(t, msgs, isDone)
	}
	waitForIdle(t, m)
	if _, peak, _ := c.state(); peak != 2 {
		t.Fatalf("%d transfers at once, want 2", peak)
	}
}

func TestQueuedJobsStartInTheOrderTheyWereEnqueued(t *testing.T) {
	p, _ := startRecordingProgram(t)
	c := &gateClient{release: make(chan struct{})}
	close(c.release)
	m := NewManager(c, func() *tea.Program { return p }, 1)

	enqueue(m, uploads("a", "b", "c", "d"))
	waitForIdle(t, m)

	if _, _, got := c.state(); !slices.Equal(got, []string{"a", "b", "c", "d"}) {
		t.Fatalf("started in the order %v", got)
	}
}

func TestADirectoryTakesOneSlot(t *testing.T) {
	p, _ := startRecordingProgram(t)
	c := &gateClient{release: make(chan struct{})}
	c.tree = map[string][]model.FileInfo{"/r/d": {{Name: "x"}, {Name: "y"}, {Name: "z"}}}
	m := NewManager(c, func() *tea.Program { return p }, 1)

	enqueue(m, []Job{
		{File: model.FileInfo{Name: "d", Type: model.FileTypeDir}, RemotePath: "/r", LocalPath: t.TempDir(), Direction: Download},
		{File: model.FileInfo{Name: "last"}, RemotePath: "/r", LocalPath: t.TempDir(), Direction: Download},
	})
	until(t, func() bool { _, _, got := c.state(); return len(got) == 1 })
	time.Sleep(50 * time.Millisecond)
	if _, _, got := c.state(); len(got) != 1 {
		t.Fatalf("a second transfer started while the directory held the slot: %v", got)
	}

	close(c.release)
	waitForIdle(t, m)
	if _, _, got := c.state(); !slices.Equal(got, []string{"x", "y", "z", "last"}) {
		t.Fatalf("started in the order %v", got)
	}
}

func TestActiveCountsQueuedJobs(t *testing.T) {
	p, _ := startRecordingProgram(t)
	c := &gateClient{release: make(chan struct{})}
	m := NewManager(c, func() *tea.Program { return p }, 1)

	enqueue(m, uploads("a", "b", "c"))
	if n := m.Active(); n != 3 {
		t.Fatalf("Active() = %d, want 3", n)
	}
	close(c.release)
	waitForIdle(t, m)
}

func TestAPanickingJobFreesItsSlot(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	c := &gateClient{release: make(chan struct{}), boom: map[string]bool{"a": true}}
	close(c.release)
	m := NewManager(c, func() *tea.Program { return p }, 1)

	enqueue(m, uploads("a", "b"))
	waitFor(t, msgs, isDone)
	waitForIdle(t, m)
}

func TestAFailingJobFreesItsSlot(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	c := &gateClient{release: make(chan struct{}), fail: map[string]error{"a": errors.New("refused")}}
	close(c.release)
	m := NewManager(c, func() *tea.Program { return p }, 1)

	enqueue(m, uploads("a", "b"))
	waitFor(t, msgs, isDone)
	waitForIdle(t, m)
}

func TestALimitBelowOneRunsOneAtATime(t *testing.T) {
	if n := NewManager(nil, func() *tea.Program { return nil }, 0).Limit(); n != 1 {
		t.Fatalf("Limit() = %d, want 1", n)
	}
}

func TestAQueuedFileJobHasARowBeforeItStarts(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	c := &gateClient{release: make(chan struct{})}
	m := NewManager(c, func() *tea.Program { return p }, 1)

	_, rows := m.Enqueue(uploads("a", "b"))
	if len(rows) != 2 {
		t.Fatalf("%d rows for two file jobs", len(rows))
	}
	for _, r := range rows {
		if r.Status != shared.StatusQueued {
			t.Errorf("%s starts as status %v, want queued", r.Filename, r.Status)
		}
	}

	waitFor(t, msgs, func(msg tea.Msg) bool {
		pr, ok := msg.(shared.TransferProgressMsg)
		return ok && pr.ID == rows[0].ID
	})
	close(c.release)
	waitForIdle(t, m)
}

func TestAQueuedJobKeepsItsRowWhenItStarts(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	c := &gateClient{release: make(chan struct{})}
	close(c.release)
	m := NewManager(c, func() *tea.Program { return p }, 1)

	_, rows := m.Enqueue(uploads("a", "b"))
	queued := map[int64]bool{rows[0].ID: true, rows[1].ID: true}
	dones := 0
	got := collectUntil(t, msgs, func(msg tea.Msg) bool {
		if isDone(msg) {
			dones++
		}
		return dones == 2
	})

	if n := count(got, isStart); n != 0 {
		t.Errorf("%d second rows were started, want none", n)
	}
	for _, msg := range got {
		if d, ok := msg.(shared.TransferDoneMsg); ok && !queued[d.ID] {
			t.Errorf("row %d finished but was never queued", d.ID)
		}
	}
}

func TestARowIsNotLeftQueuedWhenItsJobIsCancelledBeforeItStarts(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	m := NewManager(&gateClient{}, func() *tea.Program { return p }, 1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	m.run(Job{File: model.FileInfo{Name: "a"}, Direction: Upload, ctx: ctx, row: 77})

	c := waitFor(t, msgs, isCancelled).(shared.TransferCancelledMsg)
	if c.ID != 77 {
		t.Fatalf("cancelled row %d, want 77", c.ID)
	}
}

func TestAnUnsafeDownloadNameGetsNoRow(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	m := NewManager(&gateClient{}, func() *tea.Program { return p }, 1)

	_, rows := m.Enqueue([]Job{{File: model.FileInfo{Name: "../x"}, LocalPath: t.TempDir(), RemotePath: "/", Direction: Download}})
	if len(rows) != 0 {
		t.Fatalf("%d rows for a name that is never transferred", len(rows))
	}

	waitFor(t, msgs, isLogWithPrefix("Skipping"))
	waitForIdle(t, m)
}

func TestCancellingAQueuedJobNeverStartsIt(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	c := &gateClient{release: make(chan struct{})}
	m := NewManager(c, func() *tea.Program { return p }, 1)

	ids, rows := m.Enqueue(uploads("a", "b"))
	second := rows[1]
	waitFor(t, msgs, isRunning)

	if !m.Cancel(ids[1]) {
		t.Fatal("Cancel did not find the queued job")
	}
	got, ok := waitFor(t, msgs, isCancelled).(shared.TransferCancelledMsg)
	if !ok || got.ID != second.ID {
		t.Fatalf("cancelled row %d, want the queued row %d", got.ID, second.ID)
	}
	if n := m.Active(); n != 1 {
		t.Errorf("Active() = %d, want 1", n)
	}

	close(c.release)
	waitFor(t, msgs, isDone)
	waitForIdle(t, m)
	if _, _, asked := c.state(); !slices.Equal(asked, []string{"a"}) {
		t.Errorf("the client was asked for %v, want only a", asked)
	}
}

func TestCancellingAQueuedDirectoryLogsItsName(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	c := &gateClient{release: make(chan struct{})}
	c.tree = map[string][]model.FileInfo{"/r/d": {{Name: "x"}, {Name: "y"}}}
	m := NewManager(c, func() *tea.Program { return p }, 1)

	ids := enqueue(m, []Job{
		{File: model.FileInfo{Name: "a"}, Direction: Upload},
		{File: model.FileInfo{Name: "d", Type: model.FileTypeDir}, RemotePath: "/r", LocalPath: t.TempDir(), Direction: Download},
	})
	waitFor(t, msgs, isRunning)

	if !m.Cancel(ids[1]) {
		t.Fatal("Cancel did not find the queued directory")
	}
	waitFor(t, msgs, isLog("Cancelled: d"))

	close(c.release)
	waitForIdle(t, m)
	if _, _, asked := c.state(); !slices.Equal(asked, []string{"a"}) {
		t.Errorf("the client was asked for %v, want only a", asked)
	}
}

func TestACancelledQueuedJobDoesNotHoldBackTheNext(t *testing.T) {
	p, msgs := startRecordingProgram(t)
	c := &gateClient{release: make(chan struct{})}
	m := NewManager(c, func() *tea.Program { return p }, 1)

	ids := enqueue(m, uploads("a", "b", "c"))
	waitFor(t, msgs, isRunning)
	m.Cancel(ids[1])

	close(c.release)
	waitForIdle(t, m)
	if _, _, asked := c.state(); !slices.Equal(asked, []string{"a", "c"}) {
		t.Errorf("the client was asked for %v, want a then c", asked)
	}
}

// enqueuer calls Enqueue and Cancel from Update, as the application does.
type enqueuer struct {
	m      *Manager
	jobs   []Job
	cancel int64
	done   chan struct{}
}

type kickoff struct{}
type cancelQueued struct{}

func (enqueuer) Init() tea.Cmd { return nil }
func (e enqueuer) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case kickoff:
		ids, _ := e.m.Enqueue(e.jobs)
		e.cancel = ids[len(ids)-1]
		return e, nil
	case cancelQueued:
		e.m.Cancel(e.cancel)
	case shared.TransferCancelledMsg:
		close(e.done)
	}
	return e, nil
}
func (enqueuer) View() tea.View { return tea.NewView("") }

// Program.Send waits for the event loop, and Update runs on that loop, so
// anything Enqueue or Cancel sent from the caller's goroutine would hang it.
func TestEnqueueAndCancelDoNotWaitForTheLoopThatCallsThem(t *testing.T) {
	c := &gateClient{release: make(chan struct{})}
	var p *tea.Program
	m := NewManager(c, func() *tea.Program { return p }, 1)
	e := &enqueuer{m: m, jobs: uploads("a", "b"), done: make(chan struct{})}
	p = tea.NewProgram(e,
		tea.WithInput(strings.NewReader("")),
		tea.WithOutput(io.Discard),
		tea.WithoutRenderer(),
		tea.WithoutSignalHandler(),
		tea.WithoutSignals(),
	)
	go p.Run()
	// Kill, not Quit: if the loop is stuck, Quit would wait for it too.
	t.Cleanup(func() { p.Kill() })

	p.Send(kickoff{})
	until(t, func() bool { in, _, _ := c.state(); return in == 1 })
	p.Send(cancelQueued{})

	select {
	case <-e.done:
	case <-time.After(3 * time.Second):
		t.Fatal("the event loop is stuck: Enqueue or Cancel sent from Update and waited")
	}
	close(c.release)
	waitForIdle(t, m)
}

func jobNames(jobs []ActiveJob) []string {
	names := make([]string, len(jobs))
	for i, j := range jobs {
		names[i] = j.Name
	}
	return names
}

func TestJobsListsEnqueuedJobsInOrder(t *testing.T) {
	p, _ := startRecordingProgram(t)
	c := &gateClient{release: make(chan struct{})}
	m := NewManager(c, func() *tea.Program { return p }, 5)

	ids := enqueue(m, []Job{
		{File: model.FileInfo{Name: "a"}, Direction: Upload},
		{File: model.FileInfo{Name: "d", Type: model.FileTypeDir}, RemotePath: "/r", LocalPath: t.TempDir(), Direction: Download},
		{File: model.FileInfo{Name: "b"}, Direction: Upload},
	})
	t.Cleanup(func() { close(c.release); waitForIdle(t, m) })

	got := m.Jobs()
	if !slices.Equal(jobNames(got), []string{"a", "d", "b"}) {
		t.Fatalf("Jobs() = %v, want a, d, b", jobNames(got))
	}
	for i, j := range got {
		if j.ID != ids[i] {
			t.Errorf("job %q has ID %d, want %d", j.Name, j.ID, ids[i])
		}
	}
	if !got[1].Dir || got[1].Direction != Download || got[0].Dir || got[0].Direction != Upload {
		t.Errorf("kinds and directions = %+v", got)
	}
}

func TestJobsMarksTheJobsBeyondTheLimitAsQueued(t *testing.T) {
	p, _ := startRecordingProgram(t)
	c := &gateClient{release: make(chan struct{})}
	m := NewManager(c, func() *tea.Program { return p }, 1)

	enqueue(m, uploads("a", "b", "c"))
	t.Cleanup(func() { close(c.release); waitForIdle(t, m) })

	var queued []bool
	for _, j := range m.Jobs() {
		queued = append(queued, j.Queued)
	}
	if !slices.Equal(queued, []bool{false, true, true}) {
		t.Fatalf("queued = %v, want only the jobs past the limit", queued)
	}
}

func TestAJobLeavesTheListWhenItFinishes(t *testing.T) {
	p, _ := startRecordingProgram(t)
	c := &gateClient{release: make(chan struct{})}
	close(c.release)
	m := NewManager(c, func() *tea.Program { return p }, 5)

	enqueue(m, uploads("a", "b"))
	waitForIdle(t, m)

	if got := m.Jobs(); len(got) != 0 {
		t.Fatalf("Jobs() = %v after every job finished", jobNames(got))
	}
}

func TestACancelledJobLeavesTheList(t *testing.T) {
	p, _ := startRecordingProgram(t)
	c := &gateClient{release: make(chan struct{})}
	m := NewManager(c, func() *tea.Program { return p }, 1)

	ids := enqueue(m, uploads("running", "waiting", "kept"))
	t.Cleanup(func() { close(c.release); waitForIdle(t, m) })
	m.Cancel(ids[0])
	m.Cancel(ids[1])

	if got := jobNames(m.Jobs()); !slices.Equal(got, []string{"kept"}) {
		t.Fatalf("Jobs() = %v, want only kept", got)
	}
}

// runProgram starts p and stops it when the test ends. Quit does nothing until
// Run has started, so it is repeated until Run returns; a single Quit raced the
// start and left Wait blocked forever.
func runProgram(t *testing.T, p *tea.Program) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		p.Run()
		close(done)
	}()
	t.Cleanup(func() {
		for {
			p.Quit()
			select {
			case <-done:
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	})
}
