package models

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/acp"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/limits"
)

func deps(t *testing.T) Deps {
	return Deps{
		Dir:    t.TempDir(),
		Now:    func() time.Time { return time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC) },
		Output: func(context.Context, ...string) ([]byte, error) { return nil, errors.New("no command") },
		ACP:    func(context.Context, []string) (acp.ModelList, error) { return acp.ModelList{}, errors.New("no acp") },
		Get:    func(context.Context, string, http.Header) ([]byte, error) { return nil, errors.New("no network") },
		Key:    func(string) string { return "" },
	}
}

func ids(l List) string {
	var s []string
	for _, m := range l.Models {
		s = append(s, m.ID)
	}
	return strings.Join(s, ",")
}

var anthropic = []limits.Model{
	{ID: "claude-fable-5-2", Name: "Claude Fable 5.2", Family: "claude-fable", Release: "2026-11-09"},
	{ID: "claude-haiku-5-5", Name: "Claude Haiku 5.5", Family: "claude-haiku", Release: "2026-10-07"},
	{ID: "claude-sonnet-5-5", Name: "Claude Sonnet 5.5", Family: "claude-sonnet", Release: "2026-09-28"},
	{ID: "claude-opus-5-5", Name: "Claude Opus 5.5", Family: "claude-opus", Release: "2026-09-22"},
	{ID: "claude-opus-5", Name: "Claude Opus 5", Family: "claude-opus", Release: "2026-07-24"},
}

func catalog(lists map[string][]limits.Model, refreshed *[]string) func(string, bool) []limits.Model {
	return func(p string, refresh bool) []limits.Model {
		if refresh && refreshed != nil {
			*refreshed = append(*refreshed, p)
		}
		return lists[p]
	}
}

func TestClaudeListsAliasesThenFullIDsFromTheCatalog(t *testing.T) {
	t.Parallel()
	d := deps(t)
	d.Catalog = catalog(map[string][]limits.Model{"anthropic": anthropic}, nil)
	l, err := Discover(context.Background(), d, "claude")
	want := "opus,fable,sonnet,haiku,claude-opus-5-5,claude-opus-5,claude-fable-5-2,claude-sonnet-5-5,claude-haiku-5-5"
	if err != nil || ids(l) != want || l.Source != "models.dev (anthropic) and Claude Code aliases" {
		t.Fatalf("got %q from %q, %v", ids(l), l.Source, err)
	}
	if a := l.Models[0]; a.Alias != "claude-opus-5-5" || a.Name != "Opus (latest)" {
		t.Fatalf("alias %+v", a)
	}
	if m := l.Models[5]; m.Name != "Claude Opus 5" {
		t.Fatalf("family order %+v", m)
	}
	if m := l.Models[4]; m.Name != "Claude Opus 5.5" || m.Alias != "" {
		t.Fatalf("full id %+v", m)
	}
}

func TestClaudeSkipsADatedSnapshotOfAListedID(t *testing.T) {
	t.Parallel()
	d := deps(t)
	d.Catalog = catalog(map[string][]limits.Model{"anthropic": {{ID: "claude-opus-4-5", Family: "claude-opus"}, {ID: "claude-opus-4-5-20251101", Family: "claude-opus"}, {ID: "claude-x-20250101", Family: "claude-x"}}}, nil)
	l, _ := Discover(context.Background(), d, "claude")
	if got := ids(l); got != "opus,fable,sonnet,haiku,claude-opus-4-5,claude-x-20250101" {
		t.Fatalf("got %q", got)
	}
}

func TestCursorSaysWhenItsCommandListsNothing(t *testing.T) {
	t.Parallel()
	d := deps(t)
	d.Output = func(context.Context, ...string) ([]byte, error) {
		return []byte("Available models:\n  * other (default)\n"), nil
	}
	if _, err := Discover(context.Background(), d, "cursor"); err == nil || !strings.Contains(err.Error(), "cursor-agent models listed no models") {
		t.Fatalf("err %v", err)
	}
}

