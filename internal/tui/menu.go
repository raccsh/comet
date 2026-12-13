// Package tui implements the interactive Bubble Tea menu.
package tui

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/bubbletea"

	"github.com/raccsh/comet/internal/backup"
	"github.com/raccsh/comet/internal/bar"
	"github.com/raccsh/comet/internal/config"
	"github.com/raccsh/comet/internal/journal"
)

// Version is the app version. It is shown in the menu title and printed
// by `comet -v`, so a stale build is easy to spot.
const Version = "0.3.1"

// Raw ANSI styling. Raw escapes are deliberate: they have zero visible
// width by definition, so nothing between comet and the terminal can
// re-measure or re-pad a styled line and shift it relative to its
// neighbours (the root cause of a subtle menu misalignment).
const (
	ansiReset = "\x1b[0m"
	ansiTitle = "\x1b[1;38;5;12m"     // bold bright blue
	ansiOk    = "\x1b[1;38;5;10m"     // bold bright green
	ansiSel   = "\x1b[1;38;5;11m"     // bold bright yellow
	ansiHelp  = "\x1b[38;5;8m"        // gray
	ansiErr   = "\x1b[38;5;9m"        // bright red
	ansiBar   = "\x1b[38;5;7;48;5;8m" // light gray on dark gray
)

// plainLen returns the visible width of s, skipping ANSI escape
// sequences. comet's UI text is pure ASCII, so after stripping escapes
// the byte count equals the cell count exactly.
func plainLen(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			if i+1 < len(s) && s[i+1] == '[' {
				j := i + 2
				for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
					j++
				}
				if j < len(s) {
					j++ // consume the final byte
				}
				i = j
				continue
			}
			i += 2 // other escapes: ESC plus one byte
			continue
		}
		n++
		i++
	}
	return n
}

type screen int

const (
	screenMenu screen = iota
	screenList
)

type tickMsg time.Time

type model struct {
	cfg        config.Config
	store      *journal.Store
	bar        *bar.Bar

	width      int // terminal width from WindowSizeMsg; 0 until first resize
	height     int // terminal height from WindowSizeMsg; 0 until first resize

	screen     screen
	menuIndex  int
	listIndex  int
	entries    []journal.Entry
	backupPath string
	backupDone bool
	err        string
	quitting   bool
}

// New builds the TUI model. Caller has already validated the config and the
// editor's existence.
func New(cfg config.Config, store *journal.Store) model {
	m := model{
		cfg:    cfg,
		store:  store,
		screen: screenMenu,
	}
	if cfg.Bar.Enabled {
		m.bar = bar.New(cfg)
		m.bar.Tick()
	}
	return m
}

func (m model) barTick() tea.Cmd {
	if m.bar == nil {
		return nil
	}
	d, _ := time.ParseDuration(m.cfg.Bar.Refresh)
	if d <= 0 {
		d = 2 * time.Second
	}
	return tea.Tick(d, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m model) Init() tea.Cmd {
	return m.barTick()
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	case tickMsg:
		if m.bar != nil {
			m.bar.Tick()
		}
		return m, m.barTick()

	case journal.EditorDoneMsg:
		if msg.Err != nil {
			m.err = fmt.Sprintf("editor: %v", msg.Err)
		}
		m.refresh()
		return m, nil

	case backupDoneMsg:
		if msg.err != nil {
			m.err = fmt.Sprintf("backup: %v", msg.err)
		} else {
			m.backupDone, m.backupPath = true, msg.path
		}
		return m, nil
	}
	return m, nil
}

func (m model) handleKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.quitting {
		if k.Type == tea.KeyEnter || k.Type == tea.KeyCtrlC || k.Type == tea.KeyEsc {
			return m, tea.Quit
		}
		return m, nil
	}

	switch m.screen {
	case screenMenu:
		return m.menuKey(k)
	case screenList:
		return m.listKey(k)
	}
	return m, nil
}

func (m model) menuKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	items, err := m.menuItems()
	if err != nil {
		m.err = fmt.Sprintf("read data: %v", err)
		return m, nil
	}
	switch {
	case k.Type == tea.KeyUp || k.String() == "k":
		m.menuIndex = (m.menuIndex - 1 + len(items)) % len(items)
	case k.Type == tea.KeyDown || k.String() == "j":
		m.menuIndex = (m.menuIndex + 1) % len(items)
	case k.Type == tea.KeyEnter:
		return m.activate(items[m.menuIndex].id)
	case k.Type == tea.KeyCtrlC || k.String() == "q":
		m.quitting = true
		return m, tea.Quit
	}
	m.err = ""
	return m, nil
}

type menuItem struct {
	id   string
	text string
}

