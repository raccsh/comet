// Interactive config generation for `comet -g`. Asks one question per
// config option, accepts Enter for the default, and writes a brand-new
// YAML file. Safety rule: the target is created exclusively; an existing
// config is never read, modified, or overwritten.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/raccsh/comet/internal/config"
	"github.com/raccsh/comet/internal/tui"
)

// generateConfig walks the user through every option and writes the result
// to target. in and out are injectable so tests can drive the dialogue.
func generateConfig(target string, in io.Reader, out io.Writer) error {
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("refusing to overwrite existing config: %s (move or delete it first)", target)
	}

	r := bufio.NewReader(in)
	eof := false

	// readLine returns the next line (trimmed) and whether input is alive.
	readLine := func() (string, bool) {
		line, err := r.ReadString('\n')
		if err != nil && line == "" {
			return "", false
		}
		return strings.TrimSpace(line), true
	}

	// ask prompts until an answer passes check (nil = anything goes).
	// Empty input takes def. Once input ends, defaults are used and a bad
	// default (which cannot happen: defaults are pre-validated) aborts.
	ask := func(prompt, def string, check func(string) error) (string, error) {
		for {
			if def != "" {
				fmt.Fprintf(out, "%s [%s]: ", prompt, def)
			} else {
				fmt.Fprintf(out, "%s: ", prompt)
			}
			ans, ok := readLine()
			if !ok {
				if !eof {
					eof = true
					fmt.Fprintln(out, "(input ended - filling the rest with defaults)")
				}
				ans = ""
			}
			if ans == "" {
				ans = def
			}
			if check == nil {
				return ans, nil
			}
			if err := check(ans); err != nil {
				fmt.Fprintf(out, "  %v\n", err)
				if !ok {
					return "", fmt.Errorf("%s: %w", prompt, err)
				}
				continue
			}
			return ans, nil
		}
	}

	required := func(s string) error {
		if s == "" {
			return errors.New("this field is required")
		}
		return nil
	}
	oneOf := func(options ...string) func(string) error {
		return func(s string) error {
			for _, o := range options {
				if s == o {
					return nil
				}
			}
			return fmt.Errorf("must be one of: %s", strings.Join(options, ", "))
		}
	}

	fmt.Fprintf(out, "comet %s - config generation\n", tui.Version)
	fmt.Fprintln(out, "press Enter to accept the [default]; Ctrl+C aborts")
	fmt.Fprintln(out)

	dataPath, err := ask(
		"data_path, where entries live (required, e.g. ~/journal)",
		"~/.local/share/comet/data", required)
	if err != nil {
		return err
	}
	backupPath, err := ask(
		"backup_path, where tar backups go (required, must differ from data_path)",
		"~/.local/share/comet/backup", func(s string) error {
			if err := required(s); err != nil {
				return err
			}
			if filepath.Clean(expandHome(s)) == filepath.Clean(expandHome(dataPath)) {
				return errors.New("backup_path must differ from data_path (backups must survive data_path disasters)")
			}
			return nil
		})
	if err != nil {
		return err
	}
	editor, err := ask(
		"editor, writes the entries (e.g. nano; empty = use $EDITOR at runtime)",
		"nano", required)
	if err != nil {
		return err
	}
	pager, err := ask(
		"pager for reading entries (optional; empty = $PAGER -> less -> cat)",
		"", nil)
	if err != nil {
		return err
	}
	networkConfig, err := ask(
		"network_config program for the menu (optional, e.g. nmtui; empty hides the menu entry)",
		"", nil)
	if err != nil {
		return err
	}
	fileExt, err := ask(
		"file_extension for new entries (blank = none, e.g. txt)",
		"txt", func(s string) error {
			if strings.ContainsAny(s, `/\`) {
				return errors.New("must not contain path separators")
			}
			return nil
		})
	if err != nil {
		return err
	}
	filenameFormat, err := ask(
		"filename_format: date pieces (2006=year, 01=month, 02=day, 15=hour, 04=minute), e.g. 2006-01-02_1504",
		"2006-01-02_1504", func(s string) error {
			if err := required(s); err != nil {
				return err
			}
			if strings.Contains(s, "/") || strings.Contains(s, "..") || strings.HasPrefix(s, ".") {
				return errors.New("must be a single plain name, no / or .. or leading dot")
			}
			return nil
		})
	if err != nil {
		return err
	}

	askYN := func(prompt string, def bool) bool {
		hint := "Y/n"
		if !def {
			hint = "y/N"
		}
		for {
			fmt.Fprintf(out, "%s [%s]: ", prompt, hint)
			ans, ok := readLine()
			if !ok {
				if !eof {
					eof = true
					fmt.Fprintln(out, "(input ended - filling the rest with defaults)")
				}
				return def
			}
			switch strings.ToLower(ans) {
			case "":
				return def
			case "y", "yes", "true", "1":
				return true
			case "n", "no", "false", "0":
				return false
			}
			fmt.Fprintln(out, "  answer y or n")
		}
	}
	barEnabled := askYN("bar.enabled - show the status bar?", true)

	barItems, err := ask(
		"bar.items, comma separated (battery, wifi, time, sysusage, up, sessiontime)",
		"battery,wifi,time,sysusage", func(s string) error {
			valid := map[string]bool{
				"battery": true, "wifi": true, "time": true, "sysusage": true,
				"up": true, "sessiontime": true,
			}
			for _, item := range strings.Split(s, ",") {
				item = strings.TrimSpace(item)
				if item == "" {
					continue
				}
				if !valid[item] {
					return fmt.Errorf("unknown bar item %q", item)
				}
			}
			return nil
		})
	if err != nil {
		return err
	}
	barRefresh, err := ask(
		"bar.refresh, a duration",
		"2s", func(s string) error {
			if _, err := time.ParseDuration(s); err != nil {
				return fmt.Errorf("not a duration: %w", err)
			}
			return nil
		})
	if err != nil {
		return err
	}
	barAlign, err := ask(
		"bar.items_align, where the items sit in the strip",
		"left", oneOf("left", "center", "right"))
	if err != nil {
		return err
	}
	menuH, err := ask(
		"menu.horizontal_align, where the menu block sits horizontally",
		"center", oneOf("left", "center", "right"))
	if err != nil {
		return err
	}
	menuV, err := ask(
		"menu.vertical_align, where the menu block sits vertically",
		"center", oneOf("top", "center", "bottom"))
	if err != nil {
		return err
	}

	// Assemble and run the same validation the app uses at startup.
	cfg := config.Default()
	cfg.DataPath = expandHome(dataPath)
	cfg.BackupPath = expandHome(backupPath)
	cfg.Editor = editor
	cfg.Pager = pager
	cfg.NetworkConfig = networkConfig
	cfg.FileExtension = fileExt
	cfg.FilenameFormat = filenameFormat
	cfg.Bar.Enabled = barEnabled
	cfg.Bar.Items = nil
	for _, item := range strings.Split(barItems, ",") {
		if item = strings.TrimSpace(item); item != "" {
			cfg.Bar.Items = append(cfg.Bar.Items, item)
		}
	}
	cfg.Bar.Refresh = barRefresh
	cfg.Bar.ItemsAlign = barAlign
	cfg.Menu.HorizontalAlign = menuH
	cfg.Menu.VerticalAlign = menuV
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("generated config does not validate: %w", err)
	}

	// Render. Hand-built so the file is commented, ordered, and ASCII.
	var b strings.Builder
	fmt.Fprintf(&b, "# comet %s configuration\n", tui.Version)
	fmt.Fprintf(&b, "# generated by `comet -g` on %s\n", time.Now().Format("2006-01-02 15:04"))
	fmt.Fprintf(&b, "# entries are plain text files inside data_path; backups are tars in backup_path\n\n")
	fmt.Fprintf(&b, "data_path: %s\n", yamlStr(cfg.DataPath))
	fmt.Fprintf(&b, "backup_path: %s\n", yamlStr(cfg.BackupPath))
	fmt.Fprintf(&b, "editor: %s\n", yamlStr(cfg.Editor))
	fmt.Fprintf(&b, "pager: %s\n", yamlStr(cfg.Pager))
	fmt.Fprintf(&b, "network_config: %s\n", yamlStr(cfg.NetworkConfig))
	fmt.Fprintf(&b, "file_extension: %s\n", yamlStr(cfg.FileExtension))
	fmt.Fprintf(&b, "filename_format: %s\n", yamlStr(cfg.FilenameFormat))
	fmt.Fprintf(&b, "\nbar:\n")
	fmt.Fprintf(&b, "  enabled: %v\n", cfg.Bar.Enabled)
	fmt.Fprintf(&b, "  items: [%s]\n", strings.Join(cfg.Bar.Items, ", "))
	fmt.Fprintf(&b, "  refresh: %s\n", yamlStr(cfg.Bar.Refresh))
	fmt.Fprintf(&b, "  items_align: %s\n", yamlStr(cfg.Bar.ItemsAlign))
	fmt.Fprintf(&b, "\nmenu:\n")
	fmt.Fprintf(&b, "  horizontal_align: %s\n", yamlStr(cfg.Menu.HorizontalAlign))
	fmt.Fprintf(&b, "  vertical_align: %s\n", yamlStr(cfg.Menu.VerticalAlign))

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	// O_EXCL: generation only ever creates; it never overwrites.
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("create config file: %w", err)
	}
	defer f.Close()
	if _, err := f.WriteString(b.String()); err != nil {
		return fmt.Errorf("write config file: %w", err)
	}

	fmt.Fprintf(out, "\nconfig written: %s\n", target)
	fmt.Fprintln(out, "comet picks this up automatically on the next start")
	return nil
}

// expandHome turns a leading ~ into the user's home directory, so the
// generated config holds a path that works no matter where comet is
// launched from.
func expandHome(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	if p == "~" {
		return home
	}
	return filepath.Join(home, p[2:])
}

// yamlStr renders s as a YAML scalar: bare when every character is safe
// and the value has no leading/trailing space, double-quoted otherwise.
func yamlStr(s string) string {
	if s == "" || s != strings.TrimSpace(s) {
		return strconv.Quote(s)
	}
	for _, r := range s {
		simple := r == '-' || r == '/' || r == '_' || r == '.' || r == '~' || r == ' ' ||
			(r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if !simple {
			return strconv.Quote(s)
		}
	}
	return s
}
