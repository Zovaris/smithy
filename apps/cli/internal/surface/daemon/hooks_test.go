package daemon

import (
	"encoding/json"
	"path/filepath"
	"testing"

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

func TestTaskHookMapsTheStateAndRefusesWrongTokens(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "h.db"))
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
