// Package config loads, validates, and provides defaults for the
// comet YAML configuration.
package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Bar configures the sticky menu bar.
type Bar struct {
	Enabled    bool     `yaml:"enabled"`
	Items      []string `yaml:"items"`
	Refresh    string   `yaml:"refresh"`
	ItemsAlign string   `yaml:"items_align"` // left | center | right
}

// Menu configures where the menu block sits on screen.
type Menu struct {
	HorizontalAlign string `yaml:"horizontal_align"` // left | center | right
	VerticalAlign   string `yaml:"vertical_align"`   // top | center | bottom
}

// Config is the full application configuration.
type Config struct {
	DataPath       string `yaml:"data_path"`
	BackupPath     string `yaml:"backup_path"`
	Editor         string `yaml:"editor"`
	Pager          string `yaml:"pager"`
	NetworkConfig  string `yaml:"network_config"`
	FileExtension  string `yaml:"file_extension"`
	FilenameFormat string `yaml:"filename_format"`
	Bar            Bar    `yaml:"bar"`
	Menu           Menu   `yaml:"menu"`
}

// Default returns the built-in default configuration.
func Default() Config {
	return Config{
		DataPath:       "",
		BackupPath:     "",
		Editor:         "",
		Pager:          "",
		NetworkConfig:  "", // empty = hidden from the menu
		FileExtension:  "txt",
		FilenameFormat: "2006-01-02_1504",
		Bar: Bar{
			Enabled:    true,
			Items:      []string{"battery", "wifi", "time", "sysusage"},
			Refresh:    "2s",
			ItemsAlign: "left",
		},
		Menu: Menu{
			HorizontalAlign: "center",
			VerticalAlign:   "center",
		},
	}
}

// Load reads the YAML file at path, applies it over defaults, and validates
// the result. An empty path means "defaults only" (used before flags resolve).
// Unknown keys are rejected: a typo like "filename_fromat" must fail loudly
// instead of silently naming entries with the default format.
func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, cfg.Validate()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read config: %w", err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("parse config %s: %w", path, err)
	}
	return cfg, cfg.Validate()
}

