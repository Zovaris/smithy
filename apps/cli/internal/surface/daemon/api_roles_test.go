package daemon

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop/provider"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/roles"
	smithyauth "github.com/Zovaris/smithy/apps/cli/internal/data/auth"
)

// apiServers starts two OpenAI-compatible providers on this machine: bad answers 401, good
// answers "hello from good". Both are custom providers in the user's settings; only those
// named in keyed get a key.
func apiServers(t *testing.T, chain string, keyed ...string) {
	t.Helper()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(401)
		io.WriteString(w, `{"error":{"message":"invalid key","type":"invalid_request_error"}}`)
	}))
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"id":"x","object":"chat.completion.chunk","created":1,"model":"m2","choices":[{"index":0,"delta":{"role":"assistant","content":"hello from good"},"finish_reason":"stop"}]}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(bad.Close)
	t.Cleanup(good.Close)
	cfg := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(cfg, []byte(`{"roles":{"main":"`+chain+`","btw":"`+chain+`"},"provider":{"bad":{"url":"`+bad.URL+`/v1","protocol":"openai"},"good":{"url":"`+good.URL+`/v1","protocol":"openai"}}}`), 0o600)
	t.Setenv("SMITHY_CONFIG", cfg)
	for _, k := range keyed {
		if err := smithyauth.Set(roles.KeyService(k), k+"-placeholder"); err != nil {
			t.Fatal(err)
		}
	}
	old := agents.APIProvider
	agents.APIProvider = provider.New
	t.Cleanup(func() { agents.APIProvider = old })
}

func TestAPIRunnerFallsBackOnARejectedKey(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	apiServers(t, "api:bad/m1,api:good/m2", "bad", "good")
	c, _ := roles.ParseChain("api:bad/m1,api:good/m2")
	dir := t.TempDir()
	r, err := DefaultRunner("api:bad/m1", "", dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var notes []string
	r.(roleRunner).SetRole("main", c, 0, func(agent, model, provider, note string) { notes = append(notes, agent+"|"+note) })
	reply, err := r.Turn(context.Background(), "hi", nil, &recEmit{})
	if err != nil || reply != "hello from good" {
		t.Fatalf("reply=%q err=%v", reply, err)
	}
	if len(notes) != 1 || notes[0] != "api:good/m2|api:bad/m1 auth → using api:good/m2 (role main)" {
		t.Errorf("notes = %q", notes)
	}
	if reply, err = r.Turn(context.Background(), "again", nil, &recEmit{}); err != nil || reply != "hello from good" || len(notes) != 1 {
		t.Errorf("later turns stay on the fallback: %q %v %q", reply, err, notes)
	}
	r2, _ := DefaultRunner("api:bad/m1", "", dir, dir)
	r2.(roleRunner).SetRole("main", c[:1], 0, nil)
	if _, err := r2.Turn(context.Background(), "hi", nil, &recEmit{}); err == nil || err.Error() != "role main: every entry failed: api:bad/m1 (auth)" {
		t.Errorf("a chain with no answer names its entries: %v", err)
	}
}

func TestWebChatOnAnAPIRoleFallsBack(t *testing.T) {
	for name, keyed := range map[string][]string{"rejected key": {"bad", "good"}, "no key": {"good"}} {
		t.Run(name, func(t *testing.T) {
			sv, url, _ := sessionTest(t, nil)
			sv.Runners = nil
			apiServers(t, "api:bad/m1,api:good/m2", keyed...)
			code, m := post(t, url+"/v1/sessions", `{"dir":"`+t.TempDir()+`","message":"hi"}`)
			if code != 201 {
				t.Fatalf("start: %d %v", code, m)
			}
			id := m["id"].(string)
			s := waitStatus(t, sv, id, StatusDone)
			if s.Agent != "api:good/m2" || s.Role != "main" {
				t.Errorf("the session runs on the entry that answered: %+v", s)
			}
			evs, _ := sv.st.Since(0)
			var answered bool
			for _, e := range evs {
				answered = answered || e.Session == id && e.Kind == KindSessionMessage && strings.Contains(string(e.Data), "hello from good")
			}
			if !answered {
				t.Error("the second entry's answer is not in the transcript")
			}
			if !strings.Contains(strings.Join(kinds(t, sv, id), " "), KindSessionNotice) {
				t.Error("the fallback is not noted in the transcript")
			}
		})
	}
}

func TestBtwOnAnAPIRoleFallsBack(t *testing.T) {
	sv, url, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) { return "ok", nil })
	apiServers(t, "api:bad/m1,api:good/m2", "bad", "good")
	code, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`","message":"hi"}`)
	if code != 201 {
		t.Fatal(code)
	}
	id := m["id"].(string)
	waitStatus(t, sv, id, StatusDone)
	sv.Runners = nil
	a, err := sv.Btw(id, "what now?", nil, true)
	if err != nil || a.Error != "" || a.Answer != "hello from good" || a.Model != "m2" {
		t.Fatalf("answer = %+v %v", a, err)
	}
}
