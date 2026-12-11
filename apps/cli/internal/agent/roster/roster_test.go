package roster

import (
	"fmt"
	"strings"
	"testing"
)

func src(m map[string]string) Source {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestValidateRejectsBadTierFieldAndID(t *testing.T) {
	t.Parallel()
	ok := `{"limits":{"max_depth":3,"max_running":20},"models":[{"id":"opencode:deepseek/deepseek-chat","tier":"cheap","roles":["build"]},{"id":"codex:openai/gpt-5#high","tier":"strong","roles":["review"],"fallback":["opencode:deepseek/deepseek-chat"]}],"roles":{"triage":{"spawn":["explore"],"about":"sorts issues"}}}`
	if err := Validate(ok); err != nil {
		t.Fatalf("valid roster rejected: %v", err)
	}
	for name, bad := range map[string]string{
		"tier":          `{"models":[{"id":"claude:anthropic/opus","tier":"judge","roles":["build"]}]}`,
		"field":         `{"models":[{"id":"claude:anthropic/opus","tier":"strong","roles":["build"],"price":3}]}`,
		"top field":     `{"budget":3}`,
		"id no slash":   `{"models":[{"id":"claude:opus","tier":"strong","roles":["build"]}]}`,
		"id no harness": `{"models":[{"id":"anthropic/opus","tier":"strong","roles":["build"]}]}`,
		"id effort":     `{"models":[{"id":"claude:anthropic/opus#","tier":"strong","roles":["build"]}]}`,
		"unknown role":  `{"models":[{"id":"claude:anthropic/opus","tier":"strong","roles":["nope"]}]}`,
		"dup id":        `{"models":[{"id":"claude:anthropic/opus","tier":"strong"},{"id":"claude:anthropic/opus","tier":"mid"}]}`,
		"fallback":      `{"models":[{"id":"claude:anthropic/opus","tier":"strong","fallback":["codex:openai/gpt-5"]}]}`,
		"spawn role":    `{"roles":{"triage":{"spawn":["ghost"]}}}`,
		"role name":     `{"roles":{"Bad Name":{}}}`,
		"depth":         `{"limits":{"max_depth":0}}`,
		"depth six":     `{"limits":{"max_depth":6}}`,
		"not json":      `[1]`,
	} {
		if err := Validate(bad); err == nil {
			t.Errorf("%s: accepted %s", name, bad)
		}
	}
}

func TestParseID(t *testing.T) {
	t.Parallel()
	e, err := ParseID("opencode:deepseek/deepseek-chat#low")
	if err != nil || e.Harness != "opencode" || e.Provider != "deepseek" || e.Model != "deepseek-chat" || e.Effort != "low" {
		t.Fatalf("%+v %v", e, err)
	}
	if e.CLIModel() != "deepseek/deepseek-chat" {
		t.Errorf("opencode takes provider/model: %q", e.CLIModel())
	}
	c, _ := ParseID("claude:anthropic/claude-haiku-5-5")
	if c.CLIModel() != "claude-haiku-5-5" {
		t.Errorf("claude takes the model alone: %q", c.CLIModel())
	}
}

func TestBuiltInRolesWithoutConfig(t *testing.T) {
	t.Parallel()
	r, err := Load(src(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range BuiltIns {
		if _, ok := r.Roles[n]; !ok {
			t.Errorf("built-in %s missing", n)
		}
	}
	if r.Present || r.Limits.MaxDepth != 3 {
		t.Errorf("empty config: %+v", r)
	}
	if !contains(r.Roles[Orchestrate].Spawn, Build) {
		t.Errorf("orchestrate must spawn build: %v", r.Roles[Orchestrate].Spawn)
	}
}

func TestCustomRolesEditAndRemove(t *testing.T) {
	t.Parallel()
	r, _ := Load(src(nil))
	if err := r.SetRole("triage", Role{Spawn: []string{Explore}, About: "sorts issues"}); err != nil {
		t.Fatal(err)
	}
	if err := r.SetRole(Review, Role{Spawn: nil, About: "edited"}); err != nil {
		t.Fatalf("built-in edit: %v", err)
	}
	if err := r.RemoveRole(Review); err == nil {
		t.Error("removed a built-in")
	}
	if err := r.RemoveRole("triage"); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Roles["triage"]; ok {
		t.Error("triage still there")
	}
	r.Models = append(r.Models, Entry{ID: "claude:anthropic/opus", Tier: Strong, Roles: []string{"triage2"}})
	_ = r.SetRole("triage2", Role{})
	if err := r.RemoveRole("triage2"); err == nil {
		t.Error("removed a role a model still uses")
	}
	b, _ := r.JSON()
	if err := Validate(string(b)); err != nil {
		t.Errorf("round trip: %v\n%s", err, b)
	}
	back, err := Load(src(map[string]string{"roster": string(b)}))
	if err != nil || back.Roles[Review].About != "edited" {
		t.Errorf("edited built-in lost: %+v %v", back.Roles[Review], err)
	}
}

func TestResolveCheapestTierFirstThenRosterOrder(t *testing.T) {
	t.Parallel()
	raw := `{"models":[
	 {"id":"codex:openai/gpt-5","tier":"strong","roles":["build","review"]},
	 {"id":"claude:anthropic/sonnet","tier":"mid","roles":["build"]},
	 {"id":"opencode:deepseek/deepseek-chat","tier":"cheap","roles":["build"]},
	 {"id":"pi:openai/gpt-mini","tier":"cheap","roles":["build"]}]}`
	r, err := Load(src(map[string]string{"roster": raw}))
	if err != nil {
		t.Fatal(err)
	}
	all := func(string) bool { return true }
	e, why, err := Resolve(r, Build, Cheap, all)
	if err != nil || e.ID != "opencode:deepseek/deepseek-chat" {
		t.Fatalf("cheap build = %v %v", e.ID, err)
	}
	if !strings.Contains(strings.Join(why, ";"), "build") {
		t.Errorf("reasons name the role: %v", why)
	}
	if e, _, _ := Resolve(r, Build, Mid, all); e.ID != "claude:anthropic/sonnet" {
		t.Errorf("mid build = %s", e.ID)
	}
	if e, _, _ := Resolve(r, Review, Cheap, all); e.ID != "codex:openai/gpt-5" {
		t.Errorf("review = %s", e.ID)
	}
	noOpencode := func(h string) bool { return h != "opencode" }
	e, why, _ = Resolve(r, Build, Cheap, noOpencode)
	if e.ID != "pi:openai/gpt-mini" || !strings.Contains(strings.Join(why, ";"), "not installed") {
		t.Errorf("skip uninstalled: %s %v", e.ID, why)
	}
	if _, _, err := Resolve(r, Docs, Cheap, all); err == nil {
		t.Error("no docs entry must be an error")
	}
}

func TestResolveDecideFallsBackToStrong(t *testing.T) {
	t.Parallel()
	r, _ := Load(src(map[string]string{"roster": `{"models":[{"id":"claude:anthropic/sonnet","tier":"mid","roles":["build"]},{"id":"claude:anthropic/opus","tier":"strong","roles":["build"]}]}`}))
	e, why, err := ResolveDecide(r, func(string) bool { return true })
	if err != nil || e.ID != "claude:anthropic/opus" || !strings.Contains(strings.Join(why, ";"), "strong") {
		t.Errorf("decide fallback = %s %v %v", e.ID, why, err)
	}
}

func TestChainWalksFallback(t *testing.T) {
	t.Parallel()
	r, _ := Load(src(map[string]string{"roster": `{"models":[
	 {"id":"claude:anthropic/opus","tier":"strong","roles":["build"],"fallback":["codex:openai/gpt-5","pi:x/y"]},
	 {"id":"codex:openai/gpt-5","tier":"strong","roles":["review"]},
	 {"id":"pi:x/y","tier":"mid"}]}`}))
	c := r.Chain(r.Models[0], Build)
	if len(c) != 3 || c[1].ID != "codex:openai/gpt-5" || c[2].ID != "pi:x/y" {
		t.Errorf("chain = %v", c)
	}
}

func TestDepthRange(t *testing.T) {
	t.Parallel()
	for d := 1; d <= 5; d++ {
		if err := Validate(fmt.Sprintf(`{"limits":{"max_depth":%d,"max_running":5}}`, d)); err != nil {
			t.Errorf("depth %d refused: %v", d, err)
		}
	}
	for _, d := range []int{0, 6, 10} {
		err := Validate(fmt.Sprintf(`{"limits":{"max_depth":%d,"max_running":5}}`, d))
		if err == nil || !strings.Contains(err.Error(), "1-5") {
			t.Errorf("depth %d: want a 1-5 refusal, got %v", d, err)
		}
	}
}