func TestClaudeOfflineFallsBackToTheDatedList(t *testing.T) {
	t.Parallel()
	l, err := Discover(context.Background(), deps(t), "claude")
	if err != nil || !strings.HasPrefix(ids(l), "opus,fable,sonnet,haiku,claude-opus-5-5,claude-fable-5-2,claude-sonnet-5-5,claude-haiku-5-5") || !strings.Contains(l.Source, "built-in list of "+claudeKnownAsOf) {
		t.Fatalf("got %q from %q, %v", ids(l), l.Source, err)
	}
}

func TestClaudeMarksTheConfiguredModelDefault(t *testing.T) {
	t.Parallel()
	d := deps(t)
	d.Catalog = catalog(map[string][]limits.Model{"anthropic": anthropic}, nil)
	d.ClaudeModel = func() string { return "claude-sonnet-5-5" }
	l, _ := Discover(context.Background(), d, "claude")
	if l.Models[0].ID != "claude-sonnet-5-5" || !l.Models[0].Default || strings.Count(ids(l), "claude-sonnet-5-5") != 1 {
		t.Fatalf("got %q", ids(l))
	}
	d.ClaudeModel = func() string { return "claude-opus-x-1" }
	l, _ = Discover(context.Background(), d, "claude")
	if l.Models[0].ID != "claude-opus-x-1" || !l.Models[0].Default {
		t.Fatalf("unlisted configured id: %q", ids(l))
	}
	d.ClaudeModel = func() string { return "fable" }
	l, _ = Discover(context.Background(), d, "claude")
	if l.Models[0].ID != "fable" || !l.Models[0].Default || l.Models[0].Alias != "claude-fable-5-2" {
		t.Fatalf("configured alias: %+v", l.Models[0])
	}
}

func TestAgyUsesItsListCommandWhenACPOffersOneModel(t *testing.T) {
	t.Parallel()
	d := deps(t)
	d.ACP = func(context.Context, []string) (acp.ModelList, error) {
		return acp.ModelList{Current: "g", Models: []acp.Model{{ID: "g", Name: "G"}}}, nil
	}
	d.Output = func(_ context.Context, argv ...string) ([]byte, error) {
		if strings.Join(argv, " ") != "agy models" {
			t.Fatalf("argv %v", argv)
		}
		return []byte("Fetching available models...\ng-high\tG (High)\ng-low\tG (Low)\n"), nil
	}
	l, err := Discover(context.Background(), d, "agy")
	if err != nil || ids(l) != "g-high,g-low" || l.Models[0].Name != "G (High)" || l.Source != "agy models" {
		t.Fatalf("got %+v %v", l, err)
	}
}

func TestCursorParsesAgentModels(t *testing.T) {
	t.Parallel()
	d := deps(t)
	d.Output = func(_ context.Context, argv ...string) ([]byte, error) {
		if strings.Join(argv, " ") != "cursor-agent models" {
			t.Fatalf("argv %v", argv)
		}
		return []byte("Available models\n\nauto - Auto\ngpt-6 - GPT-6  (current)\nsonnet-5.5 - Claude 5.5 Sonnet (default)\n"), nil
	}
	l, err := Discover(context.Background(), d, "cursor")
	if err != nil || ids(l) != "gpt-6,auto,sonnet-5.5" || !l.Models[0].Default || l.Models[2].Default || l.Models[2].Name != "Claude 5.5 Sonnet" || l.Models[0].Name != "GPT-6" {
		t.Fatalf("got %+v %v", l, err)
	}
}

