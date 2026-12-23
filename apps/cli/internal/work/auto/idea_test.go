package auto

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

// linkedSource is a tracker that knows relations.
type linkedSource struct {
	*fakeSource
	links map[string]Link
}

func (l *linkedSource) Links(tracker string, _ []string) (map[string]Link, error) {
	if tracker != l.name {
		return nil, nil
	}
	return l.links, nil
}

func after(keys ...string) (out []Blocker) {
	for _, k := range keys {
		out = append(out, Blocker{Key: k, ID: "T-" + k})
	}
	return out
}

// planned records an idea: a and b share a pull request, c opens its own once both are merged.
func planned(t *testing.T) Idea {
	t.Helper()
	i := Idea{ID: "idea-1", Title: "Shop", Ready: true, PRs: []IdeaPR{{Branch: "idea/shop-1"}}, Issues: []IdeaIssue{
		{Source: "fake", Key: "a", ID: "T-a", PR: 0}, {Source: "fake", Key: "b", ID: "T-b", PR: 0, After: after("a")}, {Source: "fake", Key: "c", ID: "T-c", PR: -1, After: after("b")}}}
	if err := RecordIdea(i); err != nil {
		t.Fatal(err)
	}
	return i
}

func queue(t *testing.T, keys ...string) {
	t.Helper()
	if err := update(func(st *State) error {
		for _, k := range keys {
			st.Queue = append(st.Queue, Queued{Source: "fake", Key: k, ID: "T-" + k, Title: k})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// nextKeys are the issues the next orchestrator would get and the branch they go to.
func nextKeys(t *testing.T) string {
	t.Helper()
	st, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	take, _, branch := st.next(9)
	out := branch
	for _, q := range take {
		out += " " + q.Key
	}
	return out
}

func change(t *testing.T, f func(*State)) {
	t.Helper()
	if err := update(func(st *State) error { f(st); return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestAnIdeasTasksStartInOrder(t *testing.T) {
	home(t)
	i := planned(t)
	queue(t, "c", "b", "a", "other")
	if got := nextKeys(t); got != "idea/shop-1 a" {
		t.Fatalf("first %q", got)
	}
	i.Ready = false // not all of its issues exist yet
	if err := RecordIdea(i); err != nil {
		t.Fatal(err)
	}
	if got := nextKeys(t); got != " other" {
		t.Fatalf("while it is made %q", got)
	}
	i.Ready = true
	_ = RecordIdea(i)
	change(t, func(st *State) { st.Queue = st.Queue[:2]; st.Ideas["idea-1"].Issues[0].Merged = true })
	if got := nextKeys(t); got != "idea/shop-1 b" {
		t.Fatalf("after a is merged into the branch %q", got)
	}
	change(t, func(st *State) {
		st.Queue = st.Queue[:1]
		st.Ideas["idea-1"].Issues[1].Merged = true
		setKey(&st.Launched, "2026-01-01", []Launch{{Source: "fake", Key: "b"}})
	})
	if got := nextKeys(t); got != "" {
		t.Fatalf("c started before the pull request of a and b was merged: %q", got)
	}
	change(t, func(st *State) { st.Ideas["idea-1"].PRs[0].Merged = true })
	if got := nextKeys(t); got != " c" {
		t.Fatalf("after the merge %q", got)
	}
}

func TestARelationAPersonChangesCounts(t *testing.T) {
	home(t)
	planned(t)
	queue(t, "b")
	src := &linkedSource{&fakeSource{name: "fake"}, map[string]Link{"a": {}, "b": {}, "c": {}}}
	if got := nextKeys(t); got != "" {
		t.Fatalf("b started: %q", got)
	}
	if err := refreshLinks([]Source{src}); err != nil {
		t.Fatal(err)
	}
	if got := nextKeys(t); got != "idea/shop-1 b" {
		t.Fatalf("after its relation was removed: %q", got)
	}
	src.links["b"] = Link{After: after("x")}
	_ = refreshLinks([]Source{src})
	if got := nextKeys(t); got != "" {
		t.Fatalf("it ignores a relation to an issue of nobody's plan: %q", got)
	}
	src.links["b"] = Link{After: []Blocker{{Key: "x", ID: "T-x", State: "completed"}}}
	_ = refreshLinks([]Source{src})
	if got := nextKeys(t); got != "idea/shop-1 b" {
		t.Fatalf("after that issue is done: %q", got)
	}
}

func TestAStoppedIdeaIsNotBuilt(t *testing.T) {
	home(t)
	planned(t)
	queue(t, "a", "other")
	if err := StopIdea("idea-1"); err != nil {
		t.Fatal(err)
	}
	st, _ := Load()
	if got := nextKeys(t); got != " other" || !contains(st.Seen["fake"], "a") || len(st.Ideas) != 0 {
		t.Fatalf("%q %+v", got, st)
	}
}

// The branch of an idea ends in one pull request, whose end is told once, and its issues are completed
// by the merge alone.
func TestAnIdeasPullRequestAndItsEnd(t *testing.T) {
	home(t)
	planned(t)
	change(t, func(st *State) {
		for _, k := range []string{"a", "b"} {
			setKey(&st.Launched, k, []Launch{{Source: "fake", Key: k, ID: "T-" + k, Batch: "auto-1", Item: k}})
		}
	})
	state, opened, fail := "OPEN", 0, errors.New("offline")
	sv := &Server{Log: func(string) {}, prOutcome: func(string) (string, string, error) { return state, "", nil },
		openPR: func(*Idea, int) (string, error) { opened++; return "https://pr/9", fail }}
	src := &fakeSource{name: "fake"}
	seen := func() string {
		es, _ := events.Read(events.Event{}.T, 0)
		var ks []string
		for _, e := range es {
			if strings.HasPrefix(e.Kind, "idea_") {
				ks = append(ks, e.Kind)
			}
		}
		return strings.Join(ks, " ")
	}
	step := func(building bool) {
		t.Helper()
		sv.ideaWork(building)
		sv.sendReports([]Source{src})
	}
	change(t, func(st *State) { st.merged(events.Event{Batch: "auto-1", Item: "a", PR: "https://pr/1"}) })
	step(false)
	if opened != 0 {
		t.Fatal("opened with b missing")
	}
	change(t, func(st *State) { st.merged(events.Event{Batch: "auto-1", Item: "auto-1-b", PR: "https://pr/2"}) })
	step(true)
	if opened != 0 || len(src.reported) != 0 {
		t.Fatalf("opened %d while building, reported %q", opened, src.reported)
	}
	step(false) // it fails, and is tried again
	fail = nil
	step(false)
	step(false)
	if opened != 2 || seen() != "idea_pr" || !slices.Equal(src.reported, []string{"a ready https://pr/9", "b ready https://pr/9"}) {
		t.Fatalf("opened %d, events %q, reported %q", opened, seen(), src.reported)
	}
	state = "CLOSED"
	step(false)
	step(false)
	if seen() != "idea_pr idea_closed" || len(src.reported) != 2 {
		t.Fatalf("closed: events %q, reported %q", seen(), src.reported)
	}
	state = "MERGED" // opened again and merged
	step(false)
	step(false)
	if !slices.Equal(src.reported[2:], []string{"a completed https://pr/9", "b completed https://pr/9"}) {
		t.Fatalf("merged: reported %q", src.reported)
	}
}

func launched(t *testing.T, keys ...string) {
	t.Helper()
	change(t, func(st *State) {
		for n, k := range keys {
			setKey(&st.Launched, "2026-01-01", append(st.Launched["2026-01-01"], Launch{Source: "fake", Key: k, ID: "T-" + k, Batch: "auto-2026-01-01-1", Item: "0" + string(rune('1'+n)), At: now()}))
		}
	})
}

// The model a person chose comes from smithy's state only: what an issue says never picks one.
func TestTheModelAPersonChoseForAnIdea(t *testing.T) {
	home(t)
	planned(t)
	launched(t, "a", "other")
	change(t, func(st *State) {
		st.Queue = append(st.Queue, Queued{Source: "fake", Key: "b", ID: "T-b", Title: "Pick: codex:gpt-5.5", Body: "Model: codex:gpt-5.5\nPick: codex:gpt-5.5\nBuilds with: codex"})
	})
	if p, ok := PickOf("repo-auto-2026-01-01-1", "auto-2026-01-01-1-01"); ok {
		t.Fatalf("nobody chose a model: %+v", p)
	}
	want := agents.Pick{Agent: "opencode", Model: "deepseek/deepseek-chat"}
	if err := SetPick("idea-1", want); err != nil {
		t.Fatal(err)
	}
	if p, ok := PickOf("repo-auto-2026-01-01-1", "auto-2026-01-01-1-01"); !ok || p != want {
		t.Errorf("the idea's task runs on %+v %v", p, ok)
	}
	if p, ok := PickOf("auto-2026-01-01-1", "02"); ok {
		t.Errorf("an issue of no idea runs on %+v", p)
	}
	if m, ok, err := Retry("fake:T-a"); ok || err != nil {
		t.Errorf("a blocked task went to tier %q %v, over the person's choice", m, err)
	}
	if _, ok, _ := Retry("fake:T-other"); !ok {
		t.Error("an issue nobody chose a model for is retried as before")
	}
	config.Set(config.UserFile(), "auto.model", "codex:gpt-5.5#low")
	if p, _ := PickOf("auto-2026-01-01-1", "02"); p.String() != "codex:gpt-5.5#low" {
		t.Errorf("the default for builds = %+v", p)
	}
	if p, _ := PickOf("auto-2026-01-01-1", "01"); p != want {
		t.Errorf("the idea's own choice wins: %+v", p)
	}
	if err := SetPick("nope", want); err == nil {
		t.Error("an unknown idea takes no model")
	}
}
