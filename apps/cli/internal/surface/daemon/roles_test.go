package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roles"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

// limitAgent stands in for smithy agent: codex hits its usage limit, any other CLI answers.
const limitAgent = `#!/bin/sh
while [ "$1" != --log ]; do shift; done
log="$2"
if [ "$AGENT_CLI" = codex ]; then
  echo "ERROR: You've hit your usage limit. Try again later." > "$log"
  echo 'smithy agent: exit status 1' >&2
  exit 1
fi
printf 'answer from %s %s provider=%s' "$AGENT_CLI" "$AGENT_MODEL" "$SMITHY_PROVIDER" > "$log"
`

func limitRunner(t *testing.T, chain string) (*cliRunner, *[]string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script stand-in")
	}
	exe := filepath.Join(t.TempDir(), "smithy")
	testkit.Exe(exe, limitAgent)
	c, err := roles.ParseChain(chain)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cli, _ := roles.Resolve(c[0], func(string) (string, bool) { return "", false })
	r := &cliRunner{exe: exe, agent: cli, model: c[0].Model, dir: dir, sdir: dir}
	var notes []string
	r.SetRole("main", c, 0, func(agent, model, provider, note string) {
		notes = append(notes, agent+"|"+model+"|"+provider+"|"+note)
	})
	return r, &notes
}

func TestCLIRunnerFallsBackOnALimit(t *testing.T) {
	r, notes := limitRunner(t, "codex:gpt-x,acp:agy")
	reply, err := r.Turn(context.Background(), "hi", nil, &recEmit{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reply, "answer from agy") {
		t.Errorf("reply = %q", reply)
	}
	if len(*notes) != 1 || (*notes)[0] != "acp:agy|||codex usage limit → using acp:agy (role main)" {
		t.Errorf("notes = %q", *notes)
	}
	if r.agent != "acp:agy" {
		t.Errorf("the next turns stay on the fallback, agent = %q", r.agent)
	}
}

func TestCLIRunnerNamesEveryEntryWhenAllFail(t *testing.T) {
	r, _ := limitRunner(t, "codex:a,codex:b")
	_, err := r.Turn(context.Background(), "hi", nil, &recEmit{})
	if err == nil || err.Error() != "role main: every entry failed: codex:a (usage limit), codex:b (usage limit)" {
		t.Errorf("err = %v", err)
	}
}

func TestCLIRunnerFakeLimitSkipsTheEntry(t *testing.T) {
	r, notes := limitRunner(t, "claude:opus,acp:agy")
	t.Setenv(roles.FakeEnv, "claude")
	reply, err := r.Turn(context.Background(), "hi", nil, &recEmit{})
	if err != nil || !strings.Contains(reply, "answer from agy") || len(*notes) != 1 || !strings.Contains((*notes)[0], "claude usage limit (fake) → using acp:agy") {
		t.Fatalf("reply=%q err=%v notes=%q", reply, err, *notes)
	}
}

func TestCLIRunnerSideSkipsAnAgentThatCannotAnswer(t *testing.T) {
	r, notes := limitRunner(t, "pi:x,opencode:y")
	_, err := r.Side(context.Background(), "hi", &recEmit{})
	if err != nil || r.agent != "opencode" || len(*notes) != 1 || !strings.Contains((*notes)[0], "pi cannot answer side questions → using opencode:y") {
		t.Fatalf("agent=%q err=%v notes=%q", r.agent, err, *notes)
	}
}

type roleFake struct {
	fakeRunner
	onSwitch func(agent, model, provider, note string)
}

func (f *roleFake) SetRole(_ string, c []roles.Entry, _ int, on func(agent, model, provider, note string)) {
	f.onSwitch = on
}

func (f *roleFake) Turn(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) {
	if f.onSwitch != nil {
		f.onSwitch("codex", "gpt-x", "", "claude usage limit → using codex:gpt-x (role main)")
	}
	return "ok", nil
}

func TestMainRoleStartsSessionsAndRecordsAFallback(t *testing.T) {
	sv, url, _ := sessionTest(t, nil)
	cfg := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(cfg, []byte(`{"roles":{"main":"claude:opus,codex:gpt-x"},"session":{"agent":"pi"}}`), 0o600)
	t.Setenv("SMITHY_CONFIG", cfg)
	var made []string
	sv.Runners = func(agent, model, dir, sdir string) (Runner, error) {
		made = append(made, agent+":"+model)
		return &roleFake{}, nil
	}
	code, m := post(t, url+"/v1/sessions", `{"dir":"`+t.TempDir()+`","message":"hi"}`)
	if code != 201 {
		t.Fatalf("start: %d %v", code, m)
	}
	id := m["id"].(string)
	if len(made) != 1 || made[0] != "claude:opus" {
		t.Errorf("roles.main's primary starts the session (over session.agent), made %v", made)
	}
	s := waitStatus(t, sv, id, StatusDone)
	if s.Agent != "codex" || s.Model != "gpt-x" || s.Role != "main" {
		t.Errorf("session after the fallback = %+v", s)
	}
	evs, _ := sv.st.Since(0)
	var notice bool
	for _, e := range evs {
		if e.Session == id && e.Kind == KindSessionNotice {
			var d map[string]string
			json.Unmarshal(e.Data, &d)
			notice = d["text"] == "claude usage limit → using codex:gpt-x (role main)" && d["fallback"] == "true"
		}
	}
	if !notice {
		t.Errorf("no fallback notice in the transcript: %v", kinds(t, sv, id))
	}
	code, m = post(t, url+"/v1/sessions", `{"agent":"pi","dir":"`+t.TempDir()+`"}`)
	if code != 201 || m["role"] != nil {
		t.Errorf("a session started with a named agent follows no role: %d %v", code, m)
	}
}

func TestBtwChain(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	cfg := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	s := Session{Agent: "claude", Model: "opus"}
	for conf, want := range map[string]string{
		`{}`:                                   "claude:opus",
		`{"btw":{"model":"codex:gpt-5-mini"}}`: "codex:gpt-5-mini",
		`{"roles":{"btw":"pi:x,session"},"btw":{"model":"codex:gpt-5-mini"}}`: "pi:x,claude:opus",
	} {
		os.WriteFile(cfg, []byte(conf), 0o600)
		if got := roles.Format(btwChain(s)); got != want {
			t.Errorf("%s: btw chain = %q, want %q", conf, got, want)
		}
	}
	os.WriteFile(cfg, []byte(`{"roles":{"btw":"session"}}`), 0o600)
	if got := roles.Format(btwChain(Session{Agent: "claude", Model: "opus", Provider: "mygw"})); got != "mygw:opus" {
		t.Errorf("session on a provider stays on it: %q", got)
	}
}

func TestBtwFallsBackAlongItsChain(t *testing.T) {
	sv, url, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) { return "ok", nil })
	cfg := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(cfg, []byte(`{"roles":{"btw":"codex:gpt-x,acp:agy,claude:haiku"}}`), 0o600)
	t.Setenv("SMITHY_CONFIG", cfg)
	code, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`","message":"hi"}`)
	if code != 201 {
		t.Fatal(code)
	}
	id := m["id"].(string)
	waitStatus(t, sv, id, StatusDone)
	r, _ := limitRunner(t, "codex:gpt-x")
	sv.Runners = func(agent, model, dir, sdir string) (Runner, error) {
		return &cliRunner{exe: r.exe, agent: agent, model: model, dir: dir, sdir: sdir}, nil
	}
	a, err := sv.Btw(id, "what now?", nil, true)
	if err != nil || a.Error != "" || a.Model != "haiku" {
		t.Fatalf("answer = %+v %v", a, err)
	}
	if !strings.Contains(strings.Join(kinds(t, sv, id), " "), KindSessionNotice) {
		t.Error("the btw fallback is not noted in the session")
	}
}

