package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/raccsh/comet/internal/config"
)

func TestGenerateDefaultsOnEOF(t *testing.T) {
	// nested dir: also covers parent-directory creation
	target := filepath.Join(t.TempDir(), "comet", "config.yaml")
	var out strings.Builder
	if err := generateConfig(target, strings.NewReader(""), &out); err != nil {
		t.Fatalf("generateConfig: %v", err)
	}
	cfg, err := config.Load(target)
	if err != nil {
		t.Fatalf("generated config does not load: %v", err)
	}
	if cfg.DataPath == "" || cfg.Editor == "" || cfg.FilenameFormat == "" {
		t.Fatalf("required fields empty in generated config: %+v", cfg)
	}
	if cfg.FileExtension != "txt" || !cfg.Bar.Enabled {
		t.Fatalf("defaults not applied: %+v", cfg)
	}
	if !strings.Contains(out.String(), "config written") {
		t.Fatal("missing success message")
	}
}

func TestGenerateRefusesOverwrite(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "config.yaml")
	original := "data_path: /keep/me\nbackup_path: /keep/bk\neditor: vi\n"
	if err := os.WriteFile(target, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	err := generateConfig(target, strings.NewReader(""), &strings.Builder{})
	if err == nil {
		t.Fatal("expected refusal for existing config")
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != original {
		t.Fatalf("existing config was modified:\n%s", got)
	}
}

func TestGenerateCustomAnswers(t *testing.T) {
	target := filepath.Join(t.TempDir(), "c.yaml")
	in := strings.NewReader(
		"/tmp/mydata\n" + // data_path
			"/tmp/mybk\n" + // backup_path
			"vim\n" + // editor
			"\n" + // pager (default empty)
			"\n" + // network_config (default empty)
			"md\n" + // file_extension
			"2006-01-02\n" + // filename_format
			"\n" + // bar.enabled (default y)
			"battery, time\n" + // bar.items
			"1m\n" + // bar.refresh
			"center\n" + // bar.items_align
			"left\n" + // menu.horizontal_align
			"top\n") // menu.vertical_align
	if err := generateConfig(target, in, &strings.Builder{}); err != nil {
		t.Fatalf("generateConfig: %v", err)
	}
	cfg, err := config.Load(target)
	if err != nil {
		t.Fatalf("generated config does not load: %v", err)
	}
	if cfg.DataPath != "/tmp/mydata" || cfg.BackupPath != "/tmp/mybk" || cfg.Editor != "vim" {
		t.Fatalf("paths/editor wrong: %+v", cfg)
	}
	if cfg.FileExtension != "md" || cfg.FilenameFormat != "2006-01-02" {
		t.Fatalf("entry options wrong: %+v", cfg)
	}
	if len(cfg.Bar.Items) != 2 || cfg.Bar.Items[0] != "battery" || cfg.Bar.Refresh != "1m" || cfg.Bar.ItemsAlign != "center" {
		t.Fatalf("bar options wrong: %+v", cfg.Bar)
	}
	if cfg.Menu.HorizontalAlign != "left" || cfg.Menu.VerticalAlign != "top" {
		t.Fatalf("menu options wrong: %+v", cfg.Menu)
	}
}

func TestGenerateReasksOnBadInput(t *testing.T) {
	target := filepath.Join(t.TempDir(), "c.yaml")
	// a bad bar item, then a good default answer; everything else defaults
	in := strings.NewReader("\n\n\n\n\n\n\n\nbattery,lasers\n\n\n\n\n")
	var out strings.Builder
	if err := generateConfig(target, in, &out); err != nil {
		t.Fatalf("generateConfig: %v", err)
	}
	if !strings.Contains(out.String(), `unknown bar item "lasers"`) {
		t.Fatal("expected a re-ask after the bad bar item")
	}
}

func TestGenerateEqualPathsRejected(t *testing.T) {
	target := filepath.Join(t.TempDir(), "c.yaml")
	// same path for data and backup must be rejected and re-asked
	in := strings.NewReader("/same\n/same\n/other\nnano\n\n\n\n\n\n\n\n\n")
	var out strings.Builder
	if err := generateConfig(target, in, &out); err != nil {
		t.Fatalf("generateConfig: %v", err)
	}
	if !strings.Contains(out.String(), "must differ") {
		t.Fatal("expected equal-path rejection")
	}
}
