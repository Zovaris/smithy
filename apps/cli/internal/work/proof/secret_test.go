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

// TestRedactMatchesEveryRule checks Redact against the scan rules applied all the way through,
// so the skipped rules (no marker character in the text) can only be the ones that could not match.
func TestRedactMatchesEveryRule(t *testing.T) {
	unfiltered := func(s string) string {
		for _, r := range rules {
			s = r.re.ReplaceAllStringFunc(s, mask)
		}
		return secretArg.ReplaceAllStringFunc(s, func(m string) string {
			g := secretArg.FindStringSubmatch(m)
			return g[1] + mask(g[2])
		})
	}
	inputs := []string{
		"", "plain words with no marks", "a - b : c = d . e @ f _ g",
		"--token abc123def456 and password=hunter22", "Bearer abcdefghijklmnop",
		"https://user:" + strings.Repeat("q", 12) + "@example.invalid",
		"key sk-ant-" + strings.Repeat("r", 40), "AKIA" + strings.Repeat("S", 16),
		"ghp_" + strings.Repeat("t", 36), "xoxb-" + strings.Repeat("u", 12),
		"eyJ" + strings.Repeat("v", 10) + ".eyJ" + strings.Repeat("w", 10) + "." + strings.Repeat("x", 10),
		"PaSsWoRd: '" + strings.Repeat("y", 9) + "'", "-----BEGIN PRIVATE KEY-----",
		"fé 漢 😀 " + "api_key = \"" + strings.Repeat("z", 20) + "\"",
	}
	for _, s := range inputs {
		if got, want := Redact(s), unfiltered(s); got != want {
			t.Errorf("Redact(%q) = %q, want %q", s, got, want)
		}
	}
}
