package chat

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

func (f *fakeFlows) Bots(context.Context) (api.BotList, error) { return f.bots, nil }

// botScene is a chat with three bots: smithy asks, ops is broken, docs has said something new.
func botScene(t *testing.T) (chatView, *fakeFlows, *fakeBots) {
	t.Helper()
	next := time.Date(2026, 12, 3, 9, 0, 0, 0, time.Local)
	f := &fakeFlows{sl: scheduledFake().sl, bots: api.BotList{Dir: "/home/me/.smithy/bots", Bots: []api.BotInfo{
		{Name: "docs", About: "Keeps the docs.", State: "idle", Merges: "manual"},
		{Name: "new", About: "Never used.", State: "idle", Merges: "manual"},
		{Name: "ops", State: "off", Error: `it does not know "speed"`, Merges: "manual"},
		{Name: "smithy", About: "Talks and builds.", State: "needs_you", Ours: true, Merges: "auto", Channels: []api.BotChannel{{Name: "talk", App: "discord"}},
			Waiting:  []api.Decision{{ID: "a", Session: "s-1"}},
			Sessions: []api.Session{{ID: "s-1", Title: "Add a dark mode", Status: "done"}},
			Routines: []workflow.TaskInfo{{SchedInfo: workflow.SchedInfo{Schedule: workflow.Schedule{Name: "digest"}, Enabled: true, Next: &next}, Every: "daily at 09:00 (America/Bogota)"}}},
	}}}
	b := &fakeBots{notices: []api.Notice{{ID: 1, Session: "s-2"}, {ID: 2, Session: "s-2"}, {ID: 3, Session: "s-9"}}}
	m := newChatTest(0)
	m.width, m.height = 160, 48
	m.clock = func() time.Time { return time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC) }
	m.flows, m.sess = f, b
	for i, s := range []api.Session{
		{ID: "s-1", Title: "Add a dark mode", Status: daemon.StatusDone, Bot: "smithy", Channel: "web"},
		{ID: "s-2", Title: "The guide", Status: daemon.StatusDone, Bot: "docs", Channel: "web"},
		{ID: "s-3", Title: "In a chat app", Status: daemon.StatusDone, Bot: "docs", Channel: "discord/5"},
	} {
		s.Created = m.clock().Add(-time.Hour * time.Duration(i+1))
		m.meta(s.ID, s)
		m.into(s.ID, chatMsg{who: "agent", text: "## " + s.Title + " is ready.\nMore."})
	}
	m.setPending([]api.Decision{{ID: "a", Question: "Merge it?", Session: "s-1", Options: []string{"yes", "no"}}})
	return m, f, b
}

type fakeBots struct {
	fakeSessions
	notices []api.Notice
	read    []int64
	bots    []string
}

func (f *fakeBots) Notices(context.Context) (api.NoticeList, error) {
	l := api.NoticeList{Notices: slices.Clone(f.notices)}
	for i, n := range l.Notices {
		if l.Notices[i].Read = slices.Contains(f.read, n.ID); !l.Notices[i].Read {
			l.Unread++
		}
	}
	return l, nil
}

func (f *fakeBots) ReadNotices(_ context.Context, ids []int64) (int, error) {
	f.read = append(f.read, ids...)
	return len(ids), nil
}

func (f *fakeBots) StartBot(_ context.Context, bot, _, msg string) (api.Session, error) {
	f.bots = append(f.bots, bot+": "+msg)
	return api.Session{ID: "s-7", Bot: bot, Channel: "web", Agent: "claude", Status: daemon.StatusWorking}, nil
}

