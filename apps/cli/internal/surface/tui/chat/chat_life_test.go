package chat

import (
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/charmbracelet/x/ansi"
)

func TestVersionBlock(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]string{{"0.23.0", "0.23.0"}, {"v0.23.0", "0.23.0"}, {"dev", "0.23.0"}, {"0.23.0", "dev"}, {"", "dev"}} {
		if n := versionBlock(c[0], c[1], ""); n != "" {
			t.Fatalf("%v blocked: %q", c, n)
		}
	}
	for _, c := range []struct{ daemon, mine, remote, want string }{
		{"0.24.0", "0.23.0", "", "This app is v0.23.0, the daemon is v0.24.0. Update to continue: smithy update"},
		{"0.24.0", "0.23.0", "box", "This app is v0.23.0, the daemon is v0.24.0. Update to continue: smithy update"},
		{"0.22.0", "0.23.0", "", "This app is v0.23.0, the daemon is v0.22.0. Update to continue: smithy stop, then smithy (the daemon restarts on this binary)"},
		{"0.9.0", "0.10.0", "box", "This app is v0.10.0, the daemon is v0.9.0. Update to continue: run smithy update on box, then smithy again"},
		{"", "0.23.0", "", "This app is v0.23.0, the daemon is an older version. Update to continue: smithy stop, then smithy (the daemon restarts on this binary)"},
	} {
		if n := versionBlock(c.daemon, c.mine, c.remote); n != c.want {
			t.Fatalf("%+v:\n got %q", c, n)
		}
	}
}

func TestParseChatArgs(t *testing.T) {
	t.Parallel()
	a, err := parseChatArgs([]string{"--standalone"})
	if err != nil || !a.standalone || a.url != "" {
		t.Fatalf("--standalone: %+v %v", a, err)
	}
	a, err = parseChatArgs([]string{"http://box.ts.net"})
	if err != nil || a.standalone || a.url != "http://box.ts.net" {
		t.Fatalf("url: %+v %v", a, err)
	}
	if _, err := parseChatArgs([]string{"--standalone", "http://x"}); err == nil {
		t.Fatal("--standalone with a url accepted")
	}
	if _, err := parseChatArgs([]string{"--nope"}); err == nil {
		t.Fatal("unknown flag accepted")
	}
}

func TestStartedNoteExplainsBackground(t *testing.T) {
	t.Parallel()
	n := startedNote(&api.Info{PID: 42, Addr: "127.0.0.1:7477"}, daemon.Lifecycle{Mode: daemon.Linger, Linger: 30 * time.Minute})
	for _, want := range []string{"pid 42", "background", "smithy stop", "30m"} {
		if !strings.Contains(n, want) {
			t.Fatalf("started note %q lacks %q", n, want)
		}
	}
}

func TestShortDur(t *testing.T) {
	t.Parallel()
	for d, want := range map[time.Duration]string{30 * time.Minute: "30m", time.Hour: "1h", 90 * time.Minute: "1h30m", 90 * time.Second: "1m30s"} {
		if got := shortDur(d); got != want {
			t.Errorf("shortDur(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestNarrowStatusLineKeepsStopHint(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.where = whereBackground
	m.status("serve: poll: github: To get started with GitHub CLI, please run: gh auth login")
	f := ansi.Strip(m.statusLine(100))
	if !strings.Contains(f, "smithy stop") {
		t.Fatalf("at 100 columns the status line lost the stop hint: %q", f)
	}
}

func TestNotesShowAfterHistoryReplay(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.hold([]string{"the daemon runs v0.22.0"}, 2)
	for seq := int64(1); seq <= 2; seq++ {
		m = chatStep(m, api.ClientMsg{Event: &store.Event{Seq: seq, Kind: "log", Data: []byte(`{"line":"old"}`)}})
	}
	last := m.msgs[len(m.msgs)-1]
	if !strings.Contains(last.text, "v0.22.0") {
		t.Fatalf("note not after the replayed history; last message %q", last.text)
	}
	m2 := newChatTest(0)
	m2.hold([]string{"fresh"}, 0)
	if len(m2.msgs) != 1 || m2.msgs[0].text != "fresh" {
		t.Fatal("with no history the note does not show at once")
	}
}
