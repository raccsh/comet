// Package bar renders the configurable status bar: battery, wifi, time,
// system usage, uptime and session time. Every widget reads only /proc and
// /sys, and every widget is an interface so it can hide itself when its
// source file does not exist (e.g. battery and wifi inside Docker).
package bar

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/raccsh/comet/internal/config"
)

// Widget is one bar item.
type Widget interface {
	// Name is the config key, e.g. "battery".
	Name() string
	// Render returns the display string, or ("", false) to hide itself.
	Render() (string, bool)
}

// Bar is the assembled status bar.
type Bar struct {
	widgets []Widget
}

// New builds a Bar from the config. Unknown items are rejected by config
// validation, so unknown entries here are simply skipped defensively.
func New(cfg config.Config) *Bar {
	makers := map[string]func() Widget{
		"battery":     func() Widget { return &Battery{} },
		"wifi":        func() Widget { return &Wifi{} },
		"time":        func() Widget { t := &Clock{}; t.Render(); return t },
		"sysusage":    func() Widget { return &SysUsage{} },
		"up":          func() Widget { return &Up{} },
		"sessiontime": newSessionTime,
	}
	b := &Bar{}
	for _, item := range cfg.Bar.Items {
		if mk, ok := makers[item]; ok {
			b.widgets = append(b.widgets, mk())
		}
	}
	return b
}

// String renders the whole bar, skipping hidden widgets. Items are
// separated by generous padding so they read as distinct blocks.
func (b *Bar) String() string {
	parts := make([]string, 0, len(b.widgets))
	for _, w := range b.widgets {
		if s, ok := w.Render(); ok {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "   |   ")
}

// Tick refreshes stateful widgets (sysusage samples CPU deltas).
func (b *Bar) Tick() {
	for _, w := range b.widgets {
		if t, ok := w.(ticker); ok {
			t.tick()
		}
	}
}

type ticker interface{ tick() }

// --- battery ---

type Battery struct{}

func (Battery) Name() string { return "battery" }

func (Battery) Render() (string, bool) {
	matches, _ := filepath.Glob("/sys/class/power_supply/BAT*/capacity")
	sort.Strings(matches)
	readings := make([]string, 0, len(matches))
	for _, m := range matches {
		data, err := os.ReadFile(m)
		if err != nil {
			continue
		}
		pct := strings.TrimSpace(string(data))
		if _, err := strconv.Atoi(pct); err != nil {
			continue
		}
		status := ""
		dir := filepath.Dir(m)
		if sd, err := os.ReadFile(filepath.Join(dir, "status")); err == nil {
			status = strings.TrimSpace(string(sd))
			// Only charging / discharging get a symbol. "Full", "Not
			// charging" and anything unknown show no symbol at all.
			if status == "Charging" {
				status = "+"
			} else if status == "Discharging" {
				status = "-"
			} else {
				status = ""
			}
		}
		if status != "" {
			// space between the percentage and the indicator
			readings = append(readings, fmt.Sprintf("%s%% %s", pct, status))
		} else {
			readings = append(readings, fmt.Sprintf("%s%%", pct))
		}
	}
	if len(readings) == 0 {
		return "", false // no battery (e.g. docker, desktop)
	}
	return "battery " + strings.Join(readings, ","), true
}

// --- wifi ---

type Wifi struct{}

func (Wifi) Name() string { return "wifi" }

func (Wifi) Render() (string, bool) {
	data, err := os.ReadFile("/proc/net/wireless")
	if err != nil || len(data) == 0 {
		return "wifi disconnected", true
	}
	// /proc/net/wireless has a two-line header; interfaces follow.
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	var links []string
	for _, ln := range lines {
		fields := strings.Fields(ln)
		if len(fields) >= 3 && strings.HasSuffix(fields[0], ":") {
			links = append(links, strings.TrimSuffix(fields[0], ":"))
		}
	}
	if len(links) == 0 {
		return "wifi disconnected", true
	}
	// A wireless interface is "connected" when its carrier is up
	// (the AP is associated and the link is operational).
	var up []string
	for _, name := range links {
		carrier, err := os.ReadFile("/sys/class/net/" + name + "/carrier")
		if err == nil && strings.TrimSpace(string(carrier)) == "1" {
			up = append(up, name)
		}
	}
	if len(up) > 0 {
		return "wifi connected (" + strings.Join(up, ",") + ")", true
	}
	return "wifi disconnected", true
}

// --- clock ---

type Clock struct{ last string }

func (*Clock) Name() string { return "time" }

func (*Clock) Render() (string, bool) {
	return time.Now().Format("Mon Jan 2 15:04"), true
}

// --- sysusage ---

type SysUsage struct {
	mu   sync.Mutex
	prev cpuTimes
	hasP bool
	cpu  int
}

type cpuTimes struct{ idle, total uint64 }

func readCPU() (cpuTimes, bool) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return cpuTimes{}, false
	}
	line := strings.SplitN(string(data), "\n", 2)[0]
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return cpuTimes{}, false
	}
	var vals [10]uint64
	n := len(fields) - 1
	if n > 10 {
		n = 10
	}
	for i := 0; i < n; i++ {
		v, err := strconv.ParseUint(fields[i+1], 10, 64)
		if err != nil {
			return cpuTimes{}, false
		}
		vals[i] = v
	}
	var total uint64
	for _, v := range vals {
		total += v
	}
	idle := vals[3] + vals[4] // idle + iowait
	return cpuTimes{idle: idle, total: total}, true
}

