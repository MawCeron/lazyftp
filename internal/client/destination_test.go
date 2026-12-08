package client

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MawCeron/lazyftp/internal/model"
)

func TestUploadWritesToTheNamedRemoteFile(t *testing.T) {
	src := filepath.Join(t.TempDir(), "report.pdf")
	os.WriteFile(src, []byte("payload"), 0o644)

	f := startFakeFTP(t)
	if err := connectFakeFTP(t, f).Upload(context.Background(), src, "/report.pdf.1", func(int64) {}); err != nil {
		t.Fatalf("FTP upload: %v", err)
	}
	if !slices.Contains(f.sent(), "STOR /report.pdf.1") {
		t.Errorf("FTP stored under another name: %q", f.sent())
	}

	s := startServer(t)
	c, _ := s.connect(t, nil)
	if err := c.Upload(context.Background(), src, "/report.pdf.1", func(int64) {}); err != nil {
		t.Fatalf("SFTP upload: %v", err)
	}
	entries, _ := c.List("/")
	if !slices.ContainsFunc(entries, func(e model.FileInfo) bool { return e.Name == "report.pdf.1" }) {
		t.Errorf("SFTP listing after the upload: %+v", entries)
	}
}

func TestDownloadWritesToTheNamedLocalFile(t *testing.T) {
	out := t.TempDir()

	f := startFakeFTP(t)
	if err := connectFakeFTP(t, f).Download(context.Background(), "/report.pdf", filepath.Join(out, "ftp.1"), func(int64) {}); err != nil {
		t.Fatalf("FTP download: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "ftp.1")); err != nil {
		t.Errorf("FTP download did not write ftp.1: %v", err)
	}

	s := startServer(t)
	c, _ := s.connect(t, nil)
	src := filepath.Join(t.TempDir(), "report.pdf")
	os.WriteFile(src, []byte("payload"), 0o644)
	if err := c.Upload(context.Background(), src, "/report.pdf", func(int64) {}); err != nil {
		t.Fatalf("seeding the file to download: %v", err)
	}
	if err := c.Download(context.Background(), "/report.pdf", filepath.Join(out, "sftp.1"), func(int64) {}); err != nil {
		t.Fatalf("SFTP download: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(out, "sftp.1")); string(got) != "payload" {
		t.Errorf("SFTP download wrote %q to sftp.1", got)
	}
}
