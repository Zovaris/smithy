package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// messageSeqs is the seq of each session_message of session id, oldest first.
func messageSeqs(t *testing.T, sv *Server, id string) []int64 {
	t.Helper()
	evs, err := sv.st.SessionEvents(id, 1<<62)
	if err != nil {
		t.Fatal(err)
	}
	var out []int64
	for _, e := range evs {
		if e.Kind == KindSessionMessage {
			out = append(out, e.Seq)
		}
	}
	return out
}

func forkScene(t *testing.T) (*Server, string, string, *[][]Exchange) {
	t.Helper()
	var mu sync.Mutex
	var seen [][]Exchange
	dir := t.TempDir()
	sv, url, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) {
		mu.Lock()
		seen = append(seen, append([]Exchange(nil), h...))
		mu.Unlock()
		e.Tool(ToolEvent{Name: "shell", Args: json.RawMessage(`{"command":"echo ` + msg + `"}`), Output: msg})
		return "answer to " + msg, nil
	})
	code, m := post(t, url+"/v1/sessions", `{"agent":"claude","model":"haiku","effort":"low","dir":"`+dir+`","message":"one"}`)
	if code != 201 {
		t.Fatalf("start: %d %v", code, m)
	}
	id := m["id"].(string)
	waitStatus(t, sv, id, StatusDone)
	if code, _ := post(t, url+"/v1/sessions/"+id+"/messages", `{"text":"two"}`); code != 202 {
		t.Fatalf("message: %d", code)
	}
	waitStatus(t, sv, id, StatusDone)
	return sv, url, id, &seen
}

func TestForkSessionCopiesTheConversationUpToTheMessage(t *testing.T) {
	sv, url, id, seen := forkScene(t)
	msgs := messageSeqs(t, sv, id)
	if len(msgs) != 4 {
		t.Fatalf("parent messages: %v", msgs)
	}
	before := kinds(t, sv, id)
	parent := sv.sessions[id].s
	code, m := post(t, url+"/v1/sessions/"+id+"/fork", fmt.Sprintf(`{"at":%d}`, msgs[1]))
	if code != 201 {
		t.Fatalf("fork: %d %v", code, m)
	}
	fid := m["id"].(string)
	if fid == id || m["fork_of"] != id || int64(m["fork_at"].(float64)) != msgs[1] {
		t.Fatalf("fork link: %v", m)
	}
	if m["agent"] != "claude" || m["model"] != "haiku" || m["effort"] != "low" || m["dir"] != parent.Dir || m["title"] != parent.Title || m["parent"] != nil {
		t.Fatalf("fork keeps agent, model, effort, folder and title, and is no bus child: %v", m)
	}
	if after := kinds(t, sv, id); strings.Join(after, " ") != strings.Join(before, " ") {
		t.Fatalf("forking changed the parent's events:\n%v\n%v", before, after)
	}
	if got := sv.sessions[id].s; got.Status != parent.Status || got.Updated != parent.Updated || len(sv.sessions[id].history) != 4 {
		t.Fatalf("forking changed the parent: %+v", got)
	}
	got := strings.Join(kinds(t, sv, fid), " ")
	if want := "session_started session_message session_tool session_message session_notice"; got != want {
		t.Fatalf("fork events:\n got %s\nwant %s", got, want)
	}
	evs, _ := sv.st.SessionEvents(fid, 1<<62)
	if note := string(evs[len(evs)-1].Data); !strings.Contains(note, "Forked from") || !strings.Contains(note, id) || !strings.Contains(note, "message 2") {
		t.Fatalf("fork note: %s", note)
	}
	if code, _ := post(t, url+"/v1/sessions/"+fid+"/messages", `{"text":"three"}`); code != 202 {
		t.Fatalf("message to fork: %d", code)
	}
	waitStatus(t, sv, fid, StatusDone)
	h := (*seen)[len(*seen)-1]
	if len(h) != 2 || h[0].Text != "one" || h[1].Text != "answer to one" {
		t.Fatalf("the fork's next turn replays the conversation up to the fork: %+v", h)
	}
	if n := len(messageSeqs(t, sv, id)); n != 4 {
		t.Fatalf("the parent got the fork's message: %d", n)
	}
}

func TestForkSessionDefaultsToTheLastMessage(t *testing.T) {
	sv, url, id, _ := forkScene(t)
	msgs := messageSeqs(t, sv, id)
	code, m := post(t, url+"/v1/sessions/"+id+"/fork", `{}`)
	if code != 201 || int64(m["fork_at"].(float64)) != msgs[len(msgs)-1] {
		t.Fatalf("fork: %d %v", code, m)
	}
	if l := sv.sessions[m["id"].(string)]; len(l.history) != 4 {
		t.Fatalf("fork history: %+v", l.history)
	}
}

