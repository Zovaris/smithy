package config

import "testing"

func TestContextLimitResolution(t *testing.T) {
	set := map[string]string{
		ContextLimitKey:          "400k",
		ContextLimitProvidersKey: "claude=200k,openrouter=300k",
		ContextLimitModelsKey:    "claude-opus-4-1=600k",
	}
	get := func(k, fb string) string {
		if v, ok := set[k]; ok {
			return v
		}
		return fb
	}
	for _, c := range []struct {
		agent, model string
		window, want int64
		level        string
	}{
		{"claude", "claude-opus-4-1", 1000000, 600000, "model"},      // model over provider
		{"claude", "claude-sonnet-4-5", 1000000, 200000, "provider"}, // provider over global
		{"acp:claude", "", 1000000, 200000, "provider"},
		{"api:openrouter/x", "x", 1000000, 300000, "provider"}, // bare provider name matches api:<name>
		{"codex", "gpt-5", 1000000, 400000, "global"},
		{"codex", "gpt-5", 272000, 272000, ""},            // a cap above the window has no effect
		{"claude", "claude-opus-4-1", 200000, 200000, ""}, // model cap 600k above a 200k window
		{"codex", "gpt-5", 0, 400000, "global"},           // unknown window: the cap stands
	} {
		got, level := capWindow(get, c.window, c.agent, c.model)
		if got != c.want || level != c.level {
			t.Errorf("%s %s %d: got %d %q, want %d %q", c.agent, c.model, c.window, got, level, c.want, c.level)
		}
	}
	set = map[string]string{}
	if got, level := capWindow(get, 1000000, "claude", "m"); got != 1000000 || level != "" {
		t.Errorf("unset: got %d %q, want the model's own window", got, level)
	}
}

func TestContextLimitNormalize(t *testing.T) {
	for in, want := range map[string]string{"400k": "400k", "1m": "1000k", "2M": "2000k", "250000": "250k", "123456": "123456", "": "", "default": ""} {
		if got, _, err := Normalize(ContextLimitKey, in); err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"400", "abc", "-5k", "10x"} {
		if _, _, err := Normalize(ContextLimitKey, bad); err == nil {
			t.Errorf("Normalize(%q) took it", bad)
		}
	}
	if got, _, err := Normalize(ContextLimitModelsKey, " a=200k , b/c=1m,a=300k"); err != nil || got != "a=200k,b/c=1000k" {
		t.Errorf("models: %q %v", got, err)
	}
	if _, _, err := Normalize(ContextLimitProvidersKey, "claude"); err == nil {
		t.Error("an entry without a size was taken")
	}
}
