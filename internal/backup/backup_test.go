package backup

import (
	"archive/tar"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/raccsh/comet/internal/config"
)

func testCfg(t *testing.T) config.Config {
	t.Helper()
	dir := t.TempDir()
	return config.Config{
		DataPath:       filepath.Join(dir, "data"),
		BackupPath:     filepath.Join(dir, "backups"),
		Editor:         "true",
		FileExtension:  "txt",
		FilenameFormat: "2006-01-02_1504",
	}
}

func TestBackupCreatesAndNeverOverwrites(t *testing.T) {
	cfg := testCfg(t)
	if err := os.MkdirAll(cfg.DataPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.DataPath, "2026-12-13_1423.txt"), []byte("dear diary"), 0o600); err != nil {
		t.Fatal(err)
	}

	p1, err := Create(cfg, time.Date(2026, 12, 13, 15, 0, 0, 0, time.Local))
	if err != nil {
		t.Fatal(err)
	}
	// Same timestamp twice: must not overwrite, must pick a new name.
	p2, err := Create(cfg, time.Date(2026, 12, 13, 15, 0, 0, 0, time.Local))
	if err != nil {
		t.Fatal(err)
	}
	if p1 == p2 {
		t.Fatalf("backup overwrote %s", p1)
	}

	// Verify content of the first archive.
	f, err := os.Open(p1)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tr := tar.NewReader(f)
	found := false
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if hdr.Name == "2026-12-13_1423.txt" {
			body, _ := io.ReadAll(tr)
			if string(body) != "dear diary" {
				t.Fatalf("archive content = %q", body)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("entry missing from archive")
	}

	// Data untouched.
	if _, err := os.Stat(filepath.Join(cfg.DataPath, "2026-12-13_1423.txt")); err != nil {
		t.Fatalf("backup deleted or moved data: %v", err)
	}
}

func TestBackupPathMustDifferFromDataPath(t *testing.T) {
	cfg := testCfg(t)
	cfg.BackupPath = cfg.DataPath
	if _, err := Create(cfg, time.Now()); err == nil {
		t.Fatal("Create accepted backup_path == data_path")
	}
	if !strings.Contains(errString(t, func() error { _, e := Create(cfg, time.Now()); return e }), "differ") {
		t.Fatal("unexpected error text")
	}
}

func errString(t *testing.T, f func() error) string {
	t.Helper()
	return f().Error()
}