func TestPickingTheDefaultMovesRolesMainPrimary(t *testing.T) {
	sv, url, _ := sessionTest(t, nil)
	cfg := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(cfg, []byte(`{"roles":{"main":"opencode:opencode/deepseek,codex:gpt-x"},"session":{"agent":"opencode"}}`), 0o600)
	t.Setenv("SMITHY_CONFIG", cfg)
	if err := sv.SetDefault("opencode", "opencode/muse"); err != nil {
		t.Fatal(err)
	}
	if a, m := sv.Defaults(); a != "opencode" || m != "opencode/muse" {
		t.Fatalf("defaults after the pick = %s %s", a, m)
	}
	var made []string
	sv.Runners = func(agent, model, dir, sdir string) (Runner, error) {
		made = append(made, agent+":"+model)
		return &roleFake{}, nil
	}
	if code, m := post(t, url+"/v1/sessions", `{"dir":"`+t.TempDir()+`","message":"hi"}`); code != 201 {
		t.Fatalf("start: %d %v", code, m)
	}
	if len(made) != 1 || made[0] != "opencode:opencode/muse" {
		t.Fatalf("the picked model starts the next session, made %v", made)
	}
	if c := mainChain(); len(c) != 2 || c[1].String() != "codex:gpt-x" {
		t.Fatalf("the fallbacks stay: %v", c)
	}
}

// staleMain is the maintainer's config from before #564: roles.main names DeepSeek while the
// later pick, session.agent/session.model, names Muse.
const staleMain = `{"roles":{"main":"opencode:opencode/deepseek-v4.1-flash-free,codex:gpt-x"},"session":{"agent":"opencode","model":"opencode/muse-ember-1.1-free"}}`

