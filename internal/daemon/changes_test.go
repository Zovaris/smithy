//go:build harness

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/internal/testkit"
)

func TestChangesPushOnlyWhenChangedAndCacheGH(t *testing.T) {
	sv, url, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) { return "ok", nil })
	dir := t.TempDir()
	code, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+dir+`","message":"hi"}`)
	if code != 201 {
		t.Fatalf("start %d", code)
	}
	id := m["id"].(string)
	waitStatus(t, sv, id, StatusDone)
	now := time.Unix(1000, 0)
	added, ghCalls := 3, 0
	sv.Changes = &Changes{
		Git: func(string) (string, int, int, int, bool) { return "feat/x", added, 1, 2, true },
		PRs: func(_, branch string) (*ChangePR, []ChangePR, error) {
			ghCalls++
			return &ChangePR{Number: 7, Title: "X", URL: "https://github.com/a/b/pull/7", Branch: branch, Checks: "pending"}, []ChangePR{{Number: 3, URL: "u3"}}, nil
		},
		GHEvery: time.Minute, GHGap: 10 * time.Second, Now: func() time.Time { return now },
	}
	seq := sv.lastSeqNow()
	sv.refreshChanges(id, false)
	sv.refreshChanges(id, false)
	if n := countKind(t, sv, seq, KindSessionChanges); n != 1 || ghCalls != 1 {
		t.Fatalf("%d events, %d gh calls; want 1, 1", n, ghCalls)
	}
	added = 5
	sv.refreshChanges(id, true)
	if n := countKind(t, sv, seq, KindSessionChanges); n != 2 || ghCalls != 1 {
		t.Fatalf("%d events, %d gh calls: a forced refresh inside the gap reuses gh", n, ghCalls)
	}
	now = now.Add(11 * time.Second)
	sv.refreshChanges(id, true)
	if ghCalls != 2 {
		t.Fatalf("gh calls %d after the gap", ghCalls)
	}
	evs, _ := sv.st.Since(seq)
	var got SessionChanges
	for _, e := range evs {
		if e.Kind == KindSessionChanges {
			_ = json.Unmarshal(e.Data, &got)
		}
	}
	if !got.GH || got.PR == nil || got.PR.Number != 7 || got.Added != 5 || got.Files != 2 || len(got.Mine) != 1 {
		t.Fatalf("changes %+v", got)
	}
}

func TestChangesWithoutGHHideThePRs(t *testing.T) {
	sv, url, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) { return "ok", nil })
	code, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`","message":"hi"}`)
	if code != 201 {
		t.Fatalf("start %d", code)
	}
	id := m["id"].(string)
	waitStatus(t, sv, id, StatusDone)
	sv.Changes = &Changes{
		Git: func(string) (string, int, int, int, bool) { return "main", 0, 0, 0, true },
		PRs: func(string, string) (*ChangePR, []ChangePR, error) { return nil, nil, errors.New("gh: not found") },
	}
	sv.refreshChanges(id, false)
	sv.mu.Lock()
	c := sv.sessions[id].changes
	sv.mu.Unlock()
	if c == nil || c.GH || c.Branch != "main" {
		t.Fatalf("changes %+v", c)
	}
}

func TestGitChangesCountsLinesAndUntracked(t *testing.T) {
	dir := t.TempDir()
	testkit.Git(t, dir, "init", "-q", "-b", "work")
	f := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(f, []byte("1\n2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	testkit.Git(t, dir, "add", ".")
	testkit.Git(t, dir, "-c", "user.email=a@b", "-c", "user.name=a", "commit", "-qm", "x")
	_ = os.WriteFile(f, []byte("1\n3\n4\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "new.txt"), []byte("n\n"), 0o644)
	b, a, r, n, ok := gitChanges(dir)
	if !ok || b != "work" || a != 2 || r != 1 || n != 2 {
		t.Fatalf("%q +%d -%d %d files ok=%v", b, a, r, n, ok)
	}
}

func TestGHListPRChecks(t *testing.T) {
	var p ghListPR
	_ = json.Unmarshal([]byte(`{"number":1,"isDraft":true,"statusCheckRollup":[{"status":"COMPLETED","conclusion":"SUCCESS"},{"status":"IN_PROGRESS"}]}`), &p)
	if c := p.change(); c.Checks != "pending" || !c.Draft {
		t.Fatalf("%+v", c)
	}
	_ = json.Unmarshal([]byte(`{"statusCheckRollup":[{"status":"COMPLETED","conclusion":"SUCCESS"},{"state":"FAILURE"}]}`), &p)
	if c := p.change(); c.Checks != "failing" {
		t.Fatalf("%+v", c)
	}
}

func TestChangesSkipIdleSessionsAndRefreshOnKick(t *testing.T) {
	sv, url, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) { return "ok", nil })
	var ids []string
	for range 5 {
		code, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`","message":"hi"}`)
		if code != 201 {
			t.Fatalf("start %d", code)
		}
		ids = append(ids, m["id"].(string))
	}
	for _, id := range ids {
		waitStatus(t, sv, id, StatusDone)
	}
	var mu sync.Mutex
	calls := map[string]int{}
	dirs := map[string]string{}
	sv.mu.Lock()
	for _, id := range ids {
		dirs[sv.sessions[id].s.Dir] = id
	}
	sv.mu.Unlock()
	sv.Changes = &Changes{
		Git: func(dir string) (string, int, int, int, bool) {
			mu.Lock()
			calls[dirs[dir]]++
			mu.Unlock()
			return "main", 0, 0, 0, true
		},
		PRs: func(string, string) (*ChangePR, []ChangePR, error) { return nil, nil, errors.New("no gh") },
	}
	reads := func(id string) (n int) {
		mu.Lock()
		defer mu.Unlock()
		for k, c := range calls {
			if id == "" || k == id {
				n += c
			}
		}
		return n
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { sv.Changes.Run(ctx, sv, 5*time.Millisecond); close(done) }()
	defer func() { cancel(); <-done }()
	waitFor(t, func() bool { return reads("") == len(ids) })
	time.Sleep(100 * time.Millisecond)
	if n := reads(""); n != len(ids) {
		t.Fatalf("%d folder reads over about 20 ticks with every session idle; want only the %d at start", n, len(ids))
	}
	sv.setStatus(ids[0], StatusWorking, "")
	waitFor(t, func() bool { return reads(ids[0]) >= 4 })
	if n := reads(ids[1]); n != 1 {
		t.Fatalf("an idle session was read %d times while another worked", n)
	}
	sv.setStatus(ids[0], StatusDone, "")
	sv.Changes.Kick(ids[2])
	waitFor(t, func() bool { return reads(ids[2]) == 2 })
}
