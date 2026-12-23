package roster

import (
	"strings"
	"testing"
)

func topRoster(t *testing.T, models string) Roster {
	t.Helper()
	r, err := Load(src(map[string]string{"roster": `{"models":[` + models + `]}`}))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTopTierIsAboveStrong(t *testing.T) {
	t.Parallel()
	if Top.Rank() <= Strong.Rank() {
		t.Fatalf("top rank %d, strong rank %d", Top.Rank(), Strong.Rank())
	}
	if _, err := ParseTier("top"); err != nil {
		t.Fatal(err)
	}
	if err := Validate(`{"models":[{"id":"claude:anthropic/fable","tier":"top","roles":["decide"]}]}`); err != nil {
		t.Fatal(err)
	}
}

func TestDecideResolvesAtTop(t *testing.T) {
	t.Parallel()
	r := topRoster(t, `{"id":"claude:anthropic/opus","tier":"strong","roles":["decide","build"]},{"id":"claude:anthropic/fable","tier":"top","roles":["decide"]}`)
	e, _, err := Resolve(r, Decide, Cheap, nil)
	if err != nil || e.ID != "claude:anthropic/fable" {
		t.Fatalf("decide = %s %v", e.ID, err)
	}
	e, _, err = ResolveDecide(r, nil)
	if err != nil || e.ID != "claude:anthropic/fable" {
		t.Fatalf("consult = %s %v", e.ID, err)
	}
}

func TestDecideFallsBackToStrongWithNoTop(t *testing.T) {
	t.Parallel()
	r := topRoster(t, `{"id":"claude:anthropic/sonnet","tier":"mid","roles":["decide"]},{"id":"claude:anthropic/opus","tier":"strong","roles":["decide"]}`)
	e, why, err := Resolve(r, Decide, Cheap, nil)
	if err != nil || e.ID != "claude:anthropic/opus" {
		t.Fatalf("decide = %s %v", e.ID, err)
	}
	if !strings.Contains(strings.Join(why, ";"), "no top model") {
		t.Errorf("the fallback is not said: %v", why)
	}
}

func TestTopModelOnlyServesDecide(t *testing.T) {
	t.Parallel()
	r := topRoster(t, `{"id":"claude:anthropic/fable","tier":"top","roles":["decide","build","review"]}`)
	for _, role := range []string{Build, Review} {
		for _, min := range Tiers {
			if e, _, err := Resolve(r, role, min, nil); err == nil {
				t.Errorf("role %s at %s resolved to top model %s", role, min, e.ID)
			}
		}
	}
}

func TestChainDropsTopForOtherRoles(t *testing.T) {
	t.Parallel()
	r := topRoster(t, `{"id":"claude:anthropic/opus","tier":"strong","roles":["build","decide"],"fallback":["claude:anthropic/fable"]},{"id":"claude:anthropic/fable","tier":"top","roles":["decide"]}`)
	if c := r.Chain(r.Models[0], Build); len(c) != 1 {
		t.Errorf("build chain = %v", c)
	}
	if c := r.Chain(r.Models[0], Decide); len(c) != 2 {
		t.Errorf("decide chain = %v", c)
	}
}