// Validate enforces the data-safety invariants. It returns an error
// describing the first problem found.
func (c Config) Validate() error {
	if strings.TrimSpace(c.DataPath) == "" {
		return fmt.Errorf("config: data_path must not be empty")
	}
	if strings.TrimSpace(c.BackupPath) == "" {
		return fmt.Errorf("config: backup_path must not be empty")
	}
	// Editor may be empty: the app falls back to $EDITOR at startup
	// (main.go resolves and verifies it before any editor is spawned).

	absData, err := filepath.Abs(c.DataPath)
	if err != nil {
		return fmt.Errorf("config: data_path: %w", err)
	}
	absBackup, err := filepath.Abs(c.BackupPath)
	if err != nil {
		return fmt.Errorf("config: backup_path: %w", err)
	}
	if absData == absBackup {
		return fmt.Errorf("config: data_path and backup_path must differ (got %q for both)", absData)
	}

	// Filename format safety: the rendered name must be a single, non-empty,
	// non-hidden path segment.
	if err := validateFilenameFormat(c.FilenameFormat); err != nil {
		return err
	}

	if c.FileExtension != "" && strings.ContainsAny(c.FileExtension, `/\`) {
		return fmt.Errorf("config: file_extension must not contain path separators")
	}

	if c.Bar.Refresh != "" {
		if _, err := time.ParseDuration(c.Bar.Refresh); err != nil {
			return fmt.Errorf("config: bar.refresh %q: %w", c.Bar.Refresh, err)
		}
	}
	switch c.Bar.ItemsAlign {
	case "", "left", "center", "right":
	default:
		return fmt.Errorf("config: bar.items_align must be left, center or right (got %q)", c.Bar.ItemsAlign)
	}
	switch c.Menu.HorizontalAlign {
	case "", "left", "center", "right":
	default:
		return fmt.Errorf("config: menu.horizontal_align must be left, center or right (got %q)", c.Menu.HorizontalAlign)
	}
	switch c.Menu.VerticalAlign {
	case "", "top", "center", "bottom":
	default:
		return fmt.Errorf("config: menu.vertical_align must be top, center or bottom (got %q)", c.Menu.VerticalAlign)
	}
	for _, item := range c.Bar.Items {
		switch item {
		case "battery", "wifi", "time", "sysusage", "up", "sessiontime":
		default:
			return fmt.Errorf("config: unknown bar item %q (want battery, wifi, time, sysusage, up or sessiontime)", item)
		}
	}
	return nil
}

// validateFilenameFormat rejects formats that could escape the data directory
// or produce unusable names. Rules:
//   - must render to a non-empty string
//   - must not contain path separators or ".."
//   - must not start with "." (hidden file)
//   - must not contain NUL
func validateFilenameFormat(format string) error {
	if format == "" {
		return fmt.Errorf("config: filename_format must not be empty")
	}
	if strings.ContainsAny(format, `/\`) {
		return fmt.Errorf("config: filename_format must not contain path separators")
	}
	if strings.Contains(format, "..") {
		return fmt.Errorf("config: filename_format must not contain \"..\"")
	}
	if strings.ContainsRune(format, 0) {
		return fmt.Errorf("config: filename_format must not contain NUL")
	}
	rendered := time.Now().Format(format)
	rendered = strings.TrimSpace(rendered)
	if rendered == "" {
		return fmt.Errorf("config: filename_format %q renders to an empty name", format)
	}
	if strings.HasPrefix(rendered, ".") {
		return fmt.Errorf("config: filename_format %q renders to a hidden file name", format)
	}
	return nil
}

// EntryExt returns ".txt"-style extension with a leading dot, or "" when the
// user configured no extension.
func (c Config) EntryExt() string {
	if c.FileExtension == "" {
		return ""
	}
	if strings.HasPrefix(c.FileExtension, ".") {
		return c.FileExtension
	}
	return "." + c.FileExtension
}

// RenderFilename renders the configured filename format at time t.
func (c Config) RenderFilename(t time.Time) string {
	return t.Format(c.FilenameFormat)
}

// String renders the config for the config-check subcommand.
func (c Config) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "data_path:       %s\n", c.DataPath)
	fmt.Fprintf(&b, "backup_path:     %s\n", c.BackupPath)
	if c.Editor == "" {
		fmt.Fprintf(&b, "editor:          (fallback: $EDITOR)\n")
	} else {
		fmt.Fprintf(&b, "editor:          %s\n", c.Editor)
	}
	if c.Pager == "" {
		fmt.Fprintf(&b, "pager:           (fallback: $PAGER -> less -> cat)\n")
	} else {
		fmt.Fprintf(&b, "pager:           %s\n", c.Pager)
	}
	if c.NetworkConfig == "" {
		fmt.Fprintf(&b, "network_config:  (empty - no network menu entry)\n")
	} else {
		fmt.Fprintf(&b, "network_config:  %s\n", c.NetworkConfig)
	}
	fmt.Fprintf(&b, "file_extension:  %q\n", c.FileExtension)
	fmt.Fprintf(&b, "filename_format: %q\n", c.FilenameFormat)
	fmt.Fprintf(&b, "bar.enabled:     %v\n", c.Bar.Enabled)
	fmt.Fprintf(&b, "bar.items:       %v\n", c.Bar.Items)
	fmt.Fprintf(&b, "bar.refresh:     %s\n", c.Bar.Refresh)
	if c.Bar.ItemsAlign == "" {
		fmt.Fprintf(&b, "bar.items_align: left\n")
	} else {
		fmt.Fprintf(&b, "bar.items_align: %s\n", c.Bar.ItemsAlign)
	}
	menuH := c.Menu.HorizontalAlign
	if menuH == "" {
		menuH = "center"
	}
	fmt.Fprintf(&b, "menu.horizontal_align: %s\n", menuH)
	menuV := c.Menu.VerticalAlign
	if menuV == "" {
		menuV = "center"
	}
	fmt.Fprintf(&b, "menu.vertical_align:   %s\n", menuV)
	return b.String()
}
