package roster

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

func TestCheapModelStaysOnTheHarnessAndProvider(t *testing.T) {
	t.Parallel()
	r := Roster{Models: []Entry{
		{ID: "claude:anthropic/opus", Harness: "claude", Provider: "anthropic", Model: "opus", Tier: Strong},
		{ID: "claude:mygw/small", Harness: "claude", Provider: "mygw", Model: "small", Tier: Cheap},
		{ID: "claude:anthropic/haiku", Harness: "claude", Provider: "anthropic", Model: "haiku", Tier: Cheap},
		{ID: "opencode:deepseek/chat", Harness: "opencode", Provider: "deepseek", Model: "chat", Tier: Cheap},
	}}
	for _, c := range []struct{ harness, provider, want string }{
		{"claude", "", "claude:anthropic/haiku"}, // its own vendor, though a gateway's model is listed first
		{"claude", "mygw", "claude:mygw/small"},
		{"claude", "other", ""},
		{"opencode", "", "opencode:deepseek/chat"},
		{"codex", "", ""},
	} {
		if e, ok := r.CheapModel(c.harness, c.provider); e.ID != c.want || ok != (c.want != "") {
			t.Errorf("%s through %q = %q %v, want %q", c.harness, c.provider, e.ID, ok, c.want)
		}
	}
}

// userRoster is a fresh user with one strong model, and the home its store lives in.
func userRoster(t *testing.T) {
	t.Helper()
	t.Setenv("SMITHY_HOME", t.TempDir())
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Chdir(t.TempDir())
	if c, out := runCLI(t, "model", "add", "codex:openai/gpt-5", "--tier=strong", "--roles", "review"); c != 0 {
		t.Fatal(out)
	}
}

func TestCLIRefusesABadEditAndSavesNothing(t *testing.T) {
	userRoster(t)
	before, _ := os.ReadFile(os.Getenv("SMITHY_CONFIG"))
	for _, c := range []struct {
		args string
		code int
		want string
	}{
		{"model", 1, "unknown command"},
		{"models add x", 1, "unknown command"},
		{"model copy codex:openai/gpt-5", 1, "unknown command"},
		{"role copy review", 1, "unknown command"},
		{"model add pi:x/y", 1, "needs --tier"},
		{"model add pi:x/y --tier", 1, "--tier needs a value"},
		{"model add pi:x/y --teir mid", 1, "unknown flag --teir"},
		{"model add --tier mid", 1, "usage: smithy roster model add"},
		{"model set pi:x/y --tier mid", 1, "no model pi:x/y"},
		{"model set codex:openai/gpt-5 --tier best", 1, "best"},
		{"model set codex:openai/gpt-5 --roles nope", 1, "nope"},
		{"model rm pi:x/y", 1, "no model pi:x/y"},
		{"role add review", 1, "role review exists"},
		{"role set triage", 1, "no role triage"},
		{"role add Bad_Name", 1, "bad role name"},
		{"role add triage --spawn nobody", 1, "nobody"},
		{"role add triage --color red", 1, "unknown flag --color"},
		{"role add triage --about", 1, "--about needs a value"},
		{"role add", 1, "usage: smithy roster role add"},
		{"role rm triage", 1, "no role"},
		{"limits max_depth=lots", 1, "want a number"},
		{"limits max_width=3", 1, "unknown limit max_width"},
		{"resolve", 2, "usage: smithy roster resolve"},
		{"resolve review --min best", 2, "best"},
		{"resolve review --max top", 2, "unknown flag --max"},
		{"suggest maybe", 2, "usage: smithy roster suggest"},
	} {
		if code, out := runCLI(t, strings.Fields(c.args)...); code != c.code || !strings.Contains(out, c.want) {
			t.Errorf("%s = %d %q, want %d with %q", c.args, code, out, c.code, c.want)
		}
	}
	if after, _ := os.ReadFile(os.Getenv("SMITHY_CONFIG")); !bytes.Equal(before, after) {
		t.Fatalf("a refused edit changed the settings:\n%s", after)
	}
}

