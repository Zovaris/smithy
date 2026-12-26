package config

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestKindOf(t *testing.T) {
	t.Parallel()
	for key, want := range map[string]string{"auto.paused": "bool", "kit.mcp": "bool", "ci.none": "bool", "git.worktree_auto_remove": "bool", "remote.tailnet_ephemeral": "bool", "remote.tailnet": "enum", "ui.splash": "bool", "warden.max": "number", "auto.mode": "enum",
		"auto.sources": "list", "linear.team": "list", "git.branch": "text", "linear.key_env": "text"} {
		if got, _ := KindOf(key); got != want {
			t.Errorf("KindOf(%s) = %s, want %s", key, got, want)
		}
	}
	if _, opts := KindOf("agent.effort"); strings.Join(opts, ",") != "low,medium" {
		t.Fatalf("agent.effort options = %v", opts)
	}
}

func TestNormalizeTyped(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ key, in, out string }{
		{"auto.paused", "TRUE", "true"}, {"warden.max", " 7 ", "7"}, {"auto.mode", "all", "all"}, {"auto.sources", "github, linear", "github,linear"}, {"auto.max_cost_per_day", "12.5", "12.5"}, {"watch.every", "0.5", "0.5"}, {"watch.max", "2.5", "2.5"},
		{"auto.session_hours", "1.5", "1.5"}, {"warden.stuck_minutes", "7.5", "7.5"}, {"agent.timeout", "0", "0"},
		{"warden.merge", "ask", "ask"}, {"warden.cleanup", "ask", "ask"},
		{"session.auto_compact_percent", "50", "50"}, {"session.auto_compact_percent", " 90 ", "90"},
	} {
		got, _, err := Normalize(c.key, c.in)
		if err != nil || got != c.out {
			t.Errorf("Normalize(%s,%q) = %q %v", c.key, c.in, got, err)
		}
	}
	for _, c := range [][2]string{{"auto.paused", "maybe"}, {"warden.max", "-1"}, {"warden.max", "x"}, {"auto.mode", "some"}, {"auto.max_cost_per_day", "-1"}, {"auto.max_cost_per_day", "lots"},
		{"warden.max", "0"}, {"warden.max", "1.5"}, {"auto.every", "0"}, {"decide.timeout", "2.5"}, {"watch.every", "-1"}, {"warden.cleanup", "manual"},
		{"session.auto_compact_percent", "49"}, {"session.auto_compact_percent", "95"}, {"session.auto_compact_percent", "75"}, {"session.auto_compact_percent", "1"}} {
		if _, _, err := Normalize(c[0], c[1]); err == nil {
			t.Errorf("Normalize(%s,%q) accepted", c[0], c[1])
		}
	}
}

func TestApplyAndRemove(t *testing.T) {
	e := setup(t)
	file, saved, _, err := Apply(false, "warden.max", "6")
	if err != nil || file != e.user || saved != "6" {
		t.Fatalf("Apply = %s %s %v", file, saved, err)
	}
	if v, src, _ := Effective("warden.max"); v != "6" || src != "user" {
		t.Fatalf("Effective = %s %s", v, src)
	}
	if _, _, _, err := Apply(false, "warden.max", "lots"); err == nil {
		t.Fatal("bad number saved")
	}
	if _, _, _, err := Apply(true, "warden.max", "6"); err == nil {
		t.Fatal("repo scope outside a repo")
	}
	gitInit(t, e.repo)
	file, _, _, err = Apply(true, "auto.paused", "true")
	if err != nil || !strings.HasSuffix(file, filepath.Join(".smithy", "config.json")) {
		t.Fatalf("repo Apply = %s %v", file, err)
	}
	if v, src, _ := Effective("auto.paused"); v != "true" || src != "repo" {
		t.Fatalf("after repo Apply = %s %s", v, src)
	}
	if _, found, err := Remove(true, "auto.paused"); !found || err != nil {
		t.Fatalf("Remove = %v %v", found, err)
	}
	if v, src, _ := Effective("auto.paused"); v != "false" || src != "default" {
		t.Fatalf("after Remove = %s %s", v, src)
	}
}

func TestSecret(t *testing.T) {
	t.Parallel()
	if Secret("linear.key_env") || Secret("warden.max") || !Secret("notify.telegram.token") || !Secret("x.api_key") {
		t.Fatal("Secret misclassifies")
	}
}

func TestNormalizeRoleChains(t *testing.T) {
	t.Parallel()
	for in, out := range map[string]string{
		"claude:opus, codex:gpt-5":   "claude:opus,codex:gpt-5",
		"session":                    "session",
		"mygw:sonnet,api:openai/x":   "mygw:sonnet,api:openai/x",
		" pi , opencode:anthropic/y": "pi,opencode:anthropic/y",
	} {
		got, _, err := Normalize("roles.main", in)
		if err != nil || got != out {
			t.Errorf("Normalize(roles.main, %q) = %q %v", in, got, err)
		}
	}
	for _, in := range []string{"Claude:x", "claude:-x", "claude:a b", "session:x", "claude:"} {
		if _, _, err := Normalize("roles.btw", in); err == nil {
			t.Errorf("Normalize(roles.btw, %q) accepted", in)
		}
	}
	for _, key := range []string{"roles.mian", "roles.main.x", "roles.Main", "roles.cheap", "roles.strong", "roles.decisions"} {
		if _, _, err := Normalize(key, "claude:opus"); err == nil || !strings.Contains(err.Error(), "the roles are main, btw") {
			t.Errorf("Normalize(%s) err = %v, want an unknown role error listing the roles", key, err)
		}
	}
	if k, _ := KindOf("roles.main"); k != "list" {
		t.Errorf("roles.main kind = %s", k)
	}
}

