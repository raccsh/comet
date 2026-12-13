package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateRejectsSamePaths(t *testing.T) {
	c := Default()
	c.DataPath = "/tmp/j"
	c.BackupPath = "/tmp/j"
	c.Editor = "vi"
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "differ") {
		t.Fatalf("want same-path rejection, got %v", err)
	}
}

func TestValidateAllowsEmptyEditor(t *testing.T) {
	c := Default()
	c.DataPath = "/tmp/j"
	c.BackupPath = "/tmp/b"
	c.Editor = ""
	if err := c.Validate(); err != nil {
		t.Fatalf("empty editor must be allowed (runtime falls back to $EDITOR): %v", err)
	}
}

func TestValidateFilenameFormatTraversal(t *testing.T) {
	c := Default()
	c.DataPath, c.BackupPath, c.Editor = "/tmp/j", "/tmp/b", "vi"
	for _, bad := range []string{"2006/01/02", "../2006", ".2006-01-02"} {
		c.FilenameFormat = bad
		if err := c.Validate(); err == nil {
			t.Fatalf("format %q accepted", bad)
		}
	}
	c.FilenameFormat = "2006-01-02_1504"
	if err := c.Validate(); err != nil {
		t.Fatalf("valid format rejected: %v", err)
	}
}

func TestEntryExt(t *testing.T) {
	c := Default()
	c.FileExtension = ""
	if c.EntryExt() != "" {
		t.Fatal("blank extension must render blank")
	}
	c.FileExtension = "md"
	if c.EntryExt() != ".md" {
		t.Fatalf("got %q", c.EntryExt())
	}
	c.FileExtension = ".txt"
	if c.EntryExt() != ".txt" {
		t.Fatalf("got %q", c.EntryExt())
	}
}

func TestBarItemsValidated(t *testing.T) {
	c := Default()
	c.DataPath, c.BackupPath, c.Editor = "/tmp/j", "/tmp/b", "vi"
	c.Bar.Items = []string{"battery", "bogus"}
	if err := c.Validate(); err == nil {
		t.Fatal("unknown bar item accepted")
	}
}

func TestBarItemsUpAndSessionTimeValid(t *testing.T) {
	c := Default()
	c.DataPath, c.BackupPath, c.Editor = "/tmp/j", "/tmp/b", "vi"
	c.Bar.Items = []string{"up", "sessiontime"}
	if err := c.Validate(); err != nil {
		t.Fatalf("up/sessiontime rejected: %v", err)
	}
}

// A typo in the config (e.g. "filename_fromat") must fail loudly instead of
// silently falling back to the default and renaming future entries.
func TestLoadRejectsUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.yaml")
	body := "data_path: /tmp/j\nbackup_path: /tmp/b\neditor: vi\nfilename_fromat: \"2006-01-02\"\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(p)
	if err == nil {
		t.Fatal("unknown config key silently accepted")
	}
	if !strings.Contains(err.Error(), "filename_fromat") {
		t.Fatalf("error should name the bad key, got: %v", err)
	}
}

// Every documented key must still load cleanly under the strict decoder.
func TestLoadAcceptsAllKnownKeys(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.yaml")
	body := "data_path: /tmp/j\nbackup_path: /tmp/b\neditor: vi\npager: less\n" +
		"network_config: nmtui\nfile_extension: md\nfilename_format: \"2006-01-02\"\n" +
		"bar:\n  enabled: true\n  items: [battery, wifi, time, sysusage, up, sessiontime]\n" +
		"  refresh: 2s\n  items_align: center\n" +
		"menu:\n  horizontal_align: left\n  vertical_align: top\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err != nil {
		t.Fatalf("known keys rejected: %v", err)
	}
}
