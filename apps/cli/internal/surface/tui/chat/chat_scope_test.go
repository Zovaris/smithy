package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/stats"
)

type scopeStats struct {
	fakeSettings
	asked []string
}

func (f *scopeStats) Stats(ctx context.Context, _ stats.Period) (stats.Report, error) {
	f.asked = append(f.asked, api.ProjectOf(ctx))
	return stats.Build(stats.Demo(time.Date(2026, 11, 23, 15, 0, 0, 0, time.UTC))), nil
}

func (f *scopeStats) Usage(ctx context.Context, _ string) (events.Report, error) {
	f.asked = append(f.asked, api.ProjectOf(ctx))
	return events.Report{}, nil
}

func scopeScene() chatView {
	m := newChatTest(0)
	m.width, m.height = 160, 44
	m.dir, m.root, m.projDir = "/w/codes/a", "/w/codes/a", "/w/codes/a"
	return m
}

func TestStatsDefaultsToThisProjectAndAToggles(t *testing.T) {
	t.Parallel()
	f := &scopeStats{}
	m := scopeScene()
	m.cfg = f
	m = cmdIn(m, "/stats")
	if len(f.asked) != 1 || f.asked[0] != "/w/codes/a" {
		t.Fatalf("stats asks for this project: %v", f.asked)
	}
	if out := screen(m); !strings.Contains(out, "this project · a") || !strings.Contains(out, "A all projects") {
		t.Errorf("the header names the scope:\n%s", out)
	}
	m = cpress(m, ckey("A"))
	if len(f.asked) != 2 || f.asked[1] != "" || !m.allProj {
		t.Fatalf("A reloads over every project: %v", f.asked)
	}
	if out := screen(m); !strings.Contains(out, "all projects") || !strings.Contains(out, "A this project") {
		t.Errorf("the header says all projects:\n%s", out)
	}
}

func TestUsageIsGlobalWithAProjectFilter(t *testing.T) {
	t.Parallel()
	f := &scopeStats{}
	m := scopeScene()
	m.cfg = f
	m = cmdIn(m, "/usage")
	if len(f.asked) == 0 || f.asked[0] != "" {
		t.Fatalf("usage starts over every project: %v", f.asked)
	}
	if out := screen(m); !strings.Contains(out, "all projects") {
		t.Errorf("usage header names its scope:\n%s", out)
	}
	m = cpress(m, ckey("A"))
	if f.asked[len(f.asked)-1] != "/w/codes/a" {
		t.Fatalf("A narrows usage to this project: %v", f.asked)
	}
	if m.allProj {
		t.Error("the usage filter leaves the shared scope alone")
	}
}

func TestBoardDefaultsToThisProjectAndAToggles(t *testing.T) {
	t.Parallel()
	f, _ := boardFixture(t)
	m := scopeScene()
	m.board = f
	m = cmdIn(m, "/board")
	if len(f.project) != 1 || f.project[0] != "/w/codes/a" {
		t.Fatalf("board reads this project: %v", f.project)
	}
	m = cpress(m, ckey("A"))
	if len(f.project) != 2 || f.project[1] != api.AllProjects {
		t.Fatalf("A reads every project's board: %v", f.project)
	}
	if !strings.Contains(screen(m), "all projects") {
		t.Errorf("board header:\n%s", screen(m))
	}
}

func TestDecisionsPutThisProjectFirst(t *testing.T) {
	t.Parallel()
	m := scopeScene()
	m.sessions = []chatSession{{id: "far", dir: "/w/other"}, {id: "near", dir: "/w/codes/a"}}
	m.setPending([]api.Decision{{ID: "d1", Session: "far", Question: "Far?"}, {ID: "d2", Session: "near", Question: "Near?"}})
	m = cmdIn(m, "/decisions")
	out := screen(m)
	if !strings.Contains(out, "Near?") || !strings.Contains(out, "this project") || !strings.Contains(out, "1 in other projects") {
		t.Errorf("decisions open on this project's first and say what else waits:\n%s", out)
	}
}

func TestHomeFoldsOtherProjectsBehindA(t *testing.T) {
	t.Parallel()
	m := scopeScene()
	now := time.Now()
	m.sessions = []chatSession{{id: "s1", dir: "/w/codes/a", title: "near one", since: now}, {id: "s2", dir: "/w/other", title: "far one", since: now.Add(time.Minute)}}
	out := screen(m)
	if !strings.Contains(out, "Near one") || strings.Contains(out, "Far one") || !strings.Contains(out, "1 in other projects") {
		t.Fatalf("home shows this project's sessions and folds the rest:\n%s", out)
	}
	m = typeIn(m, "a")
	m = cpress(m, ckey("enter"))
	if out := screen(m); !strings.Contains(out, "Far one") || m.current != "" {
		t.Fatalf("a then enter unfolds them without starting a session:\n%s", out)
	}
}