func TestDshListsDeepSeekFromModelsDev(t *testing.T) {
	t.Parallel()
	d := deps(t)
	var refreshed []string
	d.Catalog = catalog(map[string][]limits.Model{"deepseek": {{ID: "deepseek-flash", Name: "DeepSeek Flash"}, {ID: "deepseek-v4-pro", Name: "DeepSeek V4 Pro"}}}, &refreshed)
	l, err := Discover(context.Background(), d, "dsh")
	if err != nil || ids(l) != "deepseek-flash,deepseek-v4-pro" || l.Source != "models.dev (deepseek)" || l.Models[1].Name != "DeepSeek V4 Pro" {
		t.Fatalf("got %+v %v", l, err)
	}
	Get(context.Background(), d, "dsh", true)
	if strings.Join(refreshed, ",") != "deepseek" {
		t.Fatalf("refresh did not refetch models.dev: %v", refreshed)
	}
}

func TestGrokModelsGetNamesFromModelsDev(t *testing.T) {
	t.Parallel()
	d := deps(t)
	d.Catalog = catalog(map[string][]limits.Model{"xai": {{ID: "main", Name: "Main 1"}}}, nil)
	d.Output = func(context.Context, ...string) ([]byte, error) {
		return []byte("Available models:\n  * main (default)\n  - fast\n"), nil
	}
	l, _ := Discover(context.Background(), d, "grok")
	if l.Models[0].Name != "Main 1" || l.Models[1].Name != "" {
		t.Fatalf("got %+v", l.Models)
	}
}

func TestACPAgentDefaultFirst(t *testing.T) {
	t.Parallel()
	d := deps(t)
	d.ACP = func(_ context.Context, argv []string) (acp.ModelList, error) {
		if argv[0] != "agy" {
			t.Fatalf("argv %v", argv)
		}
		return acp.ModelList{Current: "g-pro", Models: []acp.Model{{ID: "g-flash", Name: "Flash"}, {ID: "g-pro", Name: "Pro"}}}, nil
	}
	l, err := Discover(context.Background(), d, "agy")
	if err != nil || ids(l) != "g-pro,g-flash" || !l.Models[0].Default || l.Models[0].Name != "Pro" {
		t.Fatalf("got %+v %v", l, err)
	}
}

func TestOpencodeFallsBackToListCommand(t *testing.T) {
	t.Parallel()
	d := deps(t)
	d.Output = func(_ context.Context, argv ...string) ([]byte, error) {
		if strings.Join(argv, " ") != "opencode models" {
			t.Fatalf("argv %v", argv)
		}
		return []byte("oc/a\n\noc/b\n"), nil
	}
	l, err := Discover(context.Background(), d, "opencode")
	if err != nil || ids(l) != "oc/a,oc/b" || l.Source != "opencode models" {
		t.Fatalf("got %+v %v", l, err)
	}
}

func TestNoSourceAtAll(t *testing.T) {
	t.Parallel()
	l, err := Discover(context.Background(), deps(t), "dsh")
	if err == nil || len(l.Models) != 0 {
		t.Fatalf("got %+v %v", l, err)
	}
}

func TestAPIProviders(t *testing.T) {
	t.Parallel()
	cases := map[string]struct{ url, body, want, hdr string }{
		"anthropic":  {"https://api.anthropic.com/v1/models?limit=1000", `{"data":[{"id":"c-1","display_name":"C One"}]}`, "c-1", "X-Api-Key"},
		"openai":     {"https://api.openai.com/v1/models", `{"data":[{"id":"o-2"},{"id":"o-1"}]}`, "o-1,o-2", "Authorization"},
		"gemini":     {"https://generativelanguage.googleapis.com/v1beta/models?pageSize=1000", `{"models":[{"name":"models/g-1","displayName":"G","supportedGenerationMethods":["generateContent"]},{"name":"models/emb","supportedGenerationMethods":["embedContent"]}]}`, "g-1", "X-Goog-Api-Key"},
		"deepseek":   {"https://api.deepseek.com/v1/models", `{"data":[{"id":"ds"}]}`, "ds", "Authorization"},
		"openrouter": {"https://openrouter.ai/api/v1/models", `{"data":[{"id":"x/y","name":"Y","pricing":{"prompt":"0.000003","completion":"0.000015"}}]}`, "x/y", ""},
	}
	for p, c := range cases {
		d := deps(t)
		d.Key = func(string) string { return "k" }
		d.Get = func(_ context.Context, u string, h http.Header) ([]byte, error) {
			if u != c.url {
				t.Fatalf("%s: url %s", p, u)
			}
			if c.hdr != "" && h.Get(c.hdr) == "" {
				t.Fatalf("%s: no %s header", p, c.hdr)
			}
			return []byte(c.body), nil
		}
		l, err := Discover(context.Background(), d, "api:"+p)
		if err != nil || ids(l) != c.want {
			t.Fatalf("%s: got %q %v", p, ids(l), err)
		}
		if p == "openrouter" && (l.Models[0].InPerM == nil || *l.Models[0].InPerM != 3 || *l.Models[0].OutPerM != 15) {
			t.Fatalf("openrouter prices %+v", l.Models[0])
		}
	}
}