func TestCLISaysABrokenRosterIsBroken(t *testing.T) {
	f := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", f)
	t.Chdir(t.TempDir())
	os.WriteFile(f, []byte(`{"roster":{"models":[{"id":"claude:anthropic/opus","tier":"best"}]}}`), 0o600)
	if c, out := runCLI(t); c != 1 || !strings.Contains(out, "best") {
		t.Fatalf("%d %q", c, out)
	}
}

func TestSuggestCommandAcceptsAndDeclines(t *testing.T) {
	userRoster(t)
	if c, out := runCLI(t, "suggest"); c != 0 || !strings.Contains(out, "no suggestions") {
		t.Fatalf("%d %q", c, out)
	}
	st, err := store.Open(store.DefaultPath())
	if err != nil {
		t.Fatal(err)
	}
	for range SuggestAfter {
		for _, m := range []string{"pi:x/y", "pi:x/z"} {
			if err := Record(st, m, "build", true); err != nil {
				t.Fatal(err)
			}
		}
	}
	st.Close()
	for range 2 { // it stays listed until it is answered
		if c, out := runCLI(t, "suggest"); c != 0 || !strings.Contains(out, "accept pi:x/y build") || !strings.Contains(out, "accept pi:x/z build") {
			t.Fatalf("%d %q", c, out)
		}
	}
	if c, out := runCLI(t, "suggest", "accept", "pi:x/y", "nope"); c != 1 || !strings.Contains(out, `unknown role "nope"`) {
		t.Fatalf("%d %q", c, out)
	}
	if c, out := runCLI(t, "suggest", "accept", "pi:x/y", "build"); c != 0 {
		t.Fatalf("%d %q", c, out)
	}
	if c, out := runCLI(t, "suggest", "decline", "pi:x/z", "build"); c != 0 {
		t.Fatalf("%d %q", c, out)
	}
	if c, out := runCLI(t, "suggest"); c != 0 || !strings.Contains(out, "no suggestions") {
		t.Fatalf("answered, still offered: %d %q", c, out)
	}
	r, err := Current()
	if err != nil {
		t.Fatal(err)
	}
	if e, ok := r.Find("pi:x/y"); !ok || e.Tier != SuggestTier || strings.Join(e.Roles, ",") != "build" {
		t.Fatalf("the accepted model: %+v %v", e, ok)
	}
	if _, ok := r.Find("pi:x/z"); ok {
		t.Fatal("the declined model joined the roster")
	}
}

func TestOnboardSavesOnlyOnAYes(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, answer string
		fail         error
		code, saves  int
		want         string
	}{
		{"yes", "y\n", nil, 0, 1, "saved roster"},
		{"no", "n\n", nil, 0, 0, "not saved"},
		{"input ends", "", nil, 0, 0, "not saved"},
		{"the save fails", "yes\n", errors.New("disk full"), 1, 1, "disk full"},
	} {
		var out bytes.Buffer
		saves := 0
		found := []Found{{Harness: "claude", Tiers: map[Tier]string{Cheap: "haiku", Mid: "sonnet", Strong: "opus", Top: "fable"}}}
		code := Onboard(strings.NewReader(c.answer), &out, found, Roster{}, func(Roster) error { saves++; return c.fail })
		if code != c.code || saves != c.saves || !strings.Contains(out.String(), c.want) {
			t.Errorf("%s: code %d, %d saves:\n%s", c.name, code, saves, out.String())
		}
	}
	var out bytes.Buffer
	if code := Onboard(strings.NewReader("y\n"), &out, nil, Roster{}, func(Roster) error { t.Error("saved"); return nil }); code != 3 || !strings.Contains(out.String(), "no agent harness found") {
		t.Errorf("no harness: %d %q", code, out.String())
	}
}
