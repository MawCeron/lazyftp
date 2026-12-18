package transfer

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/MawCeron/lazyftp/internal/model"
)

func TestDoneLineNamesDirectionSizeAndTime(t *testing.T) {
	if got, want := doneLine(Upload, "report.pdf", 47396659, 3200*time.Millisecond), "Uploaded report.pdf: 45.2 MB in 3.2s"; got != want {
		t.Errorf("doneLine = %q, want %q", got, want)
	}
	if got, want := doneLine(Download, "a.jpg", 0, 400*time.Millisecond), "Downloaded a.jpg: 0 B in 0.4s"; got != want {
		t.Errorf("doneLine = %q, want %q", got, want)
	}
}

func TestACompletedTransferLogsItsDirectionSizeAndTime(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "big.bin"), make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	p, msgs := startRecordingProgram(t)
	m := NewManager(&dirClient{}, func() *tea.Program { return p }, 5)

	m.Enqueue([]Job{{File: model.FileInfo{Name: "big.bin", Size: 2048}, LocalPath: dir, RemotePath: "/", Direction: Upload}})
	got := collectUntil(t, msgs, isDone)

	if n := count(got, isLogWithPrefix("Uploaded big.bin: 2.0 KB in ")); n != 1 {
		t.Errorf("%d completion lines, want 1", n)
	}
	if n := count(got, isLogWithPrefix("Complete transfer")); n != 0 {
		t.Errorf("the old completion line is still sent")
	}
}
