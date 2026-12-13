// Package journal creates, lists, and reads journal entry files.
//
// Data-safety invariants enforced here:
//   - no function in this package ever deletes a file
//   - entry creation never overwrites an existing file (collision suffix -2, -3, ...)
//   - the app itself only ever creates new entry files; editing an existing
//     entry happens in the user's editor, never through app-side rewriting
//   - every write path is checked to stay inside DataPath
package journal

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/bubbletea"

	"github.com/raccsh/comet/internal/config"
)

// Entry is one journal entry file.
type Entry struct {
	Path      string
	Name      string    // without extension
	Timestamp time.Time // parsed from the name when possible
	Size      int64
	Words     int
}

// Store is a journal data directory.
type Store struct {
	cfg config.Config
}

// New returns a Store for the configured data path. It ensures the data
// directory exists (creating it if needed - creation only, never deletion).
func New(cfg config.Config) (*Store, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cfg.DataPath, 0o700); err != nil {
		return nil, fmt.Errorf("create data path: %w", err)
	}
	return &Store{cfg: cfg}, nil
}

// entryPath joins dataPath and name and verifies the result stays inside the
// data directory. This is the belt-and-braces traversal check performed
// before every file operation.
func (s *Store) entryPath(name string) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("invalid entry name %q", name)
	}
	absData, err := filepath.Abs(s.cfg.DataPath)
	if err != nil {
		return "", err
	}
	full := filepath.Join(absData, name)
	if !strings.HasPrefix(full, absData+string(filepath.Separator)) {
		return "", fmt.Errorf("entry path %q escapes data path", full)
	}
	return full, nil
}

// uniqueName returns a name (with extension) that does not collide with an
// existing file, appending -2, -3, ... as needed. It never overwrites.
func (s *Store) uniqueName(rendered string) string {
	ext := s.cfg.EntryExt()
	name := rendered + ext
	for i := 2; ; i++ {
		path, err := s.entryPath(name)
		if err != nil {
			// Should be impossible post-validation; refuse to guess.
			return rendered + fmt.Sprintf("-%d", i) + ext
		}
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return name
		}
		name = fmt.Sprintf("%s-%d", rendered, i) + ext
	}
}

// NewEntryPath returns the path for a brand-new entry created at time t.
func (s *Store) NewEntryPath(t time.Time) (string, error) {
	name := s.uniqueName(s.cfg.RenderFilename(t))
	path, err := s.entryPath(name)
	if err != nil {
		return "", err
	}
	return path, nil
}

// TodaysEntries returns all entries created today (calendar day), oldest
// first, so the newest of them is last. Used to offer "continue today's
// entry".
func (s *Store) TodaysEntries(now time.Time) ([]Entry, error) {
	list, err := s.List()
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, e := range list {
		if sameDay(e.Timestamp, now) {
			out = append(out, e)
		}
	}
	return out, nil
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// List returns all entries, oldest first. It globs every regular file that
// does not look like a temp file, regardless of extension, so mixed-format
// histories stay readable. Word counts are NOT filled in (that would read
// every file on every call); use ListWithWords when they are needed.
func (s *Store) List() ([]Entry, error) {
	entries := []Entry{}
	files, err := os.ReadDir(s.cfg.DataPath)
	if err != nil {
		return nil, fmt.Errorf("read data path: %w", err)
	}
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		name := f.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "comet-tmp-") {
			continue
		}
		info, err := f.Info()
		if err != nil {
			continue
		}
		base := strings.TrimSuffix(name, s.cfg.EntryExt())
		e := Entry{
			Path: filepath.Join(s.cfg.DataPath, name),
			Name: base,
			Size: info.Size(),
		}
		if ts, ok := parseRendered(s.cfg.FilenameFormat, base); ok {
			e.Timestamp = ts
		} else {
			e.Timestamp = info.ModTime() // unparseable name: fall back
		}
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Timestamp.Before(entries[j].Timestamp) })
	return entries, nil
}