func httpGet(ctx context.Context, u string, h http.Header) ([]byte, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	req.Header = h
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func TestCustomProviderModelsFromTheEndpointElseTheManualList(t *testing.T) {
	answer := `{"data":[{"id":"kodo-b"},{"id":"kodo-a"}]}`
	var auth, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, path = r.Header.Get("Authorization")+r.Header.Get("X-Api-Key"), r.URL.Path
		if answer == "" {
			w.WriteHeader(404)
			return
		}
		io.WriteString(w, answer)
	}))
	defer srv.Close()
	cfg := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	os.WriteFile(cfg, []byte(`{"provider":{"kodo":{"url":"`+srv.URL+`/v1","protocol":"openai","models":"manual-1"},"claw":{"url":"`+srv.URL+`","protocol":"anthropic"}}}`), 0o600)
	d := deps(t)
	d.Get = httpGet
	if _, err := Discover(context.Background(), d, "api:kodo"); err == nil || !strings.Contains(err.Error(), "smithy auth set provider-kodo") {
		t.Fatalf("no key: %v", err)
	}
	d.Key = func(s string) string { return map[string]string{"provider-kodo": "k1", "provider-claw": "k2"}[s] }
	l, err := Discover(context.Background(), d, "api:kodo")
	if err != nil || ids(l) != "kodo-a,kodo-b" || path != "/v1/models" || auth != "Bearer k1" {
		t.Fatalf("endpoint list: %q %v path %q auth %q", ids(l), err, path, auth)
	}
	if ms, err := Probe(context.Background(), d, "claw"); err != nil || len(ms) != 2 || path != "/v1/models" || auth != "k2" {
		t.Fatalf("anthropic probe: %v %v path %q auth %q", ms, err, path, auth)
	}
	answer = ""
	l, err = Discover(context.Background(), d, "api:kodo")
	if err != nil || ids(l) != "manual-1" || l.Source != "provider.kodo.models" {
		t.Fatalf("manual fallback: %q %q %v", ids(l), l.Source, err)
	}
	if _, err := Probe(context.Background(), d, "kodo"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("a probe never falls back to the manual list: %v", err)
	}
	if _, err := Discover(context.Background(), d, "api:claw"); err == nil {
		t.Fatal("no endpoint list and no manual list must fail")
	}
}

func TestAPINeedsKey(t *testing.T) {
	t.Parallel()
	if _, err := Discover(context.Background(), deps(t), "api:openai"); err == nil || !strings.Contains(err.Error(), "smithy auth set openai") {
		t.Fatalf("err %v", err)
	}
}

func TestUnknownAgent(t *testing.T) {
	t.Parallel()
	if _, err := Discover(context.Background(), deps(t), "../x"); err == nil {
		t.Fatal("want error")
	}
}

