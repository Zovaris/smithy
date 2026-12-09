package tasktree

import (
	"path/filepath"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

func openStore(t *testing.T) (*Store, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "smithy.db")
	st, err := store.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return New(st.DB()), p
}

func TestInsertGetAndTerminalNeverChanges(t *testing.T) {
	s, _ := openStore(t)
	if err := s.Insert(Task{ID: "t1", Depth: 1, Role: "build", State: Submitted, Attempts: []string{"a"}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get("t1")
	if err != nil || got.State != Submitted || got.Role != "build" || len(got.Attempts) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if ok, err := s.Move("t1", Completed, func(t *Task) { t.Result = "done: ok" }); !ok || err != nil {
		t.Fatalf("move to completed: %v %v", ok, err)
	}
	if ok, _ := s.Move("t1", Working, nil); ok {
		t.Fatal("a terminal task changed state")
	}
	if got, _ := s.Get("t1"); got.State != Completed || got.Result != "done: ok" {
		t.Fatalf("got %+v", got)
	}
}

func TestTasksSurviveReopen(t *testing.T) {
	s, p := openStore(t)
	if err := s.Insert(Task{ID: "t1", Depth: 1, State: Working}); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if got, err := New(st.DB()).Get("t1"); err != nil || got.State != Working {
		t.Fatalf("after reopen: %+v %v", got, err)
	}
}

func TestSubtree(t *testing.T) {
	s, _ := openStore(t)
	for _, x := range []Task{{ID: "a", Depth: 1}, {ID: "b", Parent: "a", Depth: 2}, {ID: "c", Parent: "b", Depth: 3}, {ID: "d", Depth: 1}} {
		x.State = Working
		if err := s.Insert(x); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := s.Subtree("a")
	if err != nil || len(ids) != 3 || ids[0] != "a" {
		t.Fatalf("subtree %v %v", ids, err)
	}
}
