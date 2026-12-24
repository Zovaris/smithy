package auto

import (
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// The model a person chose comes from their settings only: what an issue says never picks one.
func TestTheModelAPersonChoseForBuilds(t *testing.T) {
	home(t)
	if err := update(func(st *State) error {
		st.Launched = map[string][]Launch{"2026-01-01": {{Source: "fake", Key: "a", ID: "T-a", Batch: "auto-2026-01-01-1", Item: "01", At: now()}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if p, ok := PickOf("repo-auto-2026-01-01-1", "auto-2026-01-01-1-01"); ok {
		t.Fatalf("nobody chose a model: %+v", p)
	}
	if err := config.Set(config.UserFile(), "auto.model", "codex:gpt-5.5#low"); err != nil {
		t.Fatal(err)
	}
	for _, x := range [][2]string{{"repo-auto-2026-01-01-1", "auto-2026-01-01-1-01"}, {"auto-2026-01-01-1", "01"}} {
		if p, ok := PickOf(x[0], x[1]); !ok || p.String() != "codex:gpt-5.5#low" {
			t.Errorf("%v runs on %+v", x, p)
		}
	}
	if p, ok := PickOf("shop", "01"); ok {
		t.Errorf("a batch of the user's own runs on %+v", p)
	}
	if m, ok, err := Retry("fake:T-a"); ok || err != nil {
		t.Errorf("a blocked task went to tier %q %v, over the person's choice", m, err)
	}
}
