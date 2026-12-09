package roster

import (
	"strings"
	"testing"
)

func TestMigrateTiersAndRoles(t *testing.T) {
	t.Parallel()
	get := src(map[string]string{
		"models":          `{"claude-cli":{"cheap":"haiku","mid":"sonnet","strong":"opus","judge":"fable"},"opencode":{"cheap":"deepseek/deepseek-chat"}}`,
		"roles.strong":    "codex:gpt-5,claude:opus",
		"roles.decisions": "claude:opus",
	})
	r, ok, err := Migrate(get)
	if err != nil || !ok {
		t.Fatalf("migrate: %v %v", ok, err)
	}
	if !r.Present {
		t.Error("migrated roster must be present")
	}
	by := map[string]Entry{}
	for _, e := range r.Models {
		by[e.ID] = e
	}
	haiku, has := by["claude:anthropic/haiku"]
	if !has || haiku.Tier != Cheap || !contains(haiku.Roles, Build) {
		t.Errorf("haiku = %+v (%v)", haiku, r.Models)
	}
	if e := by["opencode:deepseek/deepseek-chat"]; e.Tier != Cheap {
		t.Errorf("opencode = %+v", e)
	}
	if e := by["claude:anthropic/fable"]; e.Tier != Strong || !contains(e.Roles, Decide) {
		t.Errorf("judge must become decide on strong: %+v", e)
	}
	opus := by["claude:anthropic/opus"]
	if opus.Tier != Strong {
		t.Errorf("tier from models.* wins: %+v", opus)
	}
	if !contains(opus.Roles, Decide) {
		t.Errorf("roles from roles.* win: %+v", opus)
	}
	gpt := by["codex:openai/gpt-5"]
	if gpt.Tier != Strong || !contains(gpt.Fallback, "claude:anthropic/opus") {
		t.Errorf("chain head keeps its fallbacks: %+v", gpt)
	}
	b, _ := r.JSON()
	if err := Validate(string(b)); err != nil {
		t.Errorf("migrated roster invalid: %v\n%s", err, b)
	}
}

func TestMigrateNothingOrAlreadyThere(t *testing.T) {
	t.Parallel()
	if _, ok, _ := Migrate(src(nil)); ok {
		t.Error("nothing to migrate must report false")
	}
	if _, ok, _ := Migrate(src(map[string]string{"roster": `{}`, "models": `{"codex":{"cheap":"x"}}`})); ok {
		t.Error("an existing roster is never migrated again")
	}
}

func TestDeprecatedKeys(t *testing.T) {
	t.Parallel()
	get := src(map[string]string{"roster": `{}`, "models": `{"codex":{"cheap":"x"}}`, "roles.cheap": "codex:x"})
	d := Deprecated(get)
	if !strings.Contains(strings.Join(d, ","), "models") || !strings.Contains(strings.Join(d, ","), "roles.cheap") {
		t.Errorf("deprecated = %v", d)
	}
	if d := Deprecated(src(map[string]string{"models": `{"codex":{"cheap":"x"}}`})); len(d) != 0 {
		t.Errorf("before a roster the old keys still work: %v", d)
	}
}

func TestMigrateSkipsUnknownHarness(t *testing.T) {
	t.Parallel()
	r, _, err := Migrate(src(map[string]string{
		"models": `{"unknown":{"mid":"midm"},"claude-cli":{"mid":"sonnet"}}`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range r.Models {
		if strings.HasPrefix(e.ID, "unknown:") {
			t.Errorf("a model saved outside any harness must not become %s", e.ID)
		}
	}
}
