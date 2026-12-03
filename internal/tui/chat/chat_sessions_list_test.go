//go:build harness

package chat

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/internal/api"
	"github.com/Zovaris/smithy/internal/daemon"
	"github.com/charmbracelet/x/ansi"
)

// bigChat is a chat with n sessions in the agents panel: four states, three agents, two folders.
func bigChat(n int) chatView {
	m := newChatTest(0)
	m.width, m.height = 120, 40
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	m.clock = func() time.Time { return now }
	m.dir = "/p/here"
	st := []string{"running", "waiting", "done", "failed"}
	ag := []string{"claude", "codex", "opencode"}
	m.sessions = make([]chatSession, n)
	for i := range m.sessions {
		dir := "/p/here"
		if i%2 == 1 {
			dir = "/p/other"
		}
		m.sessions[i] = chatSession{id: fmt.Sprintf("s%05d", i), state: st[i%4], agent: ag[i%3], dir: dir,
			title: fmt.Sprintf("task number %d", i), active: now.Add(-time.Minute)}
		if i > 0 && i%10 == 0 {
			m.sessions[i].parent = m.sessions[i-1].id
		}
	}
	m.overlay = overlayAgents
	return m
}

func typeKeys(m chatView, s string) chatView {
	for _, r := range s {
		m = cpress(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

func boxText(m chatView) string {
	return ansi.Strip(strings.Join(m.agentsBox(make([]string, m.height), m.width, m.height), "\n"))
}

func TestSessionsPanelFiltersByStatusAndAgent(t *testing.T) {
	t.Parallel()
	m := bigChat(40)
	m = typeKeys(m, "f")
	if m.sessStatus != "running" {
		t.Fatalf("f sets status %q", m.sessStatus)
	}
	for _, s := range m.listed() {
		if s.state != "running" {
			t.Fatalf("status filter leaks %+v", s)
		}
	}
	m = typeKeys(m, "g")
	for _, s := range m.listed() {
		if s.state != "running" || s.agent != "claude" {
			t.Fatalf("agent filter leaks %+v", s)
		}
	}
	if out := boxText(m); !strings.Contains(out, "running - claude · 1 of 4") && !strings.Contains(out, "running · claude · 1 of 4") {
		t.Fatalf("the filter is not shown:\n%s", boxText(m))
	}
	m = typeKeys(m, "ffff")
	if m.sessStatus != "" {
		t.Fatalf("f does not wrap to all: %q", m.sessStatus)
	}
}

func TestSessionsPanelSearch(t *testing.T) {
	t.Parallel()
	m := bigChat(40)
	m.allProj = true
	m = typeKeys(m, "/")
	if !m.sessSearch || m.overlay != overlayAgents {
		t.Fatal("/ does not start a search in the panel")
	}
	m = typeKeys(m, "NUMBER 13")
	l := m.listed()
	if len(l) != 1 || l[0].id != "s00013" {
		t.Fatalf("search lists %d", len(l))
	}
	m = cpress(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.sessSearch || m.sessQuery != "number 13" && m.sessQuery != "NUMBER 13" {
		t.Fatalf("enter should keep the query and leave typing: %v %q", m.sessSearch, m.sessQuery)
	}
	m = cpress(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.sessQuery != "" || m.overlay != overlayAgents {
		t.Fatalf("esc clears the query first: %q %v", m.sessQuery, m.overlay)
	}
}

func pageThrough(n int) (chatView, string, time.Duration) {
	m := bigChat(n)
	m.allProj, m.showStale = true, true
	out := boxText(m)
	start := time.Now()
	for range 50 {
		m = cpress(m, tea.KeyPressMsg{Code: tea.KeyPgDown})
		out = boxText(m)
	}
	return m, out, time.Since(start)
}

func TestSessionsPanelPagesTenThousand(t *testing.T) {
	_, _, small := pageThrough(1000)
	m, out, big := pageThrough(10000)
	t.Logf("paging: 1k %v, 10k %v (%.1fx)", small, big, float64(big)/float64(small))
	if big > 3*small+20*time.Millisecond {
		t.Errorf("paging does not stay flat: 1k sessions %v, 10k sessions %v", small, big)
	}
	if m.agentSel < 1000 {
		t.Fatalf("pgdown moved to %d", m.agentSel)
	}
	if !strings.Contains(out, fmt.Sprintf("%d of 10000", m.agentSel+1)) {
		t.Fatalf("no position:\n%s", out)
	}
	m = cpress(m, tea.KeyPressMsg{Code: tea.KeyEnd})
	if m.agentSel != 9999 || !strings.Contains(boxText(m), "10000 of 10000") {
		t.Fatalf("end goes to %d", m.agentSel)
	}
	m = cpress(m, tea.KeyPressMsg{Code: tea.KeyHome})
	if m.agentSel != 0 {
		t.Fatalf("home goes to %d", m.agentSel)
	}
}

func TestSessionsPanelIsOnlySessions(t *testing.T) {
	t.Parallel()
	m := bigChat(4)
	m.pending = []api.Decision{{Question: "ship it?"}}
	out := boxText(m)
	if strings.Contains(out, "ship it?") || strings.Contains(out, "$") {
		t.Fatalf("the sessions panel shows decisions or spend:\n%s", out)
	}
}

func ingestAndDraw(t *testing.T, n int) (time.Duration, time.Duration) {
	m := newChatTest(0)
	m.width, m.height = 140, 42
	m.dir, m.root = "/p/here", "/p/here"
	start := time.Now()
	for i := range n {
		busEv(t, &m, daemon.KindSessionStarted, fmt.Sprintf("s%05d", i), api.Session{ID: fmt.Sprintf("s%05d", i), Title: fmt.Sprintf("task %d", i), Dir: "/p/here", Agent: "claude"})
	}
	ingest := time.Since(start)
	_ = m.View()
	start = time.Now()
	for range 20 {
		_ = m.View()
	}
	return ingest, time.Since(start) / 20
}

// bestOf keeps the fastest of three runs, so a pause on a busy machine does not count as growth.
func bestOf(t *testing.T, n int) (time.Duration, time.Duration) {
	in, fr := ingestAndDraw(t, n)
	for range 2 {
		i, f := ingestAndDraw(t, n)
		in, fr = min(in, i), min(fr, f)
	}
	return in, fr
}

func TestChatStaysFastWithTenThousandSessions(t *testing.T) {
	smallIngest, smallFrame := bestOf(t, 1000)
	bigIngest, bigFrame := bestOf(t, 10000)
	t.Logf("ingest: 1k %v, 10k %v (%.1fx); frame: 1k %v, 10k %v (%.1fx)", smallIngest, bigIngest, float64(bigIngest)/float64(smallIngest), smallFrame, bigFrame, float64(bigFrame)/float64(smallFrame))
	if bigIngest > 15*smallIngest+100*time.Millisecond {
		t.Errorf("ingest grows faster than linear: 1k %v, 10k %v", smallIngest, bigIngest)
	}
	if bigFrame > 3*smallFrame+2*time.Millisecond {
		t.Errorf("a frame grows with the session count: 1k %v, 10k %v", smallFrame, bigFrame)
	}
}

func TestSessionsPanelShowsNewLinks(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.dir, m.root = "/p/here", "/p/here"
	busEv(t, &m, daemon.KindSessionStarted, "s1", api.Session{ID: "s1", Title: "one", Dir: "/p/here", Agent: "claude"})
	if l := m.listed(); len(l) != 1 || l[0].links != nil {
		t.Fatalf("listed %+v", l)
	}
	busEv(t, &m, daemon.KindSessionLinks, "s1", api.SessionLinks{Issues: []api.LinkIssue{{}}})
	if l := m.listed(); len(l) != 1 || l[0].links == nil {
		t.Fatal("the panel keeps the rows from before the links arrived")
	}
}

func benchFrame(b *testing.B, n int) {
	m := newChatTest(0)
	m.width, m.height = 140, 42
	m.dir, m.root = "/p/here", "/p/here"
	for i := range n {
		busEv(b, &m, daemon.KindSessionStarted, fmt.Sprintf("s%05d", i), api.Session{ID: fmt.Sprintf("s%05d", i), Title: fmt.Sprintf("task %d", i), Dir: "/p/here", Agent: "claude"})
	}
	for b.Loop() {
		_ = m.View()
	}
}

func BenchmarkChatFrame1k(b *testing.B)  { benchFrame(b, 1000) }
func BenchmarkChatFrame10k(b *testing.B) { benchFrame(b, 10000) }
