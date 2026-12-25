package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func withRoster(t *testing.T, raw string) {
	t.Helper()
	f := filepath.Join(t.TempDir(), "config.json")
	if raw != "" {
		os.WriteFile(f, []byte(`{"roster":`+raw+`}`), 0o600)
	}
	t.Setenv("SMITHY_CONFIG", f)
	t.Chdir(t.TempDir())
	old := harnessInstalled
	harnessInstalled = func(string) bool { return true }
	t.Cleanup(func() { harnessInstalled = old })
}

const testRoster = `{"models":[
 {"id":"opencode:deepseek/deepseek-chat","tier":"cheap","roles":["build","explore"]},
 {"id":"claude:anthropic/sonnet","tier":"mid","roles":["build","review"]},
 {"id":"codex:openai/gpt-5","tier":"strong","roles":["review","build","decide"]}]}`

func TestRoutePrintsRoleTierAndRosterModel(t *testing.T) {
	withRoster(t, testRoster)
	c, out := routeOut(t, "--text", "fix a typo in README")
	if c != 0 || !strings.HasPrefix(out, "cheap opencode:deepseek/deepseek-chat ") || !strings.Contains(out, "role build") {
		t.Errorf("cheap build = %d %q", c, out)
	}
	_, out = routeOut(t, "--agent", "reviewer", "--text", "fix a typo", "--speed", "fast", "--batch")
	if !strings.HasPrefix(out, "mid claude:anthropic/sonnet ") || !strings.Contains(out, "role review") {
		t.Errorf("batch reviewer = %q", out)
	}
	_, out = routeOut(t, "--text", "fix auth redirect", "--json")
	var j struct {
		Tier, Role, MinTier string
		Model               *string
	}
	json.Unmarshal([]byte(out), &j)
	if j.Role != "build" || j.Tier != "strong" || j.Model == nil || *j.Model != "codex:openai/gpt-5" {
		t.Errorf("json = %s", out)
	}
	_, out = routeOut(t, "--role", "docs", "--text", "write the guide")
	if !strings.HasPrefix(out, "cheap - ") || !strings.Contains(out, "ask the user once") {
		t.Errorf("no match = %q", out)
	}
	if c, _ := routeOut(t, "--role", "ghost", "--text", "x"); c != 2 {
		t.Errorf("unknown role exit %d", c)
	}
}

func TestRouteWithoutRosterNamesNoModel(t *testing.T) {
	withRoster(t, "")
	c, out := routeOut(t, "--text", "fix a typo in README")
	if c != 0 || !strings.HasPrefix(out, "cheap - ") || !strings.Contains(out, "no roster: ask the user once") {
		t.Errorf("no roster = %d %q", c, out)
	}
}

func TestRosterPlanWalksFallbackAndLogsSession(t *testing.T) {
	withRoster(t, `{"models":[
 {"id":"claude:anthropic/opus","tier":"strong","roles":["build"],"fallback":["codex:openai/gpt-5#low"]},
 {"id":"codex:openai/gpt-5#low","tier":"strong","roles":["review"]}]}`)
	plan, note, err := rosterPlan("build", "mid", nil)
	if err != nil || len(plan) != 2 || plan[0].ID != "claude:anthropic/opus" || plan[1].Effort != "low" || !strings.Contains(note, "picked") {
		t.Fatalf("plan = %+v %q %v", plan, note, err)
	}
	plan, note, err = rosterPlan("docs", "cheap", nil)
	if err != nil || len(plan) != 0 || !strings.Contains(note, "session model") {
		t.Errorf("nobody to ask = %+v %q %v", plan, note, err)
	}
	asked := 0
	plan, _, err = rosterPlan("docs", "cheap", func(q string) string { asked++; return "pi:openai/gpt-mini" })
	if err != nil || asked != 1 || len(plan) != 1 || plan[0].ID != "pi:openai/gpt-mini" {
		t.Fatalf("asked = %d %+v %v", asked, plan, err)
	}
	if plan, _, _ = rosterPlan("docs", "cheap", func(string) string { t.Error("asked twice"); return "" }); len(plan) != 1 {
		t.Errorf("answer not saved: %+v", plan)
	}
}

