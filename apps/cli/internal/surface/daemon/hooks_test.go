package daemon

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/pty"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

func hookStatuses(t *testing.T, sv *Server, task string) []string {
	t.Helper()
	evs, err := sv.st.Since(0)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range evs {
		if e.Kind != KindSessionStatus || e.Session != task {
			continue
		}
		var d map[string]string
		_ = json.Unmarshal(e.Data, &d)
		out = append(out, d["status"])
	}
	return out
}

func ptySession(t *testing.T, sv *Server, id string) {
	t.Helper()
	sv.mu.Lock()
	defer sv.mu.Unlock()
	sv.sessions[id] = &live{s: Session{ID: id, Status: StatusDone}}
}

func TestTaskHookMapsTheStateAndRefusesWrongTokens(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "h.db"))
	ptySession(t, sv, "t-1")
	tok := sv.IssueHook("t-1")
	url := hs.URL + "/v1/hooks/t-1"
	bearer := func(tok string) map[string]string { return map[string]string{"Authorization": "Bearer " + tok} }

	for _, c := range []struct {
		name, url, body string
		hdr             map[string]string
		code            int
	}{
		{"no token", url, `{"state":"working"}`, nil, 404},
		{"wrong token", url, `{"state":"working"}`, bearer("nope"), 404},
		{"another task's token", hs.URL + "/v1/hooks/t-2", `{"state":"working"}`, bearer(tok), 404},
		{"bad state", url, `{"state":"dancing"}`, bearer(tok), 400},
		{"bad body", url, `nope`, bearer(tok), 400},
		{"working", url, `{"state":"working"}`, bearer(tok), 204},
		{"waiting", url, `{"state":"waiting"}`, bearer(tok), 204},
	} {
		res := do(t, "POST", c.url, c.body, c.hdr)
		res.Body.Close()
		if res.StatusCode != c.code {
			t.Errorf("%s: %d, want %d", c.name, res.StatusCode, c.code)
		}
	}
	if got := hookStatuses(t, sv, "t-1"); len(got) != 2 || got[0] != StatusWorking || got[1] != StatusNeedsYou {
		t.Errorf("statuses = %v", got)
	}
}

func TestTaskHookTokenDiesWithTheTask(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "h.db"))
	ptySession(t, sv, "t-1")
	sv.sessions["t-1"].s.Status = StatusWorking
	tok := sv.IssueHook("t-1")
	hdr := map[string]string{"Authorization": "Bearer " + tok}
	res := do(t, "POST", hs.URL+"/v1/hooks/t-1", `{"state":"done"}`, hdr)
	res.Body.Close()
	if res.StatusCode != 204 {
		t.Fatalf("done: %d", res.StatusCode)
	}
	res = do(t, "POST", hs.URL+"/v1/hooks/t-1", `{"state":"working"}`, hdr)
	res.Body.Close()
	if res.StatusCode != 404 {
		t.Errorf("a terminal task's token still works: %d", res.StatusCode)
	}
	if got := hookStatuses(t, sv, "t-1"); len(got) != 1 || got[0] != StatusDone {
		t.Errorf("statuses = %v", got)
	}
}

func TestTaskHookTokensAreDistinctAndRevocable(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	st, err := store.Open(filepath.Join(t.TempDir(), "h.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sv, err := New(st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, b := sv.IssueHook("a"), sv.IssueHook("b")
	if a == b || len(a) < 32 {
		t.Errorf("tokens %q %q", a, b)
	}
	sv.RevokeHook("a")
	if sv.taskHooks.check("a", a) || !sv.taskHooks.check("b", b) {
		t.Error("revoke touched the wrong task")
	}
}

func TestTaskHookIgnoresUnknownSessions(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "h.db"))
	tok := sv.IssueHook("ghost")
	res := do(t, "POST", hs.URL+"/v1/hooks/ghost", `{"state":"working"}`, map[string]string{"Authorization": "Bearer " + tok})
	res.Body.Close()
	if res.StatusCode != 404 || len(hookStatuses(t, sv, "ghost")) != 0 {
		t.Errorf("unknown session: %d %v", res.StatusCode, hookStatuses(t, sv, "ghost"))
	}
}

func TestPTYTurnGetsAHookTokenForItsSession(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "h.db"))
	sv.HookBase = hs.URL
	ptySession(t, sv, "s-1")
	r := &cliRunner{agent: "claude"}
	sv.setBus(r, "s-1")
	t.Setenv("AGENT_PROTOCOL", "pty")
	env, done := r.hookedEnv("")
	vars := map[string]string{}
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			vars[k] = v
		}
	}
	if vars[pty.URLEnv] != hs.URL+"/v1/hooks/s-1" || !sv.taskHooks.check("s-1", vars[pty.TokenEnv]) {
		t.Fatalf("hook env = %q %q", vars[pty.URLEnv], vars[pty.TokenEnv])
	}
	done()
	if sv.taskHooks.check("s-1", vars[pty.TokenEnv]) {
		t.Error("the token outlived the turn")
	}
	t.Setenv("AGENT_PROTOCOL", "")
	if env, _ := r.hookedEnv(""); slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, pty.TokenEnv+"=") }) {
		t.Error("a non-PTY turn got a hook token")
	}
}

func TestAnOldTurnDoesNotRevokeTheNextTurnsHook(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	sv, _ := newTest(t, filepath.Join(t.TempDir(), "h.db"))
	sv.HookBase = "http://127.0.0.1:1"
	_, oldDone := sv.hookEnv("s-1")
	env, _ := sv.hookEnv("s-1")
	oldDone()
	tok := strings.TrimPrefix(env[1], pty.TokenEnv+"=")
	if !sv.taskHooks.check("s-1", tok) {
		t.Fatal("the earlier turn's end revoked the newer token")
	}
}
