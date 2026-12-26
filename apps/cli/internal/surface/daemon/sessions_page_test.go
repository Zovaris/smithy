package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

func fakeSessions(n int) []*Session {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	out := make([]*Session, n)
	st := []string{StatusWorking, "needs_you", StatusDone, "failed"}
	ag := []string{"claude", "codex", "opencode"}
	for i := range out {
		out[i] = &Session{ID: fmt.Sprintf("s%05d", i), Agent: ag[i%3], Status: st[i%4], Dir: fmt.Sprintf("/p/%d", i%5),
			Title: fmt.Sprintf("task %d", i), Updated: base.Add(time.Duration(n-i/2) * time.Second), Archived: i%50 == 49}
	}
	return out
}

func TestPageSessionsWalksAllWithCursor(t *testing.T) {
	all := fakeSessions(10000)
	seen, cursor, pages := map[string]bool{}, "", 0
	for {
		got, next, total := pageSessions(all, url.Values{"limit": {"333"}, "cursor": {cursor}})
		if total != 9800 {
			t.Fatalf("total %d", total)
		}
		for _, s := range got {
			if seen[s.ID] || s.Archived {
				t.Fatalf("dup or archived %s", s.ID)
			}
			seen[s.ID] = true
		}
		pages++
		if next == "" {
			break
		}
		cursor = next
	}
	if len(seen) != 9800 || pages != 30 {
		t.Errorf("seen %d in %d pages", len(seen), pages)
	}
}

func TestPageSessionsFilters(t *testing.T) {
	all := fakeSessions(10000)
	got, _, total := pageSessions(all, url.Values{"status": {"failed"}, "agent": {"codex"}, "project": {"/p/1"}, "limit": {"10"}})
	for _, s := range got {
		if s.Status != "failed" || s.Agent != "codex" || s.Dir != "/p/1" {
			t.Fatalf("filter leak %+v", s)
		}
	}
	if total == 0 || len(got) != 10 {
		t.Errorf("total %d got %d", total, len(got))
	}
	got, _, total = pageSessions(all, url.Values{"q": {"TASK 1234"}})
	if total != 1 || got[0].ID != "s01234" {
		t.Errorf("search: %d %+v", total, got)
	}
	_, _, total = pageSessions(all, url.Values{"status": {"archived"}})
	if total != 200 {
		t.Errorf("archived %d", total)
	}
	got, _, _ = pageSessions(all, url.Values{"limit": {"99999"}})
	if len(got) != maxSessionPage {
		t.Errorf("limit cap %d", len(got))
	}
}

func TestSortedSessionsFollowUpdatesAndNewSessions(t *testing.T) {
	sv, u, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) { return "ok", nil })
	var ids []string
	for range 3 {
		_, m := post(t, u+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`"}`)
		ids = append(ids, m["id"].(string))
	}
	order := func() (out []string) {
		for _, s := range sv.Sessions() {
			out = append(out, s.ID)
		}
		return out
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	sv.mu.Lock()
	for i, id := range ids {
		sv.sessions[id].s.Updated = base.Add(time.Duration(i) * time.Second)
	}
	sv.mu.Unlock()
	if got := order(); fmt.Sprint(got) != fmt.Sprint([]string{ids[2], ids[1], ids[0]}) {
		t.Fatalf("order %v", got)
	}
	sv.mu.Lock()
	sv.sessions[ids[0]].s.Updated = base.Add(time.Hour)
	sv.mu.Unlock()
	if got := order(); got[0] != ids[0] {
		t.Fatalf("an updated session did not move first: %v", got)
	}
	_, m := post(t, u+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`"}`)
	if got := order(); len(got) != 4 || got[0] != m["id"].(string) {
		t.Fatalf("a new session is missing or not first: %v", got)
	}
}

func TestListSessionsPaged(t *testing.T) {
	_, u, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) { return "ok", nil })
	for range 3 {
		if code, m := post(t, u+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`"}`); code != 201 && code != 200 {
			t.Fatalf("start: %d %v", code, m)
		}
	}
	res := do(t, "GET", u+"/v1/sessions?limit=2", "", auth)
	var l SessionList
	json.NewDecoder(res.Body).Decode(&l)
	if len(l.Sessions) != 2 || l.Next == "" || l.Total != 3 {
		t.Fatalf("page 1: %d %q %d", len(l.Sessions), l.Next, l.Total)
	}
	res = do(t, "GET", u+"/v1/sessions?limit=2&cursor="+url.QueryEscape(l.Next), "", auth)
	var l2 SessionList
	json.NewDecoder(res.Body).Decode(&l2)
	if len(l2.Sessions) != 1 || l2.Next != "" || l2.Sessions[0].ID == l.Sessions[1].ID {
		t.Fatalf("page 2: %+v", l2)
	}
}

func TestPageSessionsKeepsBackgroundRunsApart(t *testing.T) {
	t.Parallel()
	all := []*Session{{ID: "s-1"}, {ID: "h-1"}, {ID: "h-2"}}
	for q, want := range map[string]int{"": 3, "0": 1, "1": 2} {
		if _, _, total := pageSessions(all, url.Values{"background": {q}}); total != want {
			t.Errorf("background=%q: %d, want %d", q, total, want)
		}
	}
}

func TestTitleOfSaysWhenItIsCut(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"":                         "New session",
		"# Fix it\nmore":           "Fix it",
		strings.Repeat("a", 80):    strings.Repeat("a", 80),
		strings.Repeat("abc ", 30): strings.TrimSpace(strings.Repeat("abc ", 20)) + "…",
	} {
		if got := titleOf(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