func (s *SysUsage) tick() {
	cur, ok := readCPU()
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hasP && cur.total > s.prev.total {
		dt := cur.total - s.prev.total
		di := cur.idle - s.prev.idle
		if di > dt {
			di = dt
		}
		s.cpu = int(float64(dt-di) / float64(dt) * 100)
	}
	s.prev, s.hasP = cur, true
}

func (s *SysUsage) Name() string { return "sysusage" }

func (s *SysUsage) Render() (string, bool) {
	mem := readMem()
	if mem == "" {
		return "", false
	}
	s.mu.Lock()
	cpu := s.cpu
	s.mu.Unlock()
	return fmt.Sprintf("cpu %d%% | mem %s", cpu, mem), true
}

func readMem() string {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return ""
	}
	get := func(key string) uint64 {
		for _, ln := range strings.Split(string(data), "\n") {
			fields := strings.Fields(ln)
			if len(fields) >= 2 && strings.TrimSuffix(fields[0], ":") == key {
				v, _ := strconv.ParseUint(fields[1], 10, 64)
				return v
			}
		}
		return 0
	}
	total, avail := get("MemTotal"), get("MemAvailable")
	if total == 0 {
		return ""
	}
	used := total - avail
	pct := int(float64(used) / float64(total) * 100)
	return fmt.Sprintf("%d%%", pct)
}

// fmtDur renders a duration compactly, showing its two most significant
// units: 45s, 12m30s, 1h05m, 3d04h. Pure ASCII.
func fmtDur(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	default:
		return fmt.Sprintf("%dd%02dh", int(d.Hours()/24), int(d.Hours())%24)
	}
}

// --- uptime ---

// Up shows how long the machine has been running, read from /proc/uptime.
// It hides itself when /proc/uptime is missing or unreadable.
type Up struct{}

func (Up) Name() string { return "up" }

func (Up) Render() (string, bool) {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return "", false // no /proc (e.g. some sandboxes)
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return "", false
	}
	secs, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || secs < 0 {
		return "", false
	}
	return "up " + fmtDur(time.Duration(secs * float64(time.Second))), true
}

// --- session time ---

// SessionTime shows how long this comet process has been running. The start
// time is captured when the widget is built (tui.New, at process start); it
// keeps counting while an external editor or pager is running.
type SessionTime struct{ start time.Time }

func newSessionTime() Widget { return &SessionTime{start: time.Now()} }

func (*SessionTime) Name() string { return "sessiontime" }

func (t *SessionTime) Render() (string, bool) {
	return "sessiontime " + fmtDur(time.Since(t.start)), true
}
