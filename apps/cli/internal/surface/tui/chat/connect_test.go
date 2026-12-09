package chat

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
)

func TestParseChatArgsServer(t *testing.T) {
	t.Parallel()
	for _, in := range [][]string{{"--server", "home"}, {"--server=home"}} {
		a, err := parseChatArgs(in)
		if err != nil || a.server != "home" {
			t.Fatalf("%v: %+v %v", in, a, err)
		}
	}
	if _, err := parseChatArgs([]string{"--server"}); err == nil {
		t.Fatal("--server needs a value")
	}
	if _, err := parseChatArgs([]string{"--server", "home", "--standalone"}); err == nil {
		t.Fatal("--standalone runs its own daemon")
	}
}

func connectScene(t *testing.T) chatView {
	t.Helper()
	m := newChatScene()
	m.server = remote.Local
	m.connectLoad = func() tea.Msg {
		return connectLoadedMsg{
			statuses: []remote.Status{
				{Server: remote.Server{Name: remote.Local}, Online: true, Version: "0.23.0", Agents: []string{"claude"},
					Sessions: []remote.SessionRow{{ID: "s1", Title: "fix login", Status: "running", Agent: "claude"}}},
				{Server: remote.Server{Name: "home", URL: "http://100.64.0.2:7478"}, Online: true, Version: "0.23.0", Agents: []string{"opencode"},
					Sessions: []remote.SessionRow{{ID: "h1", Title: "nightly docs", Status: "done", Agent: "opencode"}}},
				{Server: remote.Server{Name: "cloud", URL: "https://c.example.com"}},
			},
			found: []remote.Found{{Peer: remote.Peer{Host: "mac", DNS: "mac.tail1.ts.net"}, URL: "https://mac.tail1.ts.net", Version: "0.23.0"}},
		}
	}
	return m
}

func runCmd(m chatView, c tea.Cmd) chatView {
	for c != nil {
		msg := c()
		if msg == nil {
			break
		}
		if _, ok := msg.(tea.QuitMsg); ok {
			break
		}
		var mm tea.Model
		mm, c = m.Update(msg)
		m = mm.(chatView)
	}
	return m
}

func TestConnectPickerGroupsServers(t *testing.T) {
	t.Parallel()
	m := connectScene(t)
	m = runCmd(m, m.showConnect())
	out := screen(m)
	for _, want := range []string{"Servers", "local", "this machine", "claude", "home", "opencode", "fix login", "nightly docs", "cloud", "offline", "Tailscale", "mac", "Enter host"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in\n%s", want, out)
		}
	}
	labels := ""
	for _, it := range m.palItems() {
		labels += it.group + ":" + it.label + "\n"
	}
	if strings.Index(labels, "fix login") > strings.Index(labels, "home") {
		t.Fatalf("each server's sessions sit under it:\n%s", labels)
	}
}

func pick(t *testing.T, m chatView, label string) (chatView, tea.Cmd) {
	t.Helper()
	for i, it := range m.palItems() {
		if strings.Contains(it.label, label) {
			m.pal.sel = i
			mm, c := m.overlayKey(tea.KeyPressMsg{Code: tea.KeyEnter})
			return mm.(chatView), c
		}
	}
	t.Fatalf("no item %q", label)
	return m, nil
}

func TestConnectPickSwitchesWithoutChangingTheDefault(t *testing.T) {
	t.Parallel()
	m := connectScene(t)
	m = runCmd(m, m.showConnect())
	m, c := pick(t, m, "nightly docs")
	if c == nil || m.switchTo == nil || m.switchTo.server != "home" || m.switchTo.open != "h1" {
		t.Fatalf("picking a session on another server switches there and opens it: %+v", m.switchTo)
	}

	m = connectScene(t)
	m = runCmd(m, m.showConnect())
	m, c = pick(t, m, "local")
	if c != nil || m.switchTo != nil || m.overlay != overlayNone {
		t.Fatal("picking the current server just closes the picker")
	}
}

