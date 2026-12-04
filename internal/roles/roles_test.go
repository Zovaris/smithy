package roles

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func src(m map[string]string) Source {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestParseEntry(t *testing.T) {
	for in, want := range map[string]Entry{
		"claude:opus":            {Agent: "claude", Model: "opus"},
		"codex:gpt-5.5":          {Agent: "codex", Model: "gpt-5.5"},
		"opencode:anthropic/x":   {Agent: "opencode", Model: "anthropic/x"},
		"ollama-ish:llama3:8b":   {Agent: "ollama-ish", Model: "llama3:8b"},
		"pi":                     {Agent: "pi"},
		"session":                {Agent: "session"},
		"api:anthropic/claude-x": {Agent: "api:anthropic/claude-x"},
		"acp:opencode":           {Agent: "acp:opencode"},
	} {
		got, err := Parse(in)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "Claude:x", "claude:", "claude:-rm", "a b", "claude:x y", "session:x"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) = nil error", bad)
		}
	}
}

func TestChainRoundTrip(t *testing.T) {
	c, err := ParseChain("claude:opus, codex:gpt-5 ,mygw:sonnet")
	if err != nil || len(c) != 3 {
		t.Fatalf("ParseChain = %v, %v", c, err)
	}
	if got := Format(c); got != "claude:opus,codex:gpt-5,mygw:sonnet" {
		t.Errorf("Format = %q", got)
	}
	if _, err := ParseChain("claude:opus,,"); err != nil {
		t.Errorf("empty items are skipped, got %v", err)
	}
}

func TestChainReadsTheRoleKeyFirst(t *testing.T) {
	get := src(map[string]string{"roles.main": "codex:gpt-5,claude:opus", "session.agent": "claude", "session.model": "sonnet"})
	if got := Format(Chain("main", get)); got != "codex:gpt-5,claude:opus" {
		t.Errorf("main = %q", got)
	}
}

func TestChainAliasesTheOldKeys(t *testing.T) {
	get := src(map[string]string{
		"session.agent": "claude", "session.model": "sonnet",
		"models.claude-cli.cheap": "haiku", "models.claude-cli.strong": "opus", "models.claude-cli.judge": "fable",
		"btw.model": "codex:gpt-5-mini",
	})
	h := func() string { return "claude-cli" }
	for role, want := range map[string]string{
		"main":      "claude:sonnet",
		"cheap":     "claude:haiku",
		"strong":    "claude:opus",
		"decisions": "claude:fable",
		"btw":       "codex:gpt-5-mini",
	} {
		if got := Format(ChainIn(role, get, h)); got != want {
			t.Errorf("%s = %q, want %q", role, got, want)
		}
	}
	if got := Format(ChainIn("btw", src(nil), h)); got != "session" {
		t.Errorf("btw default = %q, want session", got)
	}
	if got := Format(ChainIn("decisions", src(map[string]string{"models.codex.strong": "gpt-5"}), func() string { return "codex" })); got != "codex:gpt-5" {
		t.Errorf("decisions falls back to strong: %q", got)
	}
	if got := ChainIn("cheap", src(nil), h); len(got) != 0 {
		t.Errorf("unset cheap = %v, want empty (the CLI default)", got)
	}
}

func TestProviderEnvForClaude(t *testing.T) {
	get := src(map[string]string{"provider.mygw.url": "https://gw.example.com/anthropic"})
	p, ok := LookupProvider("mygw", get)
	if !ok || p.Harness != "claude" || p.URL != "https://gw.example.com/anthropic" {
		t.Fatalf("LookupProvider = %+v %v", p, ok)
	}
	env, err := p.Env("sk-secret-123")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(env, "\n")
	for _, want := range []string{"ANTHROPIC_BASE_URL=https://gw.example.com/anthropic", "ANTHROPIC_AUTH_TOKEN=sk-secret-123", "ANTHROPIC_API_KEY=", "CLAUDE_CODE_OAUTH_TOKEN="} {
		if !strings.Contains(joined, want) {
			t.Errorf("env misses %q: %v", want, env)
		}
	}
	if _, err := p.Env(""); err == nil {
		t.Error("a provider with no stored key must refuse to run")
	}
	if _, ok := LookupProvider("claude", get); ok {
		t.Error("a CLI name is never a provider")
	}
	bad := Provider{Name: "x", URL: "http://gw.example.com", Harness: "claude"}
	if _, err := bad.Env("k"); err == nil {
		t.Error("plain http to a remote host must be refused (the key would travel in clear)")
	}
	local := Provider{Name: "x", URL: "http://127.0.0.1:4000", Harness: "claude"}
	if _, err := local.Env("k"); err != nil {
		t.Errorf("http on loopback is fine: %v", err)
	}
	other := Provider{Name: "x", URL: "https://gw.example.com", Harness: "codex"}
	if _, err := other.Env("k"); err == nil {
		t.Error("only the claude harness takes a custom Anthropic-compatible provider")
	}
}

