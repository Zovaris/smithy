package limits

import (
	"errors"
	"path/filepath"
	"testing"
)

const modelsDev = `{
 "anthropic":{"id":"anthropic","models":{
  "claude-haiku-4-5":{"id":"claude-haiku-4-5","family":"claude-haiku","release_date":"2025-10-15","limit":{"context":200000,"output":64000}},
  "claude-haiku-5-5":{"id":"claude-haiku-5-5","family":"claude-haiku","release_date":"2026-10-07","limit":{"context":1000000,"output":128000}},
  "claude-sonnet-4-5":{"id":"claude-sonnet-4-5","family":"claude-sonnet","release_date":"2025-09-29","limit":{"context":200000,"output":64000}}}},
 "opencode":{"id":"opencode","models":{
  "hy4-flash-free":{"id":"hy4-flash-free","limit":{"context":1048576,"output":65536}}}},
 "openai":{"id":"openai","models":{"gpt-5":{"id":"gpt-5","limit":{"context":400000,"output":128000}}}},
 "google":{"id":"google","models":{"gemini-2.5-pro":{"id":"gemini-2.5-pro","limit":{"context":1048576,"output":65536}}}}
}`

func TestProviderListsToolModelsNewestFirstWithNames(t *testing.T) {
	use(t, `{"anthropic":{"models":{
  "claude-haiku-5-5":{"name":"Claude Haiku 5.5","family":"claude-haiku","release_date":"2026-10-07","tool_call":true,"limit":{"context":1000000,"output":128000}},
  "claude-opus-5-5":{"name":"Claude Opus 5.5","family":"claude-opus","release_date":"2026-09-22","tool_call":true,"limit":{"context":1000000,"output":128000}},
  "claude-embed":{"name":"Embed","release_date":"2026-11-01","limit":{"context":8000,"output":0}}}}}`, "")
	got := Provider("anthropic", false)
	if len(got) != 2 || got[0].ID != "claude-haiku-5-5" || got[0].Name != "Claude Haiku 5.5" || got[1].Family != "claude-opus" || got[1].Context != 1000000 {
		t.Fatalf("got %+v", got)
	}
	if Provider("nobody", false) != nil {
		t.Fatal("unknown provider listed models")
	}
}

const openRouter = `{"data":[
 {"id":"anthropic/claude-sonnet-4.5","context_length":1000000},
 {"id":"meta-llama/llama-4-maverick","context_length":1048576},
 {"id":"openrouter/auto","context_length":2000000}
]}`

func use(t *testing.T, md, or string) {
	t.Helper()
	dir := t.TempDir()
	fetch := func(body string) func(string) ([]byte, error) {
		return func(string) ([]byte, error) {
			if body == "" {
				return nil, errors.New("offline")
			}
			return []byte(body), nil
		}
	}
	devFeed.Fetch, devFeed.Path = fetch(md), func() string { return filepath.Join(dir, "md.json") }
	routerFeed.Fetch, routerFeed.Path = fetch(or), func() string { return filepath.Join(dir, "or.json") }
	devFeed.Reset()
	routerFeed.Reset()
	t.Cleanup(func() {
		devFeed.Fetch, devFeed.Path, routerFeed.Fetch, routerFeed.Path = nil, nil, nil, nil
		devFeed.Reset()
		routerFeed.Reset()
	})
}

func TestContextWindow(t *testing.T) {
	use(t, modelsDev, openRouter)
	for _, tc := range []struct {
		provider, model string
		want            int64
	}{
		{"opencode", "opencode/hy4-flash-free", 1048576},
		{"", "opencode/hy4-flash-free", 1048576},
		{"claude", "haiku", 1000000},
		{"claude", "claude-haiku-4-5", 200000},
		{"claude", "claude-haiku-4-5-20251001", 200000},
		{"claude", "sonnet[1m]", 1000000},
		{"claude", "sonnet", 200000},
		{"api:anthropic", "claude-sonnet-4-5", 200000},
		{"codex", "gpt-5", 400000},
		{"api:gemini", "gemini-2.5-pro", 1048576},
		{"", "gpt-5", 400000},
		{"api:openrouter", "meta-llama/llama-4-maverick", 1048576},
		{"", "llama-4-maverick", 1048576},
		{"opencode", "opencode/no-such-model", 0},
		{"", "unknown-model", 0},
		{"", "", 0},
	} {
		if got := Context(tc.provider, tc.model); got != tc.want {
			t.Errorf("%s %s: context %d, want %d", tc.provider, tc.model, got, tc.want)
		}
	}
	if got := Output("claude", "haiku"); got != 128000 {
		t.Errorf("haiku output %d", got)
	}
}

func TestOpenRouterFallbackWhenModelsDevUnreachable(t *testing.T) {
	use(t, "", openRouter)
	if got := Context("claude", "claude-sonnet-4-5"); got != 1000000 {
		t.Fatalf("fallback context %d", got)
	}
	if got := Context("opencode", "opencode/hy4-flash-free"); got != 0 {
		t.Fatalf("unknown everywhere %d", got)
	}
}

func TestNothingReachableIsUnknown(t *testing.T) {
	use(t, "", "")
	if got := Context("claude", "haiku"); got != 0 {
		t.Fatalf("offline, no cache: %d", got)
	}
}
