package stats

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestEmptyStateWrapsInsteadOfCutting(t *testing.T) {
	fixture(t)
	m := newTest(130, 40, func(time.Time) Snapshot { return Snapshot{} })
	m.view = vAgents
	out := strings.Join(strings.Fields(ansi.Strip(m.View().Content)), " ")
	if !strings.Contains(out, "log preview.") {
		t.Fatalf("the agents empty state is cut:\n%s", ansi.Strip(m.View().Content))
	}
}
