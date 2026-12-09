package proof

import (
	"strings"
	"testing"
)

func TestSecretFindsChatBotTokens(t *testing.T) {
	t.Parallel()
	for _, s := range []string{
		"use 123456789:" + strings.Repeat("A", 35) + " as the bot",
		"xapp-1-" + strings.Repeat("B", 20),
		"xoxb-12345-" + strings.Repeat("c", 12),
		strings.Repeat("M", 24) + "." + "GaBcDe" + "." + strings.Repeat("z", 27),
	} {
		if Secret(s) == "" {
			t.Errorf("not taken for a secret: %q", s)
		}
		if r := Redact(s); r == s {
			t.Errorf("not redacted: %q", s)
		}
	}
	if r := Secret("Add an export button to the board | done when CSV downloads"); r != "" {
		t.Fatalf("plain text taken for %s", r)
	}
}

func BenchmarkSecretPlainText(b *testing.B) {
	text := strings.Repeat("line 12345\n", 6000)
	for b.Loop() {
		if got := Secret(text); got != "" {
			b.Fatalf("plain text matched %s", got)
		}
	}
}

func TestSecretMarkersPreserveRuleMatches(t *testing.T) {
	t.Parallel()
	examples := map[string]string{
		"private key":             "-----BEGIN " + "PRIVATE KEY-----",
		"aws access key":          "ASIA" + strings.Repeat("A", 16),
		"github token":            "github_pat_" + strings.Repeat("b", 60),
		"slack token":             "xoxb-" + strings.Repeat("c", 12),
		"slack app token":         "xapp-1-" + strings.Repeat("d", 12),
		"telegram bot token":      "123456789:" + strings.Repeat("E", 35),
		"discord bot token":       strings.Repeat("F", 24) + ".GaBcDe." + strings.Repeat("g", 27),
		"google api key":          "AIza" + strings.Repeat("h", 35),
		"stripe live key":         "rk_live_" + strings.Repeat("i", 16),
		"anthropic or openai key": "sk-proj-" + strings.Repeat("j", 32),
		"jwt":                     "eyJ" + strings.Repeat("k", 10) + ".eyJ" + strings.Repeat("l", 10) + "." + strings.Repeat("m", 10),
		"credentials in url":      "https://sample:" + strings.Repeat("n", 8) + "@example.invalid",
		"hardcoded secret":        "PaSsWoRd: " + "'" + strings.Repeat("p", 8) + "'",
	}
	for _, r := range rules {
		text := examples[r.name]
		if !r.re.MatchString(text) {
			t.Errorf("%s: fixture must match the regex", r.name)
			continue
		}
		if !strings.ContainsAny(text, r.markers) || Secret(text) != r.name {
			t.Errorf("%s: fixture missed by the scanner", r.name)
		}
	}
}