func TestResolve(t *testing.T) {
	get := src(map[string]string{"provider.mygw.url": "https://gw.example.com"})
	cli, prov := Resolve(Entry{Agent: "mygw", Model: "sonnet"}, get)
	if cli != "claude" || prov != "mygw" {
		t.Errorf("provider entry = %q %q", cli, prov)
	}
	cli, prov = Resolve(Entry{Agent: "codex", Model: "x"}, get)
	if cli != "codex" || prov != "" {
		t.Errorf("cli entry = %q %q", cli, prov)
	}
}

func TestAnAPIProviderIsNoCLIGatewayUnlessAsked(t *testing.T) {
	get := src(map[string]string{"provider.kodo.url": "https://kodo.example.com/v1", "provider.kodo.protocol": "openai"})
	if p, ok := LookupProvider("kodo", get); ok {
		t.Errorf("an API provider ran the claude CLI: %+v", p)
	}
	get = src(map[string]string{"provider.kodo.url": "https://kodo.example.com", "provider.kodo.protocol": "anthropic", "provider.kodo.harness": "claude"})
	if _, ok := LookupProvider("kodo", get); !ok {
		t.Error("harness claude set on an anthropic provider: the CLI gateway must stay available")
	}
}

func writeLog(t *testing.T, s string) string {
	p := filepath.Join(t.TempDir(), "run.log")
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFailover(t *testing.T) {
	cases := []struct {
		kind, log string
		rc        int
		want      string
	}{
		{"claude", `{"type":"result","is_error":true,"result":"You've hit your session limit · resets 3pm"}`, 1, "usage limit"},
		{"codex", "working\nERROR: You've hit your usage limit. Try again later.", 1, "usage limit"},
		{"claude", `{"type":"result","is_error":true,"result":"Invalid API key · Please run /login"}`, 1, "auth"},
		{"codex", "error: 401 Unauthorized: invalid_api_key", 1, "auth"},
		{"opencode", "Error: insufficient_quota: You exceeded your current quota", 1, "quota"},
		{"claude", `{"type":"result","is_error":true,"result":"Credit balance is too low"}`, 1, "quota"},
		{"api:kodo/k1", "smithy agent: HTTP 401: invalid key", 1, "auth"},
		{"api:kodo/k1", "smithy agent: HTTP 402: payment required", 1, "quota"},
	}
	for _, c := range cases {
		why, ok := Failover(c.kind, writeLog(t, c.log), c.rc)
		if !ok || why != c.want {
			t.Errorf("Failover(%s, %q) = %q %v, want %q", c.kind, c.log, why, ok, c.want)
		}
	}
	for _, c := range []struct {
		kind, log string
		rc        int
	}{
		{"codex", "error: 401 Unauthorized", 0},
		{"claude", "the test checks rate_limit handling and an invalid api key message\nok", 1},
		{"codex", "compile error: undefined: foo", 1},
		{"api:kodo/k1", "smithy agent: HTTP 500: overloaded", 1},
	} {
		if why, ok := Failover(c.kind, writeLog(t, c.log), c.rc); ok {
			t.Errorf("Failover(%s, %q, %d) = %q, want no failover", c.kind, c.log, c.rc, why)
		}
	}
	t.Setenv(FakeEnv, "claude, mygw")
	if !Faked(Entry{Agent: "claude", Model: "opus"}) || !Faked(Entry{Agent: "mygw"}) || Faked(Entry{Agent: "codex"}) {
		t.Error("SMITHY_FAKE_LIMIT names the agents whose entries count as limited before they run")
	}
}

func TestExhaustedNamesEveryEntry(t *testing.T) {
	err := Exhausted("decisions", []Tried{{Entry{Agent: "claude", Model: "opus"}, "usage limit"}, {Entry{Agent: "codex", Model: "gpt-5"}, "auth"}})
	want := "role decisions: every entry failed: claude:opus (usage limit), codex:gpt-5 (auth)"
	if err.Error() != want {
		t.Errorf("Exhausted = %q", err)
	}
	if n := Note("main", Entry{Agent: "claude", Model: "opus"}, Entry{Agent: "codex", Model: "gpt-5"}, "usage limit"); n != "claude usage limit → using codex:gpt-5 (role main)" {
		t.Errorf("Note = %q", n)
	}
}