func TestBotsPanel(t *testing.T) {
	t.Parallel()
	m, f, _ := botScene(t)
	m = cpress(typeIn(m, "/bots"), ckey("enter"))
	has := func(want ...string) {
		t.Helper()
		out := screen(m)
		for _, s := range want {
			if !strings.Contains(out, s) {
				t.Errorf("no %q:\n%s", s, out)
			}
		}
	}
	has("1 needs you", "Add a dark mode is ready.", "The guide is ready.", "2 new", "Never used.", "speed", "off", "/home/me/.smithy/bots")
	var order []string
	for _, b := range m.botsNow() {
		order = append(order, b.Name)
	}
	if got := strings.Join(order, " "); got != "smithy docs new ops" {
		t.Errorf("order: %s", got)
	}
	m = cpress(m, ckey("right"))
	has("Add a dark mode", "digest", "daily at 09:00 (America/Bogota)", "next Thu 09:00", "by itself, once the checks pass", "comes with smithy")
	m = cpress(m, ckey("down"))
	m = cpress(m, pressCode('r'))
	m = cpress(m, pressCode('p'))
	if strings.Join(f.runs, ",") != "task digest" || strings.Join(f.sets, ",") != "off digest" {
		t.Fatalf("runs=%v sets=%v", f.runs, f.sets)
	}
	m = cpress(m, ckey("esc"))
	has("speed")
	if m = cpress(m, ckey("esc")); m.overlay != overlayNone {
		t.Fatal("esc on the list closes it")
	}
}

// Tab keeps the view it was left on, the bot it was on, and where the transcript was.
func TestTheBotsViewStaysWhereItWas(t *testing.T) {
	t.Parallel()
	m, _, _ := botScene(t)
	m = cpress(m, ckey("tab"))
	if m.overlay != overlayAgents {
		t.Fatal("tab opens the sessions first")
	}
	m = cpress(cpress(m, ckey("tab")), ckey("down"))
	if m.bots.pick != "docs" {
		t.Fatalf("on %q", m.bots.pick)
	}
	m.offset = 3
	m = cpress(cpress(m, ckey("tab")), ckey("tab"))
	m = cpress(cpress(m, ckey("esc")), ckey("tab"))
	if m.overlay != overlayBots || m.bots.pick != "docs" || m.offset != 3 {
		t.Fatalf("overlay %v, on %q, offset %d", m.overlay, m.bots.pick, m.offset)
	}
	// docs goes up when it starts to work; the list stays on it.
	m.setPending(nil)
	m.track("s-3", "running")
	if bs := m.botsNow(); bs[0].Name != "docs" || m.bots.picked(bs) != 0 {
		t.Fatalf("%+v", bs[0])
	}
}

func TestTalkingWithABot(t *testing.T) {
	t.Parallel()
	m, _, f := botScene(t)
	open := func(name string, key tea.KeyPressMsg) {
		t.Helper()
		m = cpress(typeIn(m, "/bots"), ckey("enter"))
		m.bots.pick = name
		m = cpress(m, key)
	}
	open("docs", ckey("enter"))
	if m.current != "s-2" || m.overlay != overlayNone {
		t.Fatalf("opened %q", m.current)
	}
	if !slices.Equal(f.read, []int64{1, 2}) || m.inbox.unread != 1 {
		t.Fatalf("what was read there: %v, %d left", f.read, m.inbox.unread)
	}
	if !strings.Contains(screen(m), " docs ") {
		t.Fatalf("it does not say who you talk with:\n%s", screen(m))
	}
	open("ops", ckey("enter"))
	if m.current != "s-2" || !strings.Contains(screen(m), "ops is off") {
		t.Fatal("a broken bot was opened")
	}
	m = cpress(m, ckey("esc"))
	m.meta("s-4", api.Session{ID: "s-4", Status: daemon.StatusDone, Bot: "ideas", Channel: "web", Parent: "s-1"})
	flows := m.flows.(*fakeFlows)
	flows.bots.Bots = append(flows.bots.Bots, api.BotInfo{Name: "ideas", State: "idle", Sessions: []api.Session{{ID: "s-4", Title: "Asked by smithy"}}})
	open("ideas", ckey("enter"))
	if m.overlay != overlayBots || !strings.Contains(screen(m), "Asked by smithy") {
		t.Fatalf("what others asked it is not shown:\n%s", screen(m))
	}
	m = cpress(cpress(m, ckey("esc")), ckey("esc"))
	open("new", ckey("enter"))
	if m.current != "" || m.withBot() != "new" || !strings.Contains(screen(m), "Write to new, or / for commands") {
		t.Fatalf("on %q with %q", m.current, m.withBot())
	}
	m = cpress(typeIn(m, "hello"), ckey("enter"))
	if !slices.Equal(f.bots, []string{"new: hello"}) || m.current != "s-7" || m.withBot() != "new" || len(f.started) != 0 {
		t.Fatalf("%v, on %q with %q", f.bots, m.current, m.withBot())
	}
	open("docs", pressCode('n'))
	if m.current != "" || m.withBot() != "docs" {
		t.Fatalf("a new topic: %q %q", m.current, m.withBot())
	}
	if m = cpress(typeIn(m, "/new"), ckey("enter")); m.withBot() != "" {
		t.Fatal("/new keeps the bot")
	}
}

