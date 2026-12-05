package chat

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/internal/remote"
	"github.com/Zovaris/smithy/internal/tui/kit"
	"github.com/charmbracelet/colorprofile"
)

func offlineScene() offlineView {
	o := newOfflineView(kit.NewTheme(true, colorprofile.Ascii, true), "home", "https://home.tail1.ts.net", errors.New("daemon /v1/state: 401 Unauthorized"))
	o.load = func() tea.Msg {
		return connectLoadedMsg{statuses: []remote.Status{
			{Server: remote.Server{Name: remote.Local}, Online: true, Version: "0.30.0"},
			{Server: remote.Server{Name: "home", URL: "https://home.tail1.ts.net"}, Online: true, Version: "0.30.0", Err: "not paired"},
			{Server: remote.Server{Name: "cloud", URL: "https://c.example.com"}},
		}}
	}
	return o
}

func offStep(o offlineView, msg tea.Msg) (offlineView, tea.Cmd) {
	m, c := o.Update(msg)
	return m.(offlineView), c
}

func TestOfflineShowsCauseAndServers(t *testing.T) {
	t.Parallel()
	o := offlineScene()
	o, _ = offStep(o, o.load())
	o, _ = offStep(o, tea.WindowSizeMsg{Width: 100, Height: 30})
	out := o.View().Content
	for _, want := range []string{"home", "not paired", "smithy remote on", "local", "cloud", "offline", "retry"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in\n%s", want, out)
		}
	}
}

func TestOfflineCauses(t *testing.T) {
	t.Parallel()
	for err, want := range map[string]string{
		"daemon /v1/state: 401 Unauthorized":                      "not paired",
		"dial tcp 100.64.0.2:443: connect: connection refused":    "offline",
		"Get \"https://x\": context deadline exceeded":            "offline",
		"daemon /v1/state: unsupported API version 9 (this is 3)": "unsupported API version",
	} {
		if got := offlineCause(errors.New(err)); !strings.Contains(got, want) {
			t.Errorf("%s: %q", err, got)
		}
	}
}

func TestJoinedClientSkipsWelcomeAndSettings(t *testing.T) {
	t.Parallel()
	m := newChatScene()
	m.onJoined = true
	if m.startSettings() != nil {
		t.Fatal("a remote server's settings are its owner's; no read at start")
	}
	m, _, _ = m.setupUpdate(setupLoadedMsg{first: true})
	if m.welcome != welcomeOff || m.overlay != overlayNone {
		t.Fatal("the server's first-run walk is not the joined client's")
	}
	l := newChatScene()
	l, _, _ = l.setupUpdate(setupLoadedMsg{first: true})
	if l.welcome == welcomeOff {
		t.Fatal("this machine's first run still walks")
	}
}

func TestOfflineKeys(t *testing.T) {
	t.Parallel()
	o := offlineScene()
	o, _ = offStep(o, o.load())
	o, c := offStep(o, tea.KeyPressMsg{Code: 'r', Text: "r"})
	if c == nil || o.switchTo == nil || o.switchTo.server != "home" {
		t.Fatalf("r retries the same server: %+v", o.switchTo)
	}
	o = offlineScene()
	o, _ = offStep(o, o.load())
	o, _ = offStep(o, tea.KeyPressMsg{Code: tea.KeyDown})
	o, c = offStep(o, tea.KeyPressMsg{Code: tea.KeyEnter})
	if c == nil || o.switchTo == nil || o.switchTo.server != "cloud" {
		t.Fatalf("enter connects to the picked row: %+v", o.switchTo)
	}
	o = offlineScene()
	o, _ = offStep(o, o.load())
	o, _ = offStep(o, tea.KeyPressMsg{Code: 'l', Text: "l"})
	if o.switchTo == nil || o.switchTo.server != remote.Local {
		t.Fatalf("l goes to this machine: %+v", o.switchTo)
	}
	o = offlineScene()
	o, c = offStep(o, tea.KeyPressMsg{Code: 'q', Text: "q"})
	if c == nil || o.switchTo != nil {
		t.Fatal("q quits without switching")
	}
}