func (m model) menuItems() ([]menuItem, error) {
	today, err := m.store.TodaysEntries(time.Now())
	if err != nil {
		return nil, err
	}
	items := []menuItem{{"new", "New entry"}}
	if len(today) > 0 {
		items = append(items, menuItem{"continue", "Continue today's entry"})
	}
	items = append(items, menuItem{"read", "Read entry"})
	if m.cfg.NetworkConfig != "" {
		items = append(items, menuItem{"network", "Network settings"})
	}
	items = append(items,
		menuItem{"backup", "Backup all entries"},
		menuItem{"quit", "Quit"},
	)
	return items, nil
}

func (m model) activate(id string) (tea.Model, tea.Cmd) {
	switch id {
	case "new":
		sess, err := m.store.PrepareNew(time.Now())
		if err != nil {
			m.err = err.Error()
			return m, nil
		}
		return m, m.store.EditCmd(sess)
	case "continue":
		today, err := m.store.TodaysEntries(time.Now())
		if err != nil {
			m.err = fmt.Sprintf("read data: %v", err)
			return m, nil
		}
		if len(today) == 0 {
			m.err = "no entry from today"
			return m, nil
		}
		sess, err := m.store.PrepareContinue(today[len(today)-1])
		if err != nil {
			m.err = err.Error()
			return m, nil
		}
		return m, m.store.EditCmd(sess)
	case "read":
		entries, err := m.store.ListWithWords()
		if err != nil {
			m.err = fmt.Sprintf("read data: %v", err)
			return m, nil
		}
		m.entries = entries
		if len(m.entries) == 0 {
			m.err = "no entries yet"
			return m, nil
		}
		m.screen = screenList
		m.listIndex = len(m.entries) - 1 // newest
		return m, nil
	case "network":
		if m.cfg.NetworkConfig == "" {
			m.err = "network_config is not set"
			return m, nil
		}
		if _, err := exec.LookPath(m.cfg.NetworkConfig); err != nil {
			m.err = fmt.Sprintf("network_config %q not found on PATH", m.cfg.NetworkConfig)
			return m, nil
		}
		return m, m.runNetworkCmd()
	case "backup":
		return m, doBackup(m.cfg)
	case "quit":
		m.quitting = true
		return m, tea.Quit
	}
	return m, nil
}

// runNetworkCmd suspends the TUI and hands the terminal to the configured
// network configuration program (e.g. nmtui), then resumes.
func (m model) runNetworkCmd() tea.Cmd {
	prog := m.cfg.NetworkConfig
	c := tea.ExecProcess(exec.Command(prog), func(err error) tea.Msg {
		return journal.EditorDoneMsg{Err: err}
	})
	return c
}

type backupDoneMsg struct {
	path string
	err  error
}

func doBackup(cfg config.Config) tea.Cmd {
	return func() tea.Msg {
		path, err := backup.Create(cfg, time.Now())
		return backupDoneMsg{path: path, err: err}
	}
}

func (m model) listKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case k.Type == tea.KeyUp || k.String() == "k":
		if m.listIndex > 0 {
			m.listIndex--
		}
	case k.Type == tea.KeyDown || k.String() == "j":
		if m.listIndex < len(m.entries)-1 {
			m.listIndex++
		}
	case k.Type == tea.KeyHome || k.String() == "g":
		m.listIndex = 0
	case k.Type == tea.KeyEnd:
		m.listIndex = len(m.entries) - 1
	case k.Type == tea.KeyEnter:
		cmd, err := m.store.ReadCmd(m.entries[m.listIndex])
		if err != nil {
			m.err = err.Error()
			return m, nil
		}
		return m, cmd
	case k.Type == tea.KeyEsc:
		m.screen = screenMenu
		m.err = ""
	case k.Type == tea.KeyCtrlC || k.String() == "q":
		m.quitting = true
		return m, tea.Quit
	}
	return m, nil
}

func (m *model) refresh() {
	if m.screen == screenList {
		entries, err := m.store.ListWithWords()
		if err != nil {
			m.err = fmt.Sprintf("read data: %v", err)
			m.screen = screenMenu
			return
		}
		m.entries = entries
		if len(m.entries) == 0 {
			m.screen = screenMenu
		} else if m.listIndex >= len(m.entries) {
			m.listIndex = len(m.entries) - 1
		}
	}
}