func TestTierRole(t *testing.T) {
	for in, want := range map[string][2]string{"decide": {"decide", "top"}, "main": {"orchestrate", "strong"}, "review": {"review", "cheap"}} {
		r, tier := rosterRole(in, "")
		if r != want[0] || tier != want[1] {
			t.Errorf("%s = %s %s", in, r, tier)
		}
	}
	if r, tier := rosterRole("review", "mid"); r != "review" || tier != "mid" {
		t.Errorf("tier from --model: %s %s", r, tier)
	}
}

func TestRouteDecideIsTop(t *testing.T) {
	withRoster(t, testRoster)
	c, out := routeOut(t, "--role", "decide", "--text", "fix a typo in README")
	if c != 0 || !strings.HasPrefix(out, "top codex:openai/gpt-5 ") || !strings.Contains(out, "no top model: fell back to strong") {
		t.Errorf("decide = %d %q", c, out)
	}
}

func TestRunModelWalksTheEntrysFallback(t *testing.T) {
	p, home := roleSetup(t, "main", "codex")
	os.WriteFile(filepath.Join(home, "config.json"), []byte(`{"kit":{"mcp":"false"},"roster":{"models":[
 {"id":"claude:anthropic/opus","tier":"strong","roles":["build"],"fallback":["codex:openai/gpt-5"]},
 {"id":"codex:openai/gpt-5","tier":"strong","roles":["build"]}]}}`), 0o600)
	var tries []string
	rc, out, _ := capture(t, func() int {
		return RunModelChain(Options{Cwd: t.TempDir(), PromptFile: p, ReadOnly: true}, "claude:anthropic/opus", func(s string) { tries = append(tries, s) })
	})
	if rc != 0 || !strings.Contains(out, "codex answered") {
		t.Fatalf("rc %d out %q", rc, out)
	}
	if len(tries) != 2 || !strings.Contains(tries[0], "claude:anthropic/opus") || !strings.Contains(tries[0], "usage limit") || !strings.Contains(tries[1], "codex:openai/gpt-5") {
		t.Errorf("tries = %q", tries)
	}
}

// A --bg run starts again under a supervisor, which has to end on the model the first one picked.
func TestBackgroundRunKeepsTheAskedModel(t *testing.T) {
	for _, args := range [][]string{
		{"--role", "build", "--model", "strong"},
		{"--model", "strong"},
		{"--model", "codex:openai/gpt-5"},
		{"--role", "build", "--model", "codex:openai/gpt-5"},
	} {
		p, home := roleSetup(t, "main", "codex")
		os.WriteFile(filepath.Join(home, "config.json"), []byte(`{"kit":{"mcp":"false"},"roster":{"models":[
 {"id":"claude:anthropic/haiku","tier":"cheap","roles":["build"]},
 {"id":"codex:openai/gpt-5","tier":"strong","roles":["build"]}]}}`), 0o600)
		t.Setenv("SMITHY_TEST_AGENT_MAIN", "1")
		log := filepath.Join(t.TempDir(), "run.log")
		if rc, _, errOut := capture(t, func() int { return AgentMain(append(append([]string{"--bg", "--log", log}, args...), p)) }); rc != 0 {
			t.Fatalf("%q: rc %d %s", args, rc, errOut)
		}
		got := ""
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end) && !strings.Contains(got, "answered"); time.Sleep(50 * time.Millisecond) {
			b, _ := os.ReadFile(log)
			got = string(b)
		}
		if !strings.Contains(got, "codex answered") {
			t.Errorf("%q ran %q, want codex", args, got)
		}
	}
}
