package bar

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/raccsh/comet/internal/config"
)

func TestFmtDur(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{0, "0s"},
		{45 * time.Second, "45s"},
		{5*time.Minute + 9*time.Second, "5m09s"},
		{12*time.Minute + 30*time.Second, "12m30s"},
		{time.Hour + 5*time.Minute, "1h05m"},
		{23*time.Hour + 59*time.Minute, "23h59m"},
		{3*24*time.Hour + 4*time.Hour, "3d04h"},
		{time.Hour, "1h00m"},
		{-time.Hour, "0s"}, // never render a negative timer
	}
	for _, c := range cases {
		if got := fmtDur(c.d); got != c.want {
			t.Errorf("fmtDur(%v) = %q, want %q", c.d, got, c.want)
		}
	}
}

// TestSessionTimeWidget builds a bar with only the sessiontime item and
// checks the render shape: "sessiontime <duration>".
func TestSessionTimeWidget(t *testing.T) {
	var cfg config.Config
	cfg.Bar.Items = []string{"sessiontime"}
	out := New(cfg).String()
	if !strings.HasPrefix(out, "sessiontime ") {
		t.Fatalf("got %q, want sessiontime prefix", out)
	}
	d := strings.TrimPrefix(out, "sessiontime ")
	if d == "" || strings.ContainsAny(d, "|") {
		t.Fatalf("unexpected duration %q", d)
	}
	// UI text is pure ASCII.
	for i := 0; i < len(out); i++ {
		if out[i] > 0x7e {
			t.Fatalf("non-ASCII byte %q in %q", out[i], out)
		}
	}
}

// TestSessionTimeCounts verifies the rendered duration grows with time.
func TestSessionTimeCounts(t *testing.T) {
	w := &SessionTime{start: time.Now().Add(-2 * time.Minute)}
	s, ok := w.Render()
	if !ok {
		t.Fatal("sessiontime must always render")
	}
	d := strings.TrimPrefix(s, "sessiontime ")
	if !strings.HasPrefix(d, "2m") {
		t.Fatalf("got %q, want ~2m", d)
	}
}

// TestUpWidgetShape exercises the Up widget on this (linux) host only if
// /proc/uptime is readable; the formatter itself is covered by TestFmtDur.
func TestUpWidgetShape(t *testing.T) {
	if _, err := os.Stat("/proc/uptime"); err != nil {
		t.Skip("no /proc/uptime on this host")
	}
	var cfg config.Config
	cfg.Bar.Items = []string{"up"}
	out := New(cfg).String()
	if !strings.HasPrefix(out, "up ") {
		t.Fatalf("got %q, want up prefix", out)
	}
}