func (m model) View() string {
	top := ""
	usedH := 0
	if m.bar != nil && m.width > 0 {
		top = m.barView()
		usedH = 1
	}

	if m.quitting {
		return top + "Bye. Your words are safe.\n"
	}

	var body strings.Builder
	switch m.screen {
	case screenMenu:
		body.WriteString(m.menuView())
	case screenList:
		body.WriteString(m.listView())
	}
	if m.backupDone && m.screen == screenMenu {
		body.WriteString("\n" + ansiOk + "backup written: "+m.backupPath + ansiReset)
	}
	if m.err != "" {
		body.WriteString("\n" + ansiErr + m.err + ansiReset)
	}

	// Without a known terminal size (first frame, dumb tty) fall back to
	// plain top-left output.
	if m.width == 0 || m.height == 0 {
		return top + body.String() + "\n"
	}

	// Normalise every body line to the block's width. Without this the
	// placement pads each line separately and shorter entries drift
	// sideways: the first menu entry is the shortest, so it looked
	// indented relative to the rest.
	lines := strings.Split(body.String(), "\n")
	blockW := 0
	for _, ln := range lines {
		if lw := plainLen(ln); lw > blockW {
			blockW = lw
		}
	}
	for i, ln := range lines {
		if pad := blockW - plainLen(ln); pad > 0 {
			lines[i] = ln + strings.Repeat(" ", pad)
		}
	}
	blockH := len(lines)

	// Place the whole block in the space below the bar. One row is kept
	// spare: the bar is painted to the exact terminal width, and a line
	// exactly as wide as the terminal makes some terminals emit an extra
	// pending-wrap row. A view that is exactly full would then scroll on
	// every paint and push the bar off the top.
	rest := m.height - usedH - 1
	if rest < 1 {
		rest = 1
	}
	if blockH > rest {
		// Tiny terminal: keep the bar and show whatever fits.
		lines = lines[:rest]
		blockH = rest
	}

	var padTop int
	switch m.cfg.Menu.VerticalAlign {
	case "top":
	case "bottom":
		padTop = rest - blockH
	default: // center
		padTop = (rest - blockH) / 2
	}
	if padTop < 0 {
		padTop = 0
	}
	padBottom := rest - blockH - padTop
	if padBottom < 0 {
		padBottom = 0
	}

	var padLeft int
	switch m.cfg.Menu.HorizontalAlign {
	case "right":
		padLeft = m.width - blockW
	case "center":
		padLeft = (m.width - blockW) / 2
	default: // left
	}
	if padLeft < 0 {
		padLeft = 0
	}

	var out strings.Builder
	out.WriteString(top)
	out.WriteString(strings.Repeat("\n", padTop))
	gutter := strings.Repeat(" ", padLeft)
	for _, ln := range lines {
		out.WriteString(gutter + ln + "\n")
	}
	out.WriteString(strings.Repeat("\n", padBottom))
	return out.String()
}

// barView renders the status strip padded to the full terminal width
// according to bar.items_align. Manual padding is deliberate: it guarantees
// the background runs edge to edge on every terminal.
func (m model) barView() string {
	s := " " + m.bar.String()
	pad := m.width - plainLen(s)
	if pad < 0 {
		pad = 0
	}
	switch m.cfg.Bar.ItemsAlign {
	case "center":
		s = strings.Repeat(" ", pad/2) + s + strings.Repeat(" ", pad-pad/2)
	case "right":
		s = strings.Repeat(" ", pad) + s
	default: // left
		s += strings.Repeat(" ", pad)
	}
	return ansiBar + s + ansiReset + "\n"
}

func (m model) menuView() string {
	var b strings.Builder
	b.WriteString(ansiTitle + "comet " + Version + ansiReset)
	b.WriteString(ansiHelp + "  - journal menu" + ansiReset + "\n\n")
	items, err := m.menuItems()
	if err != nil {
		b.WriteString(ansiErr + fmt.Sprintf("cannot read data: %v", err) + ansiReset + "\n")
		b.WriteString("\n" + ansiHelp + "q quit" + ansiReset)
		return b.String()
	}
	for i, it := range items {
		cursor, line := "  ", it.text
		if i == m.menuIndex {
			cursor, line = "> ", ansiSel+it.text+ansiReset
		}
		b.WriteString(cursor + line + "\n")
	}
	b.WriteString("\n" + ansiHelp + "up/dn select - enter open - q quit" + ansiReset)
	return b.String()
}

func (m model) listView() string {
	var b strings.Builder
	b.WriteString(ansiTitle + "Read entry" + ansiReset + ansiHelp + "  - enter to open in pager, esc back" + ansiReset + "\n\n")
	for i, e := range m.entries {
		cursor, label := "  ", fmt.Sprintf("%-24s %6d words", e.Timestamp.Format("2006-01-02 15:04"), e.Words)
		if i == m.listIndex {
			cursor, label = "> ", ansiSel+label+ansiReset
		}
		b.WriteString(cursor + label + "\n")
	}
	b.WriteString("\n" + ansiHelp + "up/dn select - g home - G end" + ansiReset)
	return b.String()
}
