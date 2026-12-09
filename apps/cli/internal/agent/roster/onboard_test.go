package roster

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func claudeOnly() []Found {
	return []Found{{Harness: "claude", Tiers: map[Tier]string{Strong: "claude-opus-5", Mid: "claude-sonnet-5", Cheap: "claude-haiku-5"}}}
}

func TestClassicPresetForOneHarness(t *testing.T) {
	p := Propose(claudeOnly(), Roster{Limits: DefaultLimits})
	if !p.Classic || len(p.Roster.Models) != 3 {
		t.Fatalf("proposal = %+v", p)
	}
	by := map[Tier]Entry{}
	for _, e := range p.Roster.Models {
		by[e.Tier] = e
	}
	if by[Strong].ID != "claude:anthropic/claude-opus-5" || !slices.Contains(by[Strong].Roles, Orchestrate) || !slices.Contains(by[Strong].Roles, Decide) {
		t.Errorf("strong = %+v", by[Strong])
	}
	if !slices.Contains(by[Mid].Roles, Build) || !slices.Contains(by[Mid].Roles, Review) || !slices.Contains(by[Cheap].Roles, Explore) {
		t.Errorf("mid/cheap = %+v %+v", by[Mid], by[Cheap])
	}
	if len(p.NoModel) != 0 {
		t.Errorf("roles without a model: %v", p.NoModel)
	}
	if _, err := p.Roster.JSON(); err != nil {
		t.Fatal(err)
	}
	if err := Validate(mustJSON(t, p.Roster)); err != nil {
		t.Errorf("preset does not validate: %v", err)
	}
}

func mustJSON(t *testing.T, r Roster) string {
	t.Helper()
	b, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTwoHarnessesAreNotClassicAndFlagEmptyRoles(t *testing.T) {
	found := []Found{
		{Harness: "claude", Tiers: map[Tier]string{Strong: "claude-opus-5"}},
		{Harness: "opencode", Tiers: map[Tier]string{Cheap: "deepseek/deepseek-chat"}, Models: []string{"deepseek/deepseek-chat", "deepseek/reasoner"}},
	}
	p := Propose(found, Roster{Limits: DefaultLimits})
	if p.Classic {
		t.Error("two harnesses are not classic")
	}
	if !slices.Contains(p.NoModel, Build) || !slices.Contains(p.NoModel, Review) {
		t.Errorf("empty roles = %v", p.NoModel)
	}
	if !slices.Equal(p.Unassigned, []string{"opencode:deepseek/reasoner"}) {
		t.Errorf("unassigned = %v", p.Unassigned)
	}
}

func TestRerunKeepsUserEditsAndShowsOnlyTheDiff(t *testing.T) {
	cur := Propose(claudeOnly(), Roster{Limits: DefaultLimits}).Roster
	cur.Models[0].Roles = []string{Orchestrate}
	cur.Models[0].Tier = Mid
	found := append(claudeOnly(), Found{Harness: "codex", Tiers: map[Tier]string{Strong: "gpt-5"}})
	p := Propose(found, cur)
	d := Diff(cur, p.Roster)
	if len(d) != 1 || !strings.HasPrefix(d[0], "+ codex:openai/gpt-5") {
		t.Fatalf("diff = %v", d)
	}
	if p.Roster.Models[0].Tier != Mid || len(p.Roster.Models[0].Roles) != 1 {
		t.Errorf("user's edit lost: %+v", p.Roster.Models[0])
	}
	if d := Diff(p.Roster, Propose(found, p.Roster).Roster); len(d) != 0 {
		t.Errorf("third run changes: %v", d)
	}
}

func TestDiffShowsRemovedAndChanged(t *testing.T) {
	a := Roster{Limits: DefaultLimits, Models: []Entry{{ID: "pi:a/b", Tier: Cheap, Roles: []string{Build}}, {ID: "pi:a/c", Tier: Cheap}}}
	b := Roster{Limits: DefaultLimits, Models: []Entry{{ID: "pi:a/b", Tier: Mid, Roles: []string{Build}}}}
	d := strings.Join(Diff(a, b), "|")
	if !strings.Contains(d, "~ pi:a/b  cheap -> mid") || !strings.Contains(d, "- pi:a/c") {
		t.Errorf("diff = %s", d)
	}
}

func TestOnboardAsksThenSavesOnYes(t *testing.T) {
	var saved *Roster
	var out bytes.Buffer
	save := func(r Roster) error { saved = &r; return nil }
	found := []Found{{Harness: "claude"}}
	in := strings.NewReader("claude-opus-5\nclaude-sonnet-5\n\n\ny\n")
	if rc := Onboard(in, &out, found, Roster{Limits: DefaultLimits}, save); rc != 0 {
		t.Fatalf("rc %d: %s", rc, out.String())
	}
	if saved == nil || len(saved.Models) != 2 {
		t.Fatalf("saved = %+v\n%s", saved, out.String())
	}
	saved = nil
	out.Reset()
	if rc := Onboard(strings.NewReader("a\n\n\n\nn\n"), &out, []Found{{Harness: "claude"}}, Roster{Limits: DefaultLimits}, save); rc != 0 || saved != nil {
		t.Fatalf("saved on no: %+v", saved)
	}
	if rc := Onboard(strings.NewReader(""), &out, nil, Roster{}, save); rc != 3 {
		t.Errorf("no harness: rc %d", rc)
	}
}

func TestOnboardProposesTopForDecide(t *testing.T) {
	p := Propose([]Found{{Harness: "claude", Tiers: map[Tier]string{Strong: "claude-opus-5", Top: "claude-fable-5"}}}, Roster{Limits: DefaultLimits})
	e, ok := p.Roster.Find("claude:anthropic/claude-fable-5")
	if !ok || e.Tier != Top || !slices.Equal(e.Roles, []string{Decide}) {
		t.Fatalf("top model = %+v (%v)", e, ok)
	}
}

func TestReportWithNothingFound(t *testing.T) {
	var out bytes.Buffer
	Propose([]Found{{Harness: "claude"}}, Roster{Limits: DefaultLimits}).Report(&out, Roster{Limits: DefaultLimits})
	if strings.Contains(out.String(), "already has these models") || !strings.Contains(out.String(), "nothing to propose") {
		t.Errorf("report = %s", out.String())
	}
}

func TestTierListIsReadable(t *testing.T) {
	got := TierList(map[Tier]string{Cheap: "haiku", Strong: "opus"})
	if got != "cheap haiku, strong opus" {
		t.Errorf("got %q", got)
	}
	if TierList(nil) != "none set" {
		t.Errorf("empty = %q", TierList(nil))
	}
}
