package daemon

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type handoffRunner struct {
	agent string
	mu    *sync.Mutex
	asked *[]string
	sent  *[]string
}

func (r *handoffRunner) Turn(_ context.Context, msg string, _ []Exchange, _ Emit) (string, error) {
	r.mu.Lock()
	*r.sent = append(*r.sent, r.agent+"|"+msg)
	r.mu.Unlock()
	return "done: " + msg, nil
}
func (r *handoffRunner) Close() {}
func (r *handoffRunner) Side(_ context.Context, prompt string, _ Emit) (string, error) {
	r.mu.Lock()
	*r.asked = append(*r.asked, prompt)
	r.mu.Unlock()
	return "## Goal\nShip the parser fix.\n\n## State\nTests pass.\n\n## Next steps\nOpen the PR.", nil
}

func handoffTest(t *testing.T) (*Server, string, string, string, func() ([]string, []string)) {
	t.Helper()
	var mu sync.Mutex
	var asked, sent []string
	sv, url, _ := sessionTest(t, nil)
	sv.Runners = func(agent, _, _, _ string) (Runner, error) {
		return &handoffRunner{agent: agent, mu: &mu, asked: &asked, sent: &sent}, nil
	}
	dir := t.TempDir()
	code, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+dir+`","message":"fix the parser in lex.go"}`)
	if code != 201 {
		t.Fatalf("start: %d %v", code, m)
	}
	id := m["id"].(string)
	s := waitStatus(t, sv, id, StatusDone)
	return sv, url, id, s.Dir, func() ([]string, []string) {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), asked...), append([]string(nil), sent...)
	}
}

func handoffPost(t *testing.T, url, id, body string) (int, Handoff, string) {
	t.Helper()
	res := do(t, "POST", url+"/v1/sessions/"+id+"/handoff", body, auth)
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	var h Handoff
	_ = json.Unmarshal(b, &h)
	return res.StatusCode, h, string(b)
}

func TestHandoffWritesASelfContainedFileUnderTheSessionFolder(t *testing.T) {
	sv, url, id, dir, seen := handoffTest(t)
	code, h, body := handoffPost(t, url, id, `{}`)
	if code != 200 {
		t.Fatalf("handoff: %d %s", code, body)
	}
	want := filepath.Join(dir, ".smithy", "handoffs", time.Now().Format("2006-01-02")+"-fix-the-parser-in-lex-go.md")
	if h.Path != want || h.Session != id || h.Migrated != "" {
		t.Fatalf("handoff = %+v, want path %s", h, want)
	}
	b, err := os.ReadFile(h.Path)
	if err != nil {
		t.Fatal(err)
	}
	f := string(b)
	for _, s := range []string{"# Handoff: fix the parser in lex.go", "Folder: " + dir, "Session: " + id, "## Goal\nShip the parser fix.", "## Next steps"} {
		if !strings.Contains(f, s) {
			t.Errorf("file lacks %q:\n%s", s, f)
		}
	}
	asked, _ := seen()
	if len(asked) != 1 {
		t.Fatalf("subagent asked %d times", len(asked))
	}
	for _, s := range []string{"fix the parser in lex.go", "done: fix the parser in lex.go", "## Goal", "## State", "## Decisions", "## Files touched", "## Open tasks", "## Next steps", "## How to verify"} {
		if !strings.Contains(asked[0], s) {
			t.Errorf("prompt lacks %q", s)
		}
	}
	if k := kinds(t, sv, id); k[len(k)-1] != KindSessionNotice {
		t.Errorf("no notice on the session: %v", k)
	}
	if ig, err := os.ReadFile(filepath.Join(filepath.Dir(want), ".gitignore")); err != nil || string(ig) != "*\n" {
		t.Errorf("handoffs are not kept out of git: %q %v", ig, err)
	}
	code, h2, _ := handoffPost(t, url, id, `{}`)
	if code != 200 || h2.Path != strings.TrimSuffix(want, ".md")+"-2.md" {
		t.Errorf("second handoff the same day: %d %+v", code, h2)
	}
}

func TestHandoffChosenPathStaysInTheFolder(t *testing.T) {
	_, url, id, dir, _ := handoffTest(t)
	code, h, body := handoffPost(t, url, id, `{"path":"notes/next.md"}`)
	if code != 200 || h.Path != filepath.Join(dir, "notes", "next.md") {
		t.Fatalf("chosen path: %d %s", code, body)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes", ".gitignore")); err == nil {
		t.Errorf("a chosen folder got a .gitignore")
	}
	if code, _, _ := handoffPost(t, url, id, `{"path":"notes/next.md"}`); code != 400 {
		t.Errorf("an existing file was overwritten: %d", code)
	}
	for _, p := range []string{"../out.md", "/etc/handoff.md"} {
		if code, _, body := handoffPost(t, url, id, `{"path":"`+p+`"}`); code != 400 {
			t.Errorf("%s: %d %s", p, code, body)
		}
	}
	if code, h, body := handoffPost(t, url, id, `{"path":"`+filepath.Join(dir, "abs.md")+`"}`); code != 200 || h.Path != filepath.Join(dir, "abs.md") {
		t.Errorf("absolute path inside the folder: %d %s", code, body)
	}
}

func TestHandoffMigratesToAnotherAgentWithTheFileAsItsFirstMessage(t *testing.T) {
	sv, url, id, dir, seen := handoffTest(t)
	code, h, body := handoffPost(t, url, id, `{"to":"codex"}`)
	if code != 200 || h.Migrated == "" || h.Agent != "codex" {
		t.Fatalf("migrate: %d %s", code, body)
	}
	s := waitStatus(t, sv, h.Migrated, StatusDone)
	if s.Agent != "codex" || s.Dir != dir || s.Title != "Handoff: fix the parser in lex.go" {
		t.Errorf("new session = %+v", s)
	}
	file, _ := os.ReadFile(h.Path)
	_, sent := seen()
	if len(sent) < 2 || sent[len(sent)-1] != "codex|"+string(file) {
		t.Errorf("first message is not the file: %q", sent)
	}
	if code, _, _ := handoffPost(t, url, id, `{"to":"nope"}`); code != 400 {
		t.Errorf("unknown agent: %d", code)
	}
	if code, h, body := handoffPost(t, url, id, `{"to":"claude:haiku"}`); code != 200 || h.Agent != "claude" || h.Model != "haiku" {
		t.Errorf("harness:model: %d %s", code, body)
	}
}

func TestHandoffSlug(t *testing.T) {
	for in, want := range map[string]string{"Fix the Parser!": "fix-the-parser", "": "session", "   ---  ": "session", strings.Repeat("a", 90): strings.Repeat("a", 48)} {
		if got := handoffSlug(in); got != want {
			t.Errorf("handoffSlug(%q) = %q, want %q", in, got, want)
		}
	}
}
