package roster

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

const deepseek = "opencode:deepseek/deepseek-chat"

func tempStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "smithy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestSuggestsAfterThreeSuccessesOnce(t *testing.T) {
	st := tempStore(t)
	r := Propose(claudeOnly(), Roster{Limits: DefaultLimits}).Roster
	var out bytes.Buffer
	Notify(&out, st, r, deepseek, Build, true)
	Notify(&out, st, r, deepseek, Build, false)
	Notify(&out, st, r, deepseek, Build, true)
	if out.Len() != 0 {
		t.Fatalf("suggested after 2 successes: %s", out.String())
	}
	Notify(&out, st, r, deepseek, Build, true)
	if !strings.Contains(out.String(), deepseek) || !strings.Contains(out.String(), "3 times") {
		t.Fatalf("no suggestion after 3: %q", out.String())
	}
	out.Reset()
	Notify(&out, st, r, deepseek, Build, true)
	Notify(&out, st, r, deepseek, Build, true)
	if out.Len() != 0 {
		t.Fatalf("suggested twice: %s", out.String())
	}
	if p, _ := Pending(st, r); len(p) != 1 {
		t.Fatalf("pending = %+v", p)
	}
}

func TestPairInsideRosterIsNeverSuggested(t *testing.T) {
	st := tempStore(t)
	r := Propose(claudeOnly(), Roster{Limits: DefaultLimits}).Roster
	id := "claude:anthropic/claude-sonnet-5"
	var out bytes.Buffer
	for i := 0; i < 4; i++ {
		Notify(&out, st, r, id, Build, true)
	}
	if out.Len() != 0 {
		t.Fatalf("suggested a roster pair: %s", out.String())
	}
	for i := 0; i < 3; i++ {
		Notify(&out, st, r, id, Docs, true)
	}
	if !strings.Contains(out.String(), "claude-sonnet-5 ran docs") || !strings.Contains(out.String(), "docs/mid") {
		t.Fatalf("a roster model with a new role: %q", out.String())
	}
}

func TestDeclinedPairIsNotSuggestedAgain(t *testing.T) {
	st := tempStore(t)
	r := Roster{Limits: DefaultLimits, Roles: builtIns(), Present: true}
	var out bytes.Buffer
	for i := 0; i < 3; i++ {
		Notify(&out, st, r, deepseek, Build, true)
	}
	if err := Decline(st, deepseek, Build); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	for i := 0; i < 10; i++ {
		Notify(&out, st, r, deepseek, Build, true)
	}
	if out.Len() != 0 {
		t.Fatalf("declined pair suggested again: %s", out.String())
	}
	if p, _ := Pending(st, r); len(p) != 0 {
		t.Fatalf("declined pair pending: %+v", p)
	}
}

func TestAcceptAddsModelAndRole(t *testing.T) {
	st := tempStore(t)
	r := Roster{Limits: DefaultLimits, Roles: builtIns(), Present: true}
	for i := 0; i < 3; i++ {
		Notify(&bytes.Buffer{}, st, r, deepseek, Build, true)
	}
	if err := Accept(st, &r, deepseek, Build); err != nil {
		t.Fatal(err)
	}
	e, ok := r.Find(deepseek)
	if !ok || e.Tier != SuggestTier || len(e.Roles) != 1 || e.Roles[0] != Build {
		t.Fatalf("entry = %+v", e)
	}
	if err := Validate(mustJSON(t, r)); err != nil {
		t.Error(err)
	}
	if p, _ := Pending(st, r); len(p) != 0 {
		t.Errorf("accepted pair pending: %+v", p)
	}
	if err := Accept(st, &r, deepseek, "nope"); err == nil {
		t.Error("accepted an unknown role")
	}
}