// ListWithWords is List plus a word count for every entry. It reads every
// entry file, so it is only for callers that actually display the counts
// (the list screen and `comet list`).
func (s *Store) ListWithWords() ([]Entry, error) {
	entries, err := s.List()
	if err != nil {
		return nil, err
	}
	for i := range entries {
		entries[i].Words = countWords(entries[i].Path)
	}
	return entries, nil
}

// parseRendered tries to parse a rendered filename back into a time using the
// configured format. On mismatch it reports false and the caller falls back
// to the file's modification time.
func parseRendered(format, name string) (time.Time, bool) {
	// No length pre-check on purpose: formats with variable-width fields
	// (e.g. "2006-1-2") render to different lengths on different days,
	// and time.ParseInLocation rejects mismatches by itself.
	t, err := time.ParseInLocation(format, name, time.Local)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func countWords(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	n := 0
	inWord := false
	for _, r := range string(data) {
		if unicode.IsSpace(r) {
			inWord = false
		} else if !inWord {
			inWord = true
			n++
		}
	}
	return n
}

// EditSession describes an editor invocation for the TUI to execute.
type EditSession struct {
	Path string // the entry file to open
	New  bool   // true when this file was just created by us
}

// PrepareNew returns an editor session for a new entry at time t: a fresh
// unique path is created as an empty file and handed to the editor. The
// empty file is created with O_EXCL so we can never clobber anything.
func (s *Store) PrepareNew(t time.Time) (EditSession, error) {
	path, err := s.NewEntryPath(t)
	if err != nil {
		return EditSession{}, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return EditSession{}, fmt.Errorf("create entry: %w", err)
	}
	f.Close()
	return EditSession{Path: path, New: true}, nil
}

// PrepareContinue returns an editor session for an existing entry.
func (s *Store) PrepareContinue(e Entry) (EditSession, error) {
	path, err := s.entryPath(filepath.Base(e.Path))
	if err != nil {
		return EditSession{}, err
	}
	return EditSession{Path: path, New: false}, nil
}

// Read returns the contents of an entry. Read-only by construction.
func (s *Store) Read(e Entry) ([]byte, error) {
	path, err := s.entryPath(filepath.Base(e.Path))
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// EditorDoneMsg is sent when the external editor or pager exits and the TUI
// resumes.
type EditorDoneMsg struct{ Err error }

// EditCmd returns a tea.Cmd that suspends the TUI, runs the editor on the
// entry, and resumes when it exits. The editor was resolved at startup
// (config value, else $EDITOR) and stored back into cfg.
func (s *Store) EditCmd(sess EditSession) tea.Cmd {
	editor := s.cfg.Editor
	path := sess.Path
	c := tea.ExecProcess(exec.Command(editor, path), func(err error) tea.Msg {
		return EditorDoneMsg{Err: err}
	})
	return c
}

// EditorExists reports whether the editor is an executable found on PATH
// or an absolute path. Called at startup on the already-resolved editor
// (config value, else $EDITOR): fail fast before any editor is spawned.
func EditorExists(editor string) bool {
	if filepath.IsAbs(editor) {
		fi, err := os.Stat(editor)
		return err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0
	}
	_, err := exec.LookPath(editor)
	return err == nil
}

// ReadCmd returns a tea.Cmd that suspends the TUI and shows the entry in
// the pager. Silent fallback chain: config -> $PAGER -> less -> cat. The
// path is re-verified against the data directory like every file operation.
func (s *Store) ReadCmd(e Entry) (tea.Cmd, error) {
	path, err := s.entryPath(filepath.Base(e.Path))
	if err != nil {
		return nil, err
	}
	pager := s.resolvePager()
	return tea.ExecProcess(exec.Command(pager, path), func(err error) tea.Msg {
		return EditorDoneMsg{Err: err}
	}), nil
}

func (s *Store) resolvePager() string {
	if s.cfg.Pager != "" {
		return s.cfg.Pager
	}
	if p := os.Getenv("PAGER"); p != "" {
		return p
	}
	if _, err := exec.LookPath("less"); err == nil {
		return "less"
	}
	return "cat"
}

// Writer is used by tests to feed entry content without an editor.
func (s *Store) WriteEntry(name string, r io.Reader) error {
	path, err := s.entryPath(name)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, r)
	return err
}