// joinScene's join needs a code for every invite without one; with code 2345-ABCD it pairs.
func joinScene(t *testing.T) (chatView, *[]remote.Invite) {
	t.Helper()
	m := connectScene(t)
	var tried []remote.Invite
	m.connectJoin = func(inv remote.Invite) (remote.Server, error) {
		tried = append(tried, inv)
		if inv.Code == "" {
			return remote.Server{}, remote.ErrNeedsCode
		}
		if inv.Code != "2345-ABCD" {
			return remote.Server{}, errors.New("pairing refused: unknown or expired code")
		}
		return remote.Server{Name: inv.Name, URL: inv.Routes[0], Token: "smd_x"}, nil
	}
	return m, &tried
}

func typeInBox(m chatView, s string) chatView {
	for _, r := range s {
		mm, _ := m.overlayKey(tea.KeyPressMsg{Code: r, Text: string(r)})
		m = mm.(chatView)
	}
	return m
}

func TestConnectPickTailscalePeerAsksForCode(t *testing.T) {
	m, tried := joinScene(t)
	m = runCmd(m, m.showConnect())
	m, c := pick(t, m, "mac")
	m = runCmd(m, c)
	if m.switchTo != nil || m.picker == nil || m.picker.code == nil || m.overlay != overlayPalette {
		t.Fatalf("a peer that needs pairing asks for the code instead of saving it tokenless: %+v", m.picker)
	}
	if !strings.Contains(screen(m), "smithy remote on") {
		t.Fatalf("says where the code comes from:\n%s", screen(m))
	}
	m = typeInBox(m, "wrong")
	m, c = pick(t, m, "Pair")
	m = runCmd(m, c)
	if m.switchTo != nil || m.picker == nil || !strings.Contains(screen(m), "unknown or expired") {
		t.Fatalf("a refused code stays in the box with the reason:\n%s", screen(m))
	}
	m = typeInBox(m, "2345abcd")
	m, c = pick(t, m, "Pair")
	m = runCmd(m, c)
	if m.switchTo == nil || m.switchTo.server != "mac" {
		t.Fatalf("a good code pairs, saves and switches: %+v %+v", m.switchTo, *tried)
	}
	last := (*tried)[len(*tried)-1]
	if last.Routes[0] != "https://mac.tail1.ts.net" || last.Code != "2345-ABCD" {
		t.Fatalf("%+v", last)
	}
}

func TestConnectEnterHostTakesAJoinString(t *testing.T) {
	m, tried := joinScene(t)
	m = runCmd(m, m.showConnect())
	m, _ = pick(t, m, "Enter host")
	if m.overlay != overlayPalette || m.picker == nil || !m.picker.entering {
		t.Fatal("enter host keeps the box open for typing")
	}
	m = typeInBox(m, remote.Invite{Routes: []string{"https://box.tail1.ts.net"}, Code: "2345-ABCD", Name: "box"}.String())
	m, c := pick(t, m, "Connect to")
	m = runCmd(m, c)
	if m.switchTo == nil || m.switchTo.server != "box" || len(*tried) != 1 {
		t.Fatalf("a join string pairs in one go: %+v %+v", m.switchTo, *tried)
	}
}

func TestConnectEnterHostURLAsksForCode(t *testing.T) {
	m, _ := joinScene(t)
	m = runCmd(m, m.showConnect())
	m, _ = pick(t, m, "Enter host")
	m = typeInBox(m, "http://10.0.0.9:7478")
	if !strings.Contains(screen(m), "10.0.0.9") {
		t.Fatal("the typed host shows")
	}
	m, c := pick(t, m, "Connect to")
	m = runCmd(m, c)
	if m.picker == nil || m.picker.code == nil || m.switchTo != nil {
		t.Fatalf("a url that answers 401 asks for the code: %+v", m.picker)
	}
}

func TestConnectEscClosesPicker(t *testing.T) {
	t.Parallel()
	m := connectScene(t)
	m = runCmd(m, m.showConnect())
	mm, _ := m.overlayKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = mm.(chatView)
	if m.overlay != overlayNone || m.picker != nil {
		t.Fatal("esc closes it")
	}
	m.overlay = overlayPalette
	if strings.Contains(screen(m), "Tailscale") {
		t.Fatal("the palette is back to actions")
	}
}