func TestForkSessionRefusesWhatIsNoMessage(t *testing.T) {
	sv, url, id, _ := forkScene(t)
	evs, _ := sv.st.SessionEvents(id, 1<<62)
	if code, _ := post(t, url+"/v1/sessions/"+id+"/fork", fmt.Sprintf(`{"at":%d}`, evs[0].Seq)); code != 400 {
		t.Fatalf("fork at session_started: %d", code)
	}
	if code, _ := post(t, url+"/v1/sessions/s-nope/fork", `{}`); code != 404 {
		t.Fatalf("fork of no session: %d", code)
	}
	if code, _ := post(t, url+"/v1/sessions/"+id+"/fork", `{"at":"x"}`); code != 400 {
		t.Fatalf("bad body: %d", code)
	}
	other, err := sv.StartSession("claude", t.TempDir(), "elsewhere", "")
	if err != nil {
		t.Fatal(err)
	}
	waitStatus(t, sv, other.ID, StatusDone)
	if code, _ := post(t, url+"/v1/sessions/"+id+"/fork", fmt.Sprintf(`{"at":%d}`, messageSeqs(t, sv, other.ID)[0])); code != 400 {
		t.Fatalf("fork at another session's message: %d", code)
	}
}

func TestForkSurvivesARestart(t *testing.T) {
	sv, _, id, _ := forkScene(t)
	f, err := sv.ForkSession(id, 0)
	if err != nil {
		t.Fatal(err)
	}
	re, err := New(sv.st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := re.sessions[f.ID]
	if l == nil || l.s.ForkOf != id || l.s.ForkAt != f.ForkAt || len(l.history) != 4 {
		t.Fatalf("after a restart: %+v", l)
	}
}

func TestForkKeepsTheParentsSummary(t *testing.T) {
	sv, _, id, _ := forkScene(t)
	sv.mu.Lock()
	_ = sv.writeCompactionLocked(id, compactionRecord{State: "done", Summary: "earlier: one", Through: 2})
	sv.mu.Unlock()
	msgs := messageSeqs(t, sv, id)
	f, err := sv.ForkSession(id, msgs[3])
	if err != nil {
		t.Fatal(err)
	}
	sv.mu.Lock()
	h := sv.effectiveHistoryLocked(sv.sessions[f.ID])
	sv.mu.Unlock()
	if len(h) != 3 || h[0].Role != "summary" || h[0].Text != "earlier: one" {
		t.Fatalf("fork after the summary keeps it: %+v", h)
	}
	g, err := sv.ForkSession(id, msgs[0])
	if err != nil {
		t.Fatal(err)
	}
	sv.mu.Lock()
	h = sv.effectiveHistoryLocked(sv.sessions[g.ID])
	sv.mu.Unlock()
	if len(h) != 1 || h[0].Role != "user" {
		t.Fatalf("fork before the summary's end replays the messages: %+v", h)
	}
}

// waitCompactionSettled waits until session id's compaction is no longer queued or running.
func waitCompactionSettled(t *testing.T, sv *Server, id string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		sv.mu.Lock()
		l := sv.sessions[id]
		state := ""
		if l != nil {
			state = l.compaction.State
		}
		sv.mu.Unlock()
		if state != "queued" && state != "running" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("compaction of fork %s never settled", id)
}

func TestForkNoteSaysHowTheAgentGetsALongConversation(t *testing.T) {
	for _, c := range []struct{ agent, want string }{
		{"claude", "summarizes"},
		{"copilot", "newest"},
	} {
		t.Run(c.agent, func(t *testing.T) {
			sv, _, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) {
				return strings.Repeat("x", 4<<10), nil
			})
			s, err := sv.StartSession(c.agent, t.TempDir(), "go", "")
			if err != nil {
				t.Fatal(err)
			}
			waitStatus(t, sv, s.ID, StatusDone)
			for i := 0; MaxTranscript > 4<<10*i; i++ {
				if err := sv.SendSession(s.ID, "more", ""); err != nil {
					t.Fatal(err)
				}
				waitStatus(t, sv, s.ID, StatusDone)
			}
			f, err := sv.ForkSession(s.ID, 0)
			if err != nil {
				t.Fatal(err)
			}
			// A claude fork starts a compaction goroutine that writes to the store after this
			// returns; wait for it to settle, or the test's DB folder is removed under it.
			waitCompactionSettled(t, sv, f.ID)
			evs, _ := sv.st.SessionEvents(f.ID, 1<<62)
			var note string
			for _, e := range evs {
				if e.Kind == KindSessionNotice {
					note = string(e.Data)
				}
			}
			if !strings.Contains(note, c.want) {
				t.Fatalf("note for a long %s fork: %s", c.agent, note)
			}
		})
	}
}