func TestProviderSettingsHoldNoKey(t *testing.T) {
	t.Parallel()
	for _, k := range []string{"provider.mygw.key", "provider.mygw.api_key", "provider.mygw.token", "provider.mygw.auth"} {
		if _, _, err := Normalize(k, "sk-secret"); err == nil || !strings.Contains(err.Error(), "smithy auth set provider-mygw") {
			t.Errorf("Normalize(%s) = %v, want a refusal pointing at smithy auth", k, err)
		}
	}
	if v, _, err := Normalize("provider.mygw.url", " https://gw.example.com/v1 "); err != nil || v != "https://gw.example.com/v1" {
		t.Errorf("url = %q %v", v, err)
	}
	for _, bad := range []string{"ftp://x", "gw.example.com", "https://user:pw@gw.example.com", "https://user@gw.example.com",
		"https://gw.example.com/v1?api_key=sk-secret", "https://gw.example.com/v1?", "https://gw.example.com/v1#sk-secret",
		"http://gw.example.com/v1", "http://10.0.0.5:4000"} {
		_, _, err := Normalize("provider.mygw.url", bad)
		if err == nil {
			t.Errorf("url %q accepted", bad)
		} else if strings.Contains(err.Error(), "sk-secret") {
			t.Errorf("the error repeats the secret: %v", err)
		}
	}
	for _, good := range []string{"http://127.0.0.1:4000", "http://localhost:4000/v1", "http://[::1]:4000"} {
		if _, _, err := Normalize("provider.mygw.url", good); err != nil {
			t.Errorf("url %q refused: %v", good, err)
		}
	}
	if _, _, err := Normalize("provider.mygw.harness", "codex"); err == nil {
		t.Error("only claude takes a custom provider")
	}
}

func TestProviderProtocolAndModels(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"openai": "openai", "Anthropic\t": "anthropic"} {
		if v, _, err := Normalize("provider.kodo.protocol", in); err != nil || v != want {
			t.Errorf("protocol %q = %q %v", in, v, err)
		}
	}
	for _, bad := range []string{"gemini", "responses", "claude", ""} {
		if _, _, err := Normalize("provider.kodo.protocol", bad); err == nil {
			t.Errorf("protocol %q accepted", bad)
		}
	}
	if v, _, err := Normalize("provider.kodo.models", " kodo-large, kodo-small ,,"); err != nil || v != "kodo-large,kodo-small" {
		t.Errorf("models = %q %v", v, err)
	}
	if _, _, err := Normalize("provider.kodo.models", "ok,bad model"); err == nil {
		t.Error("a model id with a space accepted")
	}
}

func TestProviderNamesReadsTheUserFileOnly(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SMITHY_CONFIG", filepath.Join(dir, "config.json"))
	if got := ProviderNames(); len(got) != 0 {
		t.Fatalf("names before any provider = %v", got)
	}
	for _, kv := range [][2]string{{"provider.zeta.url", "https://z.example.com"}, {"provider.alpha.protocol", "openai"}} {
		if err := Set(UserFile(), kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}
	if got := ProviderNames(); !slices.Equal(got, []string{"alpha", "zeta"}) {
		t.Errorf("names = %v, want [alpha zeta]", got)
	}
}

func TestHomeArtSettings(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]string{{"ui.home_art", "random"}, {"ui.home_art", "OFF"}, {"ui.home_art", "13"}, {"ui.home_art_vis", "0"}, {"ui.home_art_vis", "100"}, {"ui.transparency", "auto"}, {"ui.transparency", "OFF"}, {"ui.transparency_level", "40"}, {"ui.transparency_level", "95"}} {
		if _, _, err := Normalize(c[0], c[1]); err != nil {
			t.Errorf("Normalize(%s,%q): %v", c[0], c[1], err)
		}
	}
	for _, c := range [][2]string{{"ui.home_art", "20"}, {"ui.home_art", "daily"}, {"ui.home_art_vis", "101"}, {"ui.home_art_vis", "-1"}, {"ui.home_art_vis", "50.5"}, {"ui.transparency", "glass"}, {"ui.transparency_level", "39"}, {"ui.transparency_level", "96"}, {"ui.transparency_level", "65.5"}} {
		if _, _, err := Normalize(c[0], c[1]); err == nil {
			t.Errorf("Normalize(%s,%q) accepted", c[0], c[1])
		}
	}
}