func TestDaemonStartMovesAStaleRolesMainToTheSessionPick(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(cfg, []byte(staleMain), 0o600)
	t.Setenv("SMITHY_CONFIG", cfg)
	var logs []string
	sv, url, _ := sessionTest(t, nil)
	sv.log = func(s string) { logs = append(logs, s) }
	sv.ReconcileDefault()
	if a, m := sv.Defaults(); a != "opencode" || m != "opencode/muse-ember-1.1-free" {
		t.Fatalf("defaults = %s %s, want the session pick", a, m)
	}
	if c := mainChain(); len(c) != 2 || c[0].String() != "opencode:opencode/muse-ember-1.1-free" || c[1].String() != "codex:gpt-x" {
		t.Fatalf("roles.main = %v", c)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "roles.main") {
		t.Errorf("the move is not logged: %v", logs)
	}
	var made []string
	sv.Runners = func(agent, model, dir, sdir string) (Runner, error) {
		made = append(made, agent+":"+model)
		return &roleFake{}, nil
	}
	if code, m := post(t, url+"/v1/sessions", `{"dir":"`+t.TempDir()+`","message":"hi"}`); code != 201 {
		t.Fatalf("start: %d %v", code, m)
	}
	if len(made) != 1 || made[0] != "opencode:opencode/muse-ember-1.1-free" {
		t.Fatalf("made %v", made)
	}
	logs = nil
	sv.ReconcileDefault()
	if len(logs) != 0 {
		t.Errorf("a second start moves nothing: %v", logs)
	}
}

func TestSettingEitherSideKeepsTheNewSessionDefaultOne(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(cfg, []byte(staleMain), 0o600)
	t.Setenv("SMITHY_CONFIG", cfg)
	sv, _, _ := sessionTest(t, nil)
	sv.ReconcileDefault()
	put := func(key, v string) {
		t.Helper()
		if _, _, _, err := config.Apply(false, key, v); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}
	put("session.model", "opencode/other")
	if a, m := sv.Defaults(); a != "opencode" || m != "opencode/other" {
		t.Fatalf("after session.model: %s %s", a, m)
	}
	put("roles.main", "codex:gpt-y,opencode:opencode/other")
	if a, m := sv.Defaults(); a != "codex" || m != "gpt-y" {
		t.Fatalf("after roles.main: %s %s", a, m)
	}
	if a, m := config.Get("session.agent", ""), config.Get("session.model", ""); a != "codex" || m != "gpt-y" {
		t.Fatalf("session.* not moved with roles.main: %s %s", a, m)
	}
	sv.ReconcileDefault()
	if a, m := sv.Defaults(); a != "codex" || m != "gpt-y" {
		t.Fatalf("a restart undoes the roles.main pick: %s %s", a, m)
	}
}

func TestSwitchingTheAgentUsesItsRememberedModel(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(cfg, []byte(staleMain), 0o600)
	t.Setenv("SMITHY_CONFIG", cfg)
	sv, _, _ := sessionTest(t, nil)
	sv.ReconcileDefault()
	if err := sv.SetDefault("codex", "gpt-5.5"); err != nil {
		t.Fatal(err)
	}
	if err := sv.SetDefault("opencode", ""); err != nil {
		t.Fatal(err)
	}
	if a, m := sv.Defaults(); a != "opencode" || m != "opencode/muse-ember-1.1-free" {
		t.Fatalf("back on opencode: %s %s, want its remembered model", a, m)
	}
	if err := sv.SetDefault("claude", ""); err != nil {
		t.Fatal(err)
	}
	if a, m := sv.Defaults(); a != "claude" || m != "" {
		t.Fatalf("claude never picked a model: %s %s, want its own default", a, m)
	}
	if _, _, _, err := config.Apply(false, "session.agent", "codex"); err != nil {
		t.Fatal(err)
	}
	if a, m := sv.Defaults(); a != "codex" || m != "gpt-5.5" {
		t.Fatalf("settings agent switch: %s %s", a, m)
	}
}

func TestThePickOutlivesARestart(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(cfg, []byte(`{}`), 0o600)
	t.Setenv("SMITHY_CONFIG", cfg)
	sv, url, _ := sessionTest(t, func(context.Context, string, []Exchange, Emit) (string, error) { return "ok", nil })
	if code, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`","message":"hi"}`); code != 201 {
		t.Fatalf("start: %d %v", code, m)
	}
	if err := sv.SetDefault("opencode", "opencode/muse"); err != nil {
		t.Fatal(err)
	}
	if v := config.Get("roles.main", ""); v != "opencode:opencode/muse" {
		t.Fatalf("roles.main = %q, want the pick as the new main", v)
	}
	sv2, _, _ := sessionTest(t, nil)
	t.Setenv("SMITHY_CONFIG", cfg)
	sv2.ReconcileDefault()
	if a, m := sv2.Defaults(); a != "opencode" || m != "opencode/muse" {
		t.Fatalf("after a restart: %s %s", a, m)
	}
}