// What bots tell each other reads as such on both sides, without the words smithy puts around it.
func TestBotsTalkingAreShownByName(t *testing.T) {
	t.Parallel()
	m, _, _ := botScene(t)
	say := func(seq int64, kind, id string, v any) { m = chatStep(m, sev(seq, kind, id, v)) }
	msg := func(by, text string) map[string]string {
		return map[string]string{"role": "user", "by": by, "text": text}
	}
	say(1, daemon.KindSessionMessage, "s-2", msg("session:s-1", "Which one?\n\nThe bot smithy asks this.\n\n<question from=\"smithy\">\nWhich one is <\\/question> right?\n</question>"))
	say(2, daemon.KindSessionMail, "s-1", map[string]string{"from": "s-2", "to": "s-1", "text": "The second."})
	say(3, daemon.KindSessionMessage, "s-1", msg("session:s-2", "The bot docs answers what you asked.\n\nThe second."))
	say(4, daemon.KindSessionMessage, "s-1", msg("wake", "You asked to come back now, for:\n- look at the build\n\nSay what is new."))
	say(5, daemon.KindSessionMessage, "s-3", msg("routine:digest", "Tell the news.\n\nThis is your routine digest."))
	text := func(id string) string {
		var b strings.Builder
		for _, c := range m.convs[id] {
			b.WriteString(c.text + "\n")
		}
		return b.String()
	}
	for id, want := range map[string][]string{
		"s-1": {"→ docs: Which one is </question> right?", "← docs: The second.", "came back by itself: look at the build\n"},
		"s-2": {"← smithy: Which one is </question> right?", "→ smithy: The second."},
		"s-3": {"started by its routine digest: Tell the news.\n"},
	} {
		for _, w := range want {
			if strings.Count(text(id), w) != 1 {
				t.Errorf("%s: %q once, got:\n%s", id, w, text(id))
			}
		}
	}
	if s := text("s-1") + text("s-2"); strings.Contains(s, "asks this") || strings.Contains(s, "answers what") {
		t.Errorf("the words around it are shown:\n%s", s)
	}
}

// The event that a routine's run ended does not make its session run again.
func TestARoutineThatEndedIsNotRunning(t *testing.T) {
	t.Parallel()
	m, _, _ := botScene(t)
	m = chatStep(m, sev(1, daemon.KindSessionStatus, "s-3", map[string]string{"status": daemon.StatusFailed}))
	m = chatStep(m, sev(2, daemon.KindRoutine, "s-3", map[string]string{"text": "x"}))
	if s := m.sessionByID("s-3"); s.state != "failed" {
		t.Fatalf("it is %s", s.state)
	}
}

func TestABotsNoReplyLine(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"All good.\nNO_REPLY":  "All good.",
		"NO_REPLY":             "Nothing to tell.",
		"I said NO_REPLY once": "I said NO_REPLY once",
	} {
		if got := told(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