func TestOwnerOnlyCoversParentKeys(t *testing.T) {
	for _, k := range []string{"daemon", "guard", "kit", "remote", "stack", "auto", "connect", "connect.slack", "provider", "linear", "decide"} {
		if !OwnerOnly(k) {
			t.Errorf("%s replaces an owner-only subtree: it must be owner-only", k)
		}
	}
	for _, k := range []string{"warden.max", "linear.team", "ui.theme"} {
		if OwnerOnly(k) {
			t.Errorf("%s is not owner-only", k)
		}
	}
}

func TestLimitRanges(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]string{{"session.max", "20"}, {"session.max", "100"}, {"session.max", "60"}, {"auto.max_per_day", "0"}, {"auto.max_per_day", "50"}, {"auto.max_per_day", "200"}} {
		if got, _, err := Normalize(c[0], c[1]); err != nil || got != c[1] {
			t.Errorf("Normalize(%s,%q) = %q %v", c[0], c[1], got, err)
		}
	}
	for _, c := range [][2]string{{"session.max", "19"}, {"session.max", "101"}, {"session.max", "x"}, {"auto.max_per_day", "20"}, {"auto.max_per_day", "49"}, {"auto.max_per_day", "201"}, {"auto.max_per_day", "-1"}} {
		if _, _, err := Normalize(c[0], c[1]); err == nil {
			t.Errorf("Normalize(%s,%q) accepted", c[0], c[1])
		}
	}
	want := map[string]string{"session.max": "20", "auto.max_per_day": "50"}
	for _, s := range Known {
		if w, ok := want[s.Key]; ok {
			if s.Default != w {
				t.Errorf("default %s = %q, want %q", s.Key, s.Default, w)
			}
			delete(want, s.Key)
		}
	}
	if len(want) > 0 {
		t.Errorf("not listed: %v", want)
	}
}

func TestOwnerOnlyCoversLimitsMergeAndDestinations(t *testing.T) {
	for _, k := range []string{"session.max", "auto.max_per_day", "auto.merge", "notify.telegram.chat", "notify.slack.url"} {
		if !OwnerOnly(k) {
			t.Errorf("%s must be owner-only: an agent must not raise limits, merge or redirect notifications", k)
		}
	}
	for _, k := range []string{"notify.style", "notify.kinds"} {
		if OwnerOnly(k) {
			t.Errorf("%s is not owner-only", k)
		}
	}
}

// One status never both asks for a spec and approves the build, whichever setting is saved last.
func TestApplyRefusesAStatusWithTwoJobs(t *testing.T) {
	setup(t)
	apply := func(k, v string) error { _, _, _, err := Apply(false, k, v); return err }
	for _, c := range []struct {
		key, value string
		ok         bool
	}{
		{"auto.statuses", "Approved, Ready", true},
		{"auto.spec_statuses", "Accepted, approved", false},
		{"auto.spec_statuses", "Accepted", true},
		{"auto.statuses", "Approved,ACCEPTED", false},
		{"auto.spec_review_status", "ready", false},
		{"auto.spec_review_status", "accepted", false},
		{"auto.spec_review_status", " Spec in review ", true},
		{"auto.statuses", "spec in review", false},
		{"auto.spec_statuses", "Spec in review", false},
		{"auto.spec_statuses", "", true},
		{"auto.statuses", "Accepted", true},
	} {
		if err := apply(c.key, c.value); (err == nil) != c.ok || err != nil && !strings.Contains(err.Error(), "auto.statuses") && !strings.Contains(err.Error(), "auto.spec_statuses") {
			t.Errorf("%s = %q: %v, want ok %v", c.key, c.value, err, c.ok)
		}
	}
}

func TestSkillsOffIsSetAsAList(t *testing.T) {
	if v, _, err := Normalize("kit.skills_off", "hush,pdf"); err != nil || v != "hush,pdf" {
		t.Fatalf("%q %v", v, err)
	}
}

func TestStackCommandsAreSavedInTheRepoOnly(t *testing.T) {
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	if _, _, _, err := Apply(false, "stack.test", "make test"); err == nil || !strings.Contains(err.Error(), "--repo") {
		t.Fatalf("saved for the user, where nothing reads it: %v", err)
	}
}

func TestSpans(t *testing.T) {
	for _, c := range []struct {
		key, value string
		ok         bool
	}{
		{"session.max", "19", false}, {"session.max", "20", true}, {"session.max", "101", false},
		{"auto.max_per_day", "0", true}, {"auto.max_per_day", "49", false}, {"auto.max_per_day", "200", true},
		{"usage.interval", "0", false}, {"usage.interval", "5", true}, {"usage.timeout", "121", false}, {"usage.timeout", "many", false},
		{"warden.max", "0", false}, {"session.goal_max_turns", "0", true}, {"session.goal_max_turns", "-1", false},
	} {
		if _, err := typed(c.key, c.value); (err == nil) != c.ok {
			t.Errorf("%s=%s: %v", c.key, c.value, err)
		}
	}
	for k := range spans {
		if !numbers[k] {
			t.Errorf("%s has limits but is not a number", k)
		}
	}
}
