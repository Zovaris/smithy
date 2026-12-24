package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func call(name, args string, failed bool) ToolEvent {
	return ToolEvent{Name: name, Args: json.RawMessage(args), IsError: failed}
}

func server(t *testing.T, l api.ToolList, name string) api.ToolServer {
	t.Helper()
	i := slices.IndexFunc(l.Servers, func(s api.ToolServer) bool { return s.Name == name })
	if i < 0 {
		t.Fatalf("no server %s in %+v", name, l.Servers)
	}
	return l.Servers[i]
}

func tool(t *testing.T, s api.ToolServer, name string) api.ToolInfo {
	t.Helper()
	i := slices.IndexFunc(s.Tools, func(x api.ToolInfo) bool { return x.Name == name })
	if i < 0 {
		t.Fatalf("no tool %s in %s", name, s.Name)
	}
	return s.Tools[i]
}

func TestToolsAreCountedByServerAndDay(t *testing.T) {
	sv, url, _ := setupTest(t)
	now := time.Now()
	for _, x := range []struct {
		name   string
		failed bool
		ago    int
	}{
		{"mcp__smithy__ask", false, 0}, {"mcp__smithy__ask", true, 3}, {"Smithy_ask", false, 10}, {"ask", false, 40},
		{"mcp__docs__find", false, 1}, {"Docs_find", true, 1}, {"mcp__theirs__x", false, 1},
		{"read", false, 1}, {"Read", false, 1}, {"Bash", false, 1},
	} {
		sv.uses.add(call(x.name, `{}`, x.failed), now.AddDate(0, 0, -x.ago))
	}
	if err := config.ChangeMCPServer("docs", "add", config.MCPServer{Argv: []string{"/usr/bin/docs-mcp", "--token=hidden"}, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	code, l, raw := reply[api.ToolList](t, "GET", url+"/v1/tools", "")
	if code != 200 || strings.Contains(raw, "hidden") {
		t.Fatalf("GET /v1/tools: %d, or a server's arguments are in it", code)
	}
	ask := tool(t, server(t, l, "smithy"), "ask")
	if u := ask.Use; u.Calls7 != 2 || u.Failed7 != 1 || u.Calls30 != 3 || u.Failed30 != 1 || u.Total != 4 || u.Last == nil || now.Sub(*u.Last) > time.Minute {
		t.Fatalf("ask: %+v", u)
	}
	if !ask.Switch || !ask.Enabled || ask.About == "" || ask.Group == "" {
		t.Fatalf("ask: %+v", ask)
	}
	docs := server(t, l, "docs")
	if docs.Kind != "external" || docs.At != "docs-mcp" || docs.Use.Calls7 != 2 || docs.Use.Failed7 != 1 || !tool(t, docs, "find").Enabled {
		t.Fatalf("docs: %+v", docs)
	}
	if own := server(t, l, "theirs"); own.Kind != "own" || own.Switch || own.Use.Calls7 != 1 {
		t.Fatalf("a server the agent has by itself: %+v", own)
	}
	loop := server(t, l, "api")
	if r := tool(t, loop, "read"); r.Use.Total != 1 || r.Switch {
		t.Fatalf("read of an API agent, not Claude's Read: %+v", r)
	}
	if c := tool(t, loop, "run_code"); c.Enabled || !c.Switch {
		t.Fatalf("code mode: %+v", c)
	}
	if !slices.Contains(l.Silent, "codex") {
		t.Fatalf("silent: %v", l.Silent)
	}
}

func TestToolSwitches(t *testing.T) {
	_, url, _ := setupTest(t)
	for _, name := range []string{"memory_add", "merge", "run_code"} {
		on := name == "run_code"
		body, _ := json.Marshal(api.MCPChange{Kind: "tool", Action: "enable", Name: name, Enabled: on})
		if code, _, b := reply[any](t, "PUT", url+"/v1/mcp", string(body)); code != 200 {
			t.Fatalf("%s: %d %s", name, code, b)
		}
		_, l, _ := reply[api.ToolList](t, "GET", url+"/v1/tools", "")
		s := "smithy"
		if on {
			s = "api"
		}
		if got := tool(t, server(t, l, s), name).Enabled; got != on {
			t.Errorf("%s is %v", name, got)
		}
	}
}

func TestUsesSurviveARestart(t *testing.T) {
	sv, _, _ := setupTest(t)
	for _, e := range []ToolEvent{call("Skill", `{"skill":"smithy-kit:hush"}`, false), call("Read", `{"file_path":"/x/skills/hush/SKILL.md"}`, false), call("Read", `{"file_path":"/x/a.go"}`, false), call("Skill", `"nope"`, false)} {
		data, _ := json.Marshal(e)
		if _, err := sv.st.Append(store.Event{Kind: KindSessionTool, Session: "s-1", Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	again, err := New(sv.st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if u := again.uses.skill("hush"); u.Calls7 != 2 || u.Last == nil {
		t.Fatalf("hush after a restart: %+v", u)
	}
}

func putSkill(t *testing.T, dir, name, front string) {
	t.Helper()
	d := filepath.Join(dir, name)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "SKILL.md"), []byte("---\n"+front+"\n---\nThe text.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func skill(t *testing.T, l api.SkillList, name string) api.SkillInfo {
	t.Helper()
	i := slices.IndexFunc(l.Skills, func(s api.SkillInfo) bool { return s.Name == name })
	if i < 0 {
		t.Fatalf("no skill %s in %+v", name, l.Skills)
	}
	return l.Skills[i]
}

func TestSkillsListAndSwitch(t *testing.T) {
	sv, url, home := setupTest(t)
	t.Setenv("SMITHY_HOME", filepath.Join(home, ".smithy"))
	for _, d := range []string{".claude", ".codex", ".cursor"} {
		_ = os.MkdirAll(filepath.Join(home, d), 0o755)
	}
	proj := filepath.Join(home, "work", "shop")
	putSkill(t, filepath.Join(home, ".claude", "skills"), "hush", "name: hush\ndescription: >-\n  Says less\n  than before.\nother: x")
	putSkill(t, filepath.Join(home, ".agents", "skills"), "mine", "name: my-own\ndescription: Mine.")
	putSkill(t, filepath.Join(home, ".cursor", "skills"), "far", "name: far")
	putSkill(t, filepath.Join(home, ".smithy", "skills"), "kept", "name: kept")
	putSkill(t, filepath.Join(proj, ".claude", "skills"), "till", "name: till")
	if err := saveProjects(ProjectList{Projects: []Project{{Dir: proj}}}); err != nil {
		t.Fatal(err)
	}
	sv.uses.add(call("Skill", `{"skill":"my-own"}`, false), time.Now())
	before, _ := os.ReadFile(filepath.Join(home, ".agents", "skills", "mine", "SKILL.md"))

	_, l, _ := reply[api.SkillList](t, "GET", url+"/v1/skills", "")
	hush, mine, far, kept, till := skill(t, l, "hush"), skill(t, l, "mine"), skill(t, l, "far"), skill(t, l, "kept"), skill(t, l, "till")
	if hush.From != "smithy" || hush.About != "Says less than before." || !hush.On || !hush.Switch || !slices.Equal(hush.Agents, []string{"claude"}) {
		t.Errorf("hush: %+v", hush)
	}
	if mine.From != "user" || !slices.Equal(mine.Agents, []string{"codex"}) || !slices.Equal(mine.Fixed, []string{"cursor"}) || !mine.Switch || mine.Use.Calls7 != 1 {
		t.Errorf("mine: %+v", mine)
	}
	if far.Switch || far.On || !slices.Equal(far.Fixed, []string{"cursor"}) {
		t.Errorf("cursor cannot be told, so far has no switch: %+v", far)
	}
	if kept.On || !kept.Switch || len(kept.Agents) != 0 {
		t.Errorf("kept is in no agent's folder yet: %+v", kept)
	}
	if till.From != "project" || !slices.Equal(till.Projects, []string{proj}) || !till.On {
		t.Errorf("till: %+v", till)
	}
	if slices.Contains(l.Missing, "hush") || !slices.Contains(l.Missing, "warden") {
		t.Errorf("missing: %v", l.Missing)
	}

	_, l, _ = reply[api.SkillList](t, "PUT", url+"/v1/skills/mine", `{"on":false}`)
	if skill(t, l, "mine").On || !slices.Equal(agents.SkillsOff(), []string{"mine", "my-own"}) {
		t.Fatalf("off: %+v %v", skill(t, l, "mine"), agents.SkillsOff())
	}
	_, l, _ = reply[api.SkillList](t, "PUT", url+"/v1/skills/mine", `{"on":true}`)
	if !skill(t, l, "mine").On || len(agents.SkillsOff()) != 0 {
		t.Fatalf("on again: %+v %v", skill(t, l, "mine"), agents.SkillsOff())
	}
	_, l, _ = reply[api.SkillList](t, "PUT", url+"/v1/skills/kept", `{"on":true}`)
	if k := skill(t, l, "kept"); !k.On || !k.Every || !slices.Equal(k.Agents, []string{"claude", "codex"}) {
		t.Fatalf("on for a skill no agent has hands it to them: %+v", k)
	}
	_, l, _ = reply[api.SkillList](t, "PUT", url+"/v1/skills/kept", `{"every":false}`)
	if k := skill(t, l, "kept"); k.On || k.Every {
		t.Fatalf("no longer handed over: %+v", k)
	}
	for body, name := range map[string]string{`{"on":false}`: "far", `{"every":true}`: "till"} {
		if code, _, b := reply[any](t, "PUT", url+"/v1/skills/"+name, body); code != 409 {
			t.Errorf("%s %s: %d %s", name, body, code, b)
		}
	}
	if after, _ := os.ReadFile(filepath.Join(home, ".agents", "skills", "mine", "SKILL.md")); string(after) != string(before) {
		t.Fatal("a skill file was changed")
	}
	if code, x, _ := reply[api.SkillText](t, "GET", url+"/v1/skills/mine", ""); code != 200 || x.Text != string(before) {
		t.Fatalf("read: %d %+v", code, x)
	}
	for _, name := range []string{"nope", "..%2F..%2Fetc"} {
		if code, _, _ := reply[any](t, "GET", url+"/v1/skills/"+name, ""); code != 404 {
			t.Errorf("read %s: %d", name, code)
		}
	}
}
