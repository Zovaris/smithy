package daemon

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

func TestShortHistoryJoinsAnswersAndDropsWhatIsReplaced(t *testing.T) {
	t.Parallel()
	sv, _ := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	put := func(kind, session string, v any) {
		t.Helper()
		if _, err := sv.Append(kind, session, v); err != nil {
			t.Fatal(err)
		}
	}
	text := func(s, v string) { put(KindSessionText, s, map[string]string{"text": v}) }
	text("a", "One ")
	text("a", "\"two\" ")
	text("b", "x")
	text("a", "\\ three\n")
	put(KindSessionDiff, "a", map[string]string{"stat": "old"})
	put("event", "", map[string]string{"kind": "usage"})
	text("a", "four")
	put(KindSessionTool, "a", map[string]string{"name": "Read"})
	text("a", "five")
	put(KindAsked, "", map[string]string{"id": "perm:a/1"})
	text("a", " six")
	put(KindSessionDiff, "a", map[string]string{"stat": "new"})
	put(KindSessionText, "b", map[string]string{"text": "y", "note": "more"})
	for i := range historyLogs + 5 {
		put("log", "", map[string]int{"line": i})
	}
	items, err := sv.shortHistory(0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	logs, last := 0, int64(0)
	for _, it := range items {
		e := it.Data.(store.Event)
		if it.Seq <= last || e.Seq != it.Seq {
			t.Fatalf("seq %d after %d", it.Seq, last)
		}
		if last = it.Seq; e.Kind == "log" {
			logs++
			continue
		}
		got = append(got, fmt.Sprintf("%d %s%s %s", e.Seq, e.Kind, e.Session, e.Data))
	}
	want := []string{
		`1 session_texta {"text":"One "}`,
		`3 session_textb {"text":"x"}`,
		`4 session_texta {"text":"\"two\" \\ three\n"}`,
		`7 session_texta {"text":"four"}`,
		`8 session_toola {"name":"Read"}`,
		`9 session_texta {"text":"five"}`,
		`10 decision_asked {"id":"perm:a/1"}`,
		`11 session_texta {"text":" six"}`,
		`12 session_diffa {"stat":"new"}`,
		`13 session_textb {"note":"more","text":"y"}`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if logs != historyLogs {
		t.Fatalf("%d log lines", logs)
	}
}

// A start passes over the words and the diffs of every answer, and still knows the newest seq.
func TestStartSkipsWhatItDoesNotApply(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "s.db")
	sv, _ := newTest(t, p)
	_, _ = sv.Append(KindSessionStarted, "s-1", Session{ID: "s-1", Agent: "claude", Dir: "/x", Status: StatusDone})
	last, _ := sv.Append(KindSessionText, "s-1", map[string]string{"text": "hello"})
	again, _ := newTest(t, p)
	if again.lastSeq != last || again.scanned != last || again.sessions["s-1"] == nil {
		t.Fatalf("last %d scanned %d, want %d", again.lastSeq, again.scanned, last)
	}
}
