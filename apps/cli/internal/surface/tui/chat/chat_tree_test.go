package chat

import (
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/charmbracelet/x/ansi"
)

func plain(rows []string) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = ansi.Strip(r)
	}
	return out
}

func rowAt(rows []string, sub string) int {
	for i, r := range plain(rows) {
		if strings.Contains(r, sub) {
			return i
		}
	}
	return -1
}

func lead(r string) int { return len(r) - len(strings.TrimLeft(r, " ")) }

func startChild(t *testing.T, m *chatView, id, parent, role, model, state string) {
	t.Helper()
	busEv(t, m, daemon.KindSessionStarted, id, api.Session{ID: id, Title: "t-" + id, Agent: "claude", Model: model, Role: role, Parent: parent, Status: state})
}

func TestSidebarShowsTheTreeAtAnyDepth(t *testing.T) {
	t.Parallel()
	m := layoutView(140)
	startChild(t, &m, "a", "s1", "", "", daemon.StatusWorking)
	startChild(t, &m, "b", "a", "", "", daemon.StatusWorking)
	startChild(t, &m, "c", "b", "", "", daemon.StatusWorking)
	rows, urls := m.sideRows()
	a, b, c := rowAt(rows, "t-a"), rowAt(rows, "t-b"), rowAt(rows, "t-c")
	if a < 0 || b < 0 || c < 0 {
		t.Fatalf("a deep child is missing:\n%s", strings.Join(plain(rows), "\n"))
	}
	p := plain(rows)
	if !(lead(p[a]) < lead(p[b]) && lead(p[b]) < lead(p[c])) {
		t.Fatalf("depth is not indented:\n%s", strings.Join(p, "\n"))
	}
	if urls[c] != "session:c" {
		t.Fatalf("deep child does not open its session: %q", urls[c])
	}
}

func TestSidebarGroupsSiblingsOfOneRoleAndModel(t *testing.T) {
	t.Parallel()
	m := layoutView(140)
	startChild(t, &m, "b1", "s1", "build", "deepseek", daemon.StatusDone)
	startChild(t, &m, "b2", "s1", "build", "deepseek", daemon.StatusWorking)
	startChild(t, &m, "b3", "s1", "build", "deepseek", daemon.StatusDone)
	startChild(t, &m, "r1", "s1", "review", "codex", daemon.StatusWorking)
	rows, urls := m.sideRows()
	g := rowAt(rows, "3× build")
	if g < 0 || !strings.Contains(plain(rows)[g], "2/3") {
		t.Fatalf("no group row with progress:\n%s", strings.Join(plain(rows), "\n"))
	}
	if rowAt(rows, "t-b1") < 0 || rowAt(rows, "t-r1") < 0 {
		t.Fatalf("an open group hides its members or a sibling:\n%s", strings.Join(plain(rows), "\n"))
	}
	key, ok := strings.CutPrefix(urls[g], "group:")
	if !ok {
		t.Fatalf("group row does not toggle: %q", urls[g])
	}
	m.sideShut = map[string]bool{key: true}
	rows, _ = m.sideRows()
	if rowAt(rows, "t-b1") >= 0 || rowAt(rows, "3× build") < 0 || rowAt(rows, "t-r1") < 0 {
		t.Fatalf("a shut group still lists its members:\n%s", strings.Join(plain(rows), "\n"))
	}
}

func TestSidebarShowsAFinishedChildsResultLine(t *testing.T) {
	t.Parallel()
	m := layoutView(140)
	startChild(t, &m, "k", "s1", "build", "m", daemon.StatusDone)
	m.into("k", chatMsg{who: "agent", text: "work\ndone: completed\nsummary: added retry\nverdict: ok"})
	rows, _ := m.sideRows()
	k := rowAt(rows, "t-k")
	if k < 0 || k+1 >= len(rows) || !strings.Contains(plain(rows)[k+1], "added retry") {
		t.Fatalf("no result line under the child:\n%s", strings.Join(plain(rows), "\n"))
	}
}

func TestSidebarBreadcrumbListsEveryAncestor(t *testing.T) {
	t.Parallel()
	m := layoutView(140)
	startChild(t, &m, "a", "s1", "", "", daemon.StatusWorking)
	startChild(t, &m, "b", "a", "", "", daemon.StatusWorking)
	m.current = "b"
	rows, urls := m.sideRows()
	root, mid := rowAt(rows, "fix the login"), rowAt(rows, "t-a")
	if root < 0 || mid < 0 || root > mid || urls[root] != "session:s1" || urls[mid] != "session:a" {
		t.Fatalf("ancestors are not listed root first:\n%s", strings.Join(plain(rows), "\n"))
	}
}

func TestResultLineReadsTheStandardResult(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"done: completed\nsummary: one\nsummary: two": "one",
		"done: failed\nverdict: no key":               "failed: no key",
		"first\n\nlast words":                         "last words",
		"":                                            "",
	} {
		if got := resultLine(in); got != want {
			t.Errorf("resultLine(%q) = %q, want %q", in, got, want)
		}
	}
}
