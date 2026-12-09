package usage

import "testing"

func sum(p []ContextItem) int64 {
	n := int64(0)
	for _, i := range p {
		n += i.Tokens
	}
	return n
}

func TestBalanceSmallResidualGoesToOther(t *testing.T) {
	t.Parallel()
	got := Balance([]ContextItem{{Name: PartSystem, Tokens: 900}, {Name: PartSkills, Tokens: 0}, {Name: PartMessages, Tokens: 50}}, 1000)
	if sum(got) != 1000 || len(got) != 3 || got[2].Name != PartOther || got[2].Tokens != 50 {
		t.Fatalf("got %+v", got)
	}
}

func TestBalanceLargeResidualScales(t *testing.T) {
	t.Parallel()
	got := Balance([]ContextItem{{Name: PartSystem, Tokens: 100}, {Name: PartTools, Tokens: 300}}, 1000)
	if sum(got) != 1000 || len(got) != 2 || got[0].Tokens != 250 || got[1].Tokens != 750 {
		t.Fatalf("got %+v", got)
	}
}

func TestBalanceOverEstimateScalesDown(t *testing.T) {
	t.Parallel()
	got := Balance([]ContextItem{{Name: PartSystem, Tokens: 3000}, {Name: PartMessages, Tokens: 1000}}, 2000)
	if sum(got) != 2000 || got[0].Tokens != 1500 {
		t.Fatalf("got %+v", got)
	}
}

func TestBalanceUnmeasuredKeepsEstimates(t *testing.T) {
	t.Parallel()
	got := Balance([]ContextItem{{Name: PartSystem, Tokens: 10}, {Name: PartTools, Tokens: 0}}, 0)
	if len(got) != 1 || got[0].Tokens != 10 {
		t.Fatalf("got %+v", got)
	}
}

func TestPartsFallsBackToLegacyFields(t *testing.T) {
	t.Parallel()
	r := ContextReport{System: 5, Tools: 7, ToolsKnown: true, History: 3}
	got := r.Categories()
	if len(got) != 3 || got[1].Name != PartTools || got[2].Name != PartMessages {
		t.Fatalf("got %+v", got)
	}
}