func TestCacheDailyAndRefresh(t *testing.T) {
	t.Parallel()
	d := deps(t)
	n := 0
	d.Output = func(context.Context, ...string) ([]byte, error) { n++; return []byte("oc/a\n"), nil }
	ctx := context.Background()
	Get(ctx, d, "opencode", false)
	Get(ctx, d, "opencode", false)
	if n != 1 {
		t.Fatalf("fetched %d times, want 1 (cached)", n)
	}
	Get(ctx, d, "opencode", true)
	if n != 2 {
		t.Fatalf("refresh did not fetch: %d", n)
	}
	now := d.Now()
	d.Now = func() time.Time { return now.Add(25 * time.Hour) }
	Get(ctx, d, "opencode", false)
	if n != 3 {
		t.Fatalf("a day-old cache was not refreshed: %d", n)
	}
	if _, err := filepath.Glob(filepath.Join(d.Dir, "*.json")); err != nil {
		t.Fatal(err)
	}
}

func TestCacheKeptWhenRefreshFails(t *testing.T) {
	t.Parallel()
	d := deps(t)
	d.Output = func(context.Context, ...string) ([]byte, error) { return []byte("oc/a\n"), nil }
	ctx := context.Background()
	Get(ctx, d, "opencode", false)
	d.Output = func(context.Context, ...string) ([]byte, error) { return nil, errors.New("offline") }
	d.ACP = func(context.Context, []string) (acp.ModelList, error) { return acp.ModelList{}, errors.New("offline") }
	l := Get(ctx, d, "opencode", true)
	if ids(l) != "oc/a" || l.Error == "" {
		t.Fatalf("got %+v", l)
	}
}

func TestGrokUsesNativeModelList(t *testing.T) {
	t.Parallel()
	d := deps(t)
	d.Output = func(_ context.Context, argv ...string) ([]byte, error) {
		if strings.Join(argv, " ") != "grok models" {
			t.Fatalf("argv %v", argv)
		}
		return []byte("You are logged in.\n\nDefault model: main\n\nAvailable models:\n  - fast\n  * main (default)\n"), nil
	}
	l, err := Discover(context.Background(), d, "grok")
	if err != nil || ids(l) != "main,fast" || !l.Models[0].Default || l.Source != "grok models" {
		t.Fatalf("got %+v %v", l, err)
	}
}

func TestCodexAppServerListsSelectableModels(t *testing.T) {
	t.Parallel()
	replies := strings.NewReader(`{"id":1,"result":{}}
{"method":"unrelated"}
{"id":2,"result":{"data":[{"id":"internal","model":"fast","displayName":"Fast"},{"model":"hidden","hidden":true}],"nextCursor":"page2"}}
{"id":3,"result":{"data":[{"model":"main","isDefault":true}],"nextCursor":null}}
`)
	var requests strings.Builder
	ms, err := codexModels(replies, &requests)
	l := List{Models: ms}
	if err != nil || ids(l) != "main,fast" || !ms[0].Default || ms[1].Name != "Fast" {
		t.Fatalf("models %+v, err %v", ms, err)
	}
	for _, want := range []string{"initialize", "initialized", "model/list", `"cursor":"page2"`} {
		if !strings.Contains(requests.String(), want) {
			t.Errorf("missing %q in %s", want, requests.String())
		}
	}
}

func TestCatalogContextWindow(t *testing.T) {
	t.Parallel()
	d := deps(t)
	d.Get = func(context.Context, string, http.Header) ([]byte, error) {
		return []byte(`{"data":[{"id":"provider/gpt-6-luna","context_length":312345}]}`), nil
	}
	Get(context.Background(), d, "api:openrouter", false)
	l, ok := Cached(d, "api:openrouter")
	if !ok || l.Window("provider/gpt-6-luna") != 312345 {
		t.Fatalf("provider capacity missing from cache: %+v", l)
	}
	if got := l.Window("gpt-6-luna"); got != 0 {
		t.Fatalf("model in no source and no cached catalog = %d, want unknown", got)
	}
	if got := l.Window("unknown-model"); got != 0 {
		t.Fatalf("unknown capacity = %d", got)
	}
}
