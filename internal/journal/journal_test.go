package journal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/raccsh/comet/internal/config"
)

func testCfg(t *testing.T, format, ext string) config.Config {
	t.Helper()
	dir := t.TempDir()
	return config.Config{
		DataPath:       filepath.Join(dir, "data"),
		BackupPath:     filepath.Join(dir, "backups"),
		Editor:         "true", // harmless no-op editor for tests
		FileExtension:  ext,
		FilenameFormat: format,
	}
}

func TestPrepareNewNeverOverwrites(t *testing.T) {
	cfg := testCfg(t, "2006-01-02_1504", "txt")
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ts := time.Date(2026, 12, 13, 14, 23, 0, 0, time.Local)

	// Two entries created at the "same" formatted moment must not collide.
	p1, err := s.PrepareNew(ts)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := s.PrepareNew(ts)
	if err != nil {
		t.Fatal(err)
	}
	if p1.Path == p2.Path {
		t.Fatalf("collision: %s == %s (overwrote an entry!)", p1.Path, p2.Path)
	}
	// -2 suffix expected on second
	if want := "-2.txt"; !strings.HasSuffix(p2.Path, want) {
		t.Fatalf("second entry = %s, want suffix %s", p2.Path, want)
	}
	// First file still exists and is untouched.
	if _, err := os.Stat(p1.Path); err != nil {
		t.Fatalf("original entry vanished: %v", err)
	}
}

func TestEntryPathRejectsTraversal(t *testing.T) {
	cfg := testCfg(t, "2006-01-02_1504", "txt")
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../evil.txt", "a/b.txt", "..", "."} {
		if _, err := s.entryPath(name); err == nil {
			t.Fatalf("entryPath(%q) accepted traversal", name)
		}
	}
}

func TestTodaysEntries(t *testing.T) {
	cfg := testCfg(t, "2006-01-02_1504", "")
	s, _ := New(cfg)
	now := time.Date(2026, 12, 13, 15, 0, 0, 0, time.Local)
	if err := s.WriteEntry("2026-12-13_1423", strings.NewReader("hello world")); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteEntry("2026-12-12_0900", strings.NewReader("yesterday")); err != nil {
		t.Fatal(err)
	}
	got, err := s.TodaysEntries(now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("TodaysEntries = %d entries, want 1", len(got))
	}
	if filepath.Base(got[0].Path) != "2026-12-13_1423" {
		t.Fatalf("wrong entry: %s", got[0].Path)
	}
}

func TestNoExtensionConfig(t *testing.T) {
	cfg := testCfg(t, "2006-01-02", "")
	if cfg.EntryExt() != "" {
		t.Fatal("empty extension must stay empty")
	}
	s, _ := New(cfg)
	p, err := s.PrepareNew(time.Date(2026, 12, 13, 10, 0, 0, 0, time.Local))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(p.Path) != "" {
		t.Fatalf("want no extension, got %s", p.Path)
	}
}

func TestListIncludesMixedExtensions(t *testing.T) {
	cfg := testCfg(t, "2006-01-02_1504", "txt")
	s, _ := New(cfg)
	// Legacy entries with different extensions must still be listed.
	if err := s.WriteEntry("2020-01-01_0000.md", strings.NewReader("old md")); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteEntry("2021-01-01_0000", strings.NewReader("old none")); err != nil {
		t.Fatal(err)
	}
	got, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("List = %d, want 2", len(got))
	}
}

// The menu calls List on every keypress, so it must not read entry
// contents; word counts are reserved for ListWithWords.
func TestListIsCheapWordsStayZero(t *testing.T) {
	cfg := testCfg(t, "2006-01-02_1504", "txt")
	s, _ := New(cfg)
	if err := s.WriteEntry("2026-12-13_1423", strings.NewReader("one two three four")); err != nil {
		t.Fatal(err)
	}
	got, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Words != 0 {
		t.Fatalf("List filled in Words (%d): menu would read every file per keypress", got[0].Words)
	}
	wide, err := s.ListWithWords()
	if err != nil {
		t.Fatal(err)
	}
	if wide[0].Words != 4 {
		t.Fatalf("ListWithWords = %d words, want 4", wide[0].Words)
	}
}

// A broken data directory must look like an error, not like an empty
// journal (which would invite the user to start writing elsewhere).
func TestListSurfacesErrors(t *testing.T) {
	cfg := testCfg(t, "2006-01-02_1504", "txt")
	s, _ := New(cfg)
	// Test-only teardown: the app itself never deletes, this test does.
	if err := os.Remove(cfg.DataPath); err != nil {
		t.Fatal(err)
	}
	if _, err := s.List(); err == nil {
		t.Fatal("List ignored a read failure and reported an empty journal")
	}
}
