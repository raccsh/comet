// comet is a minimal journal app for an old laptop: a TUI menu to create,
// read, and back up plain-text entries, plus a small status bar.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/raccsh/comet/internal/backup"
	"github.com/raccsh/comet/internal/config"
	"github.com/raccsh/comet/internal/journal"
	"github.com/raccsh/comet/internal/tui"
)

const usage = `comet - a tiny journal for one dedicated laptop

usage:
  comet [-c PATH | --config PATH]    start the TUI menu
  comet new                          create a new entry now (opens editor)
  comet list                         print entries (headless)
  comet backup                       write a timestamped tar of all entries
  comet config-check                 validate config and print it
  comet -g, --generate [PATH]        generate a config (asks questions), then
                                     exit; PATH is optional and defaults to
                                     the usual config location
  comet -v, --version                print version and exit
  comet help                         this text

config (YAML): data_path, backup_path, editor, pager, network_config,
file_extension, filename_format, bar.enabled, bar.items, bar.refresh,
bar.items_align, menu.horizontal_align, menu.vertical_align
`

func main() {
	defPath := defaultConfigPath()
	flags := flag.NewFlagSet("comet", flag.ExitOnError)
	cfgFlag := flags.String("config", "", "path to YAML config (default "+defPath+")")
	cfgShort := flags.String("c", "", "shorthand for --config")
	genFlag := flags.Bool("generate", false, "generate a config, then exit (optional PATH argument)")
	genShort := flags.Bool("g", false, "shorthand for --generate")
	verFlag := flags.Bool("version", false, "print version and exit")
	verShort := flags.Bool("v", false, "shorthand for --version")
	_ = flags.Parse(os.Args[1:])

	args := flags.Args()
	cmd := "menu"
	if len(args) > 0 {
		cmd = args[0]
	}

	cfgPath := *cfgFlag
	if cfgPath == "" {
		cfgPath = *cfgShort
	}
	if cfgPath == "" {
		cfgPath = defPath
	}

	if *verFlag || *verShort || cmd == "version" {
		fmt.Println("comet " + tui.Version)
		return
	}

	if *genFlag || *genShort {
		target := defPath
		if len(args) > 0 {
			switch args[0] {
			case "help", "new", "list", "backup", "menu", "config-check", "version":
				fmt.Fprintf(os.Stderr, "comet -g generates a config file; pass a PATH for a custom location\n\n%s", usage)
				os.Exit(1)
			}
			target = expandHome(args[0])
		}
		if err := generateConfig(target, os.Stdin, os.Stdout); err != nil {
			die(err)
		}
		return
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		if cmd == "help" {
			fmt.Print(usage)
			return
		}
		if errors.Is(err, fs.ErrNotExist) {
			notFound(cfgPath)
		}
		die(err)
	}

	switch cmd {
	case "help", "-h", "--help":
		fmt.Print(usage)

	case "config-check":
		fmt.Print(cfg.String())
		fmt.Println("config ok")

	case "new", "list", "backup", "menu":
		// Editor policy: config value first, $EDITOR as fallback, fail
		// fast if neither resolves to a usable program.
		editor := cfg.Editor
		if editor == "" {
			editor = os.Getenv("EDITOR")
		}
		if editor == "" || !journal.EditorExists(editor) {
			die(fmt.Errorf("no usable editor: set editor in the config or $EDITOR (config %q, $EDITOR %q)", cfg.Editor, os.Getenv("EDITOR")))
		}
		cfg.Editor = editor
		run(cmd, cfg)

	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", cmd, usage)
		os.Exit(1)
	}
}

func run(cmd string, cfg config.Config) {
	store, err := journal.New(cfg)
	if err != nil {
		die(err)
	}

	switch cmd {
	case "new":
		sess, err := store.PrepareNew(now())
		if err != nil {
			die(err)
		}
		if err := spawnEditor(cfg, sess.Path); err != nil {
			die(err)
		}

	case "list":
		entries, err := store.ListWithWords()
		if err != nil {
			die(err)
		}
		for _, e := range entries {
			fmt.Printf("%s  %5d words  %s\n", e.Timestamp.Format("2006-01-02 15:04"), e.Words, filepath.Base(e.Path))
		}

	case "backup":
		path, err := backup.Create(cfg, now())
		if err != nil {
			die(err)
		}
		fmt.Println("backup written:", path)

	case "menu":
		p := tea.NewProgram(tui.New(cfg, store), tea.WithAltScreen())
		if _, err := p.Run(); err != nil {
			die(err)
		}
	}
}

func die(err error) {
	fmt.Fprintln(os.Stderr, "comet:", err)
	os.Exit(1)
}

// red returns the string wrapped in ANSI red when output is a terminal,
// plain otherwise (pipes and bare ttys without TERM get clean text).
func red(s string) string {
	if os.Getenv("TERM") == "" || !isTTY(os.Stdout) {
		return s
	}
	return "\x1b[31m" + s + "\x1b[0m"
}

// isTTY reports whether the file is a character device (a terminal).
func isTTY(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// notFound prints the friendly missing-config message and exits.
func notFound(path string) {
	fmt.Fprintln(os.Stderr, red("config file is not found, looking in: "+path+" (comet --help; or comet -g to create one)"))
	os.Exit(1)
}

// defaultConfigPath is ~/.config/comet/config.yaml.
func defaultConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "config.yaml"
	}
	return filepath.Join(home, ".config", "comet", "config.yaml")
}

// spawnEditor runs the configured editor attached to stdin/stdout for the
// headless `new` subcommand.
func spawnEditor(cfg config.Config, path string) error {
	c := exec.Command(cfg.Editor, path)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}

func now() time.Time { return time.Now() }
