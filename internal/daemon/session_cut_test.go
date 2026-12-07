package daemon

import (
	"context"
	"strings"
	"sync"
	"testing"
)

func TestCutSessionContinuesFromTheSummary(t *testing.T) {
	sv, url, id, seen := forkScene(t)
	sv.mu.Lock()
	_ = sv.writeCompactionLocked(id, compactionRecord{State: "done", Summary: "earlier: one", Through: 2})
	sv.mu.Unlock()
	before := kinds(t, sv, id)
	code, m := post(t, url+"/v1/sessions/"+id+"/cut", `{}`)
	if code != 201 {
		t.Fatalf("cut: %d %v", code, m)
	}
	cid := m["id"].(string)
	if m["cut_from"] != id || m["fork_of"] != nil || m["agent"] != "claude" || m["model"] != "haiku" || m["effort"] != "low" {
		t.Fatalf("cut link: %v", m)
	}
	after := kinds(t, sv, id)
	if strings.Join(after, " ") != strings.Join(before, " ")+" session_cut" {
		t.Fatalf("the old session only gains the cut mark:\n%v\n%v", before, after)
	}
	if sv.sessions[id].s.CutTo != cid || len(sv.sessions[id].history) != 4 {
		t.Fatalf("old session: %+v", sv.sessions[id].s)
	}
	if got, want := strings.Join(kinds(t, sv, cid), " "), "session_started session_message session_tool session_message session_compaction session_notice"; got != want {
		t.Fatalf("new session events:\n got %s\nwant %s", got, want)
	}
	if code, _ := post(t, url+"/v1/sessions/"+id+"/messages", `{"text":"x"}`); code != 202 {
		t.Fatalf("the old session still takes messages: %d", code)
	}
	waitStatus(t, sv, id, StatusDone)
	if code, _ := post(t, url+"/v1/sessions/"+cid+"/messages", `{"text":"three"}`); code != 202 {
		t.Fatalf("message to the cut: %d", code)
	}
	waitStatus(t, sv, cid, StatusDone)
	h := (*seen)[len(*seen)-1]
	if len(h) != 3 || h[0].Role != "summary" || h[0].Text != "earlier: one" || h[1].Text != "two" {
		t.Fatalf("the new session's turn starts from the summary and the tail: %+v", h)
	}
}

func TestCutOfACutAndRefusals(t *testing.T) {
	sv, url, id, _ := forkScene(t)
	sv.mu.Lock()
	_ = sv.writeCompactionLocked(id, compactionRecord{State: "done", Summary: "s1", Through: 2})
	sv.mu.Unlock()
	_, m := post(t, url+"/v1/sessions/"+id+"/cut", `{}`)
	c1 := m["id"].(string)
	if code, _ := post(t, url+"/v1/sessions/"+id+"/cut", `{}`); code != 400 {
		t.Fatalf("cutting a cut session twice: %d", code)
	}
	sv.mu.Lock()
	_ = sv.writeCompactionLocked(c1, compactionRecord{State: "done", Summary: "s2", Through: 2})
	sv.mu.Unlock()
	code, m := post(t, url+"/v1/sessions/"+c1+"/cut", `{}`)
	if code != 201 || m["cut_from"] != c1 || sv.sessions[c1].s.CutTo != m["id"] || sv.sessions[c1].s.CutFrom != id {
		t.Fatalf("cut of a cut: %d %v", code, m)
	}
	if code, _ := post(t, url+"/v1/sessions/s-nope/cut", `{}`); code != 404 {
		t.Fatalf("cut of no session: %d", code)
	}
}

func TestCutSessionWithoutEnoughConversationIsRefused(t *testing.T) {
	var mu sync.Mutex
	sv, url, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		return "ok", nil
	})
	s, err := sv.StartSession("claude", t.TempDir(), "go", "")
	if err != nil {
		t.Fatal(err)
	}
	waitStatus(t, sv, s.ID, StatusDone)
	if code, _ := post(t, url+"/v1/sessions/"+s.ID+"/cut", `{}`); code != 400 {
		t.Fatalf("cut of a short session: %d", code)
	}
}

func TestCutSurvivesARestart(t *testing.T) {
	sv, _, id, _ := forkScene(t)
	sv.mu.Lock()
	_ = sv.writeCompactionLocked(id, compactionRecord{State: "done", Summary: "s", Through: 2})
	sv.mu.Unlock()
	c, err := sv.CutSession(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	re, err := New(sv.st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if re.sessions[id].s.CutTo != c.ID || re.sessions[c.ID].s.CutFrom != id || len(re.sessions[c.ID].history) != 2 || re.sessions[c.ID].compaction.Summary != "s" {
		t.Fatalf("after a restart: %+v %+v", re.sessions[id].s, re.sessions[c.ID])
	}
}
