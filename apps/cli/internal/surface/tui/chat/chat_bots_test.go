package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

func (f *fakeFlows) Bots(context.Context) (api.BotList, error) { return f.bots, nil }

func TestBotsPanel(t *testing.T) {
	t.Parallel()
	next := time.Date(2026, 12, 3, 9, 0, 0, 0, time.Local)
	f := &fakeFlows{sl: scheduledFake().sl, bots: api.BotList{Dir: "/home/me/.smithy/bots", Bots: []api.BotInfo{
		{Name: "smithy", About: "Talks and builds.", State: "needs_you", Ours: true, Merges: "auto", Channels: []api.BotChannel{{Name: "talk", App: "discord"}},
			Waiting:  []api.Decision{{ID: "a", Session: "s-1"}},
			Sessions: []api.Session{{ID: "s-1", Title: "Add a dark mode", Status: "done"}},
			Routines: []workflow.TaskInfo{{SchedInfo: workflow.SchedInfo{Schedule: workflow.Schedule{Name: "digest"}, Enabled: true, Next: &next}, Every: "daily at 09:00 (America/Bogota)"}}},
		{Name: "ops", State: "off", Error: `it does not know "speed"`, Merges: "manual"},
	}}}
	m := newChatTest(0)
	m.width, m.height = 160, 48
	m.flows = f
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
	has("smithy", "Talks and builds.", "#talk", "1 routine", "needs you", "speed", "off", "/home/me/.smithy/bots")
	m = cpress(m, ckey("enter"))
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
