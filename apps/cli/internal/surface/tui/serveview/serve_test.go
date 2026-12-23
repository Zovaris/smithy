package serveview

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/stats"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

func keyPress(k string) tea.KeyPressMsg {
	switch k {
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	}
	return tea.KeyPressMsg{Code: rune(k[0]), Text: k}
}

func TestServeViewStopConfirm(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	t.Setenv("SMITHY_CONFIG", t.TempDir()+"/config.json")
	done := make(chan struct{})
	n := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	m := newServeView(done, nil, make(chan string), kit.NewTheme(true, colorprofile.Ascii, false), func() time.Time { return n },
		func(time.Time) stats.Snapshot { return stats.Snapshot{} })
	var tm tea.Model = m
	tm, _ = tm.Update(serveLog("orchestrator started: pid 5150"))
	out := ansi.Strip(strings.Join(tm.(serveView).lines(), "\n"))
	for _, want := range []string{"smithy serve", "not running", "sources", "today", "session", "workers", "orchestrator started", "esc/q stop"} {
		if !strings.Contains(out, want) {
			t.Errorf("view lacks %q:\n%s", want, out)
		}
	}
	for _, k := range []string{"esc", "q", "ctrl+c"} {
		var cmd tea.Cmd
		tm, _ = tm.Update(keyPress(k))
		if !strings.Contains(strings.Join(tm.(serveView).lines(), "\n"), "stop serve? running agents keep going (y/n)") {
			t.Errorf("%s did not ask", k)
		}
		tm, cmd = tm.Update(keyPress("n"))
		if tm.(serveView).confirm || cmd != nil {
			t.Errorf("n after %s did not cancel", k)
		}
	}
	tm, _ = tm.Update(keyPress("q"))
	if _, cmd := tm.Update(keyPress("y")); cmd == nil {
		t.Error("y did not quit")
	}
	if _, cmd := tm.Update(keyPress("ctrl+c")); cmd == nil {
		t.Error("ctrl+c at the prompt did not confirm")
	}
	once := m
	once.sv = &auto.Server{Opt: auto.ServeOptions{Once: true}}
	var om tea.Model = once
	om, cmd := om.Update(serveDone{})
	if !om.(serveView).ended || cmd == nil || !strings.Contains(strings.Join(om.(serveView).lines(), "\n"), "any key closes") {
		t.Error("--once did not hold the view")
	}
	if _, cmd := om.Update(keyPress("x")); cmd == nil {
		t.Error("a key did not close the held view")
	}
	if _, cmd := tm.Update(serveDone{}); cmd == nil {
		t.Error("serve end did not quit")
	}
}

// Spec runs show apart from what was launched and queued. SMITHY_RENDER_DIR keeps the view as evidence.
func TestServeViewShowsSpecsApart(t *testing.T) {
	h := t.TempDir()
	t.Setenv("SMITHY_HOME", h)
	t.Setenv("SMITHY_CONFIG", h+"/config.json")
	n := time.Now()
	st := `{"version":1,"spec_runs":{"` + n.Format("2006-01-02") + `":1},"launched":{"` + n.Format("2006-01-02") + `":[{"id":"TK-1"},{"id":"TK-2"}]},
 "specs":{"linear:a":{"source":"linear","key":"a","id":"TK-7","title":"Fix login","stage":"running"}}}`
	if err := os.MkdirAll(h+"/auto", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(auto.StateFile(), []byte(st), 0o600); err != nil {
		t.Fatal(err)
	}
	m := newServeView(make(chan struct{}), nil, make(chan string), kit.NewTheme(true, colorprofile.Ascii, false), func() time.Time { return n },
		func(time.Time) stats.Snapshot { return stats.Snapshot{} })
	out := ansi.Strip(strings.Join(m.lines(), "\n"))
	if d := os.Getenv("SMITHY_RENDER_DIR"); d != "" {
		if err := os.WriteFile(d+"/tui-serve-specs.txt", []byte(out+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.Contains(out, "3 / 50 (2 launched, 1 spec run)") || !strings.Contains(out, "queue 0") || !strings.Contains(out, "specs 1") {
		t.Errorf("view:\n%s", out)
	}
}
