package migrate

import (
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func write(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

const claudeID = "11111111-2222-3333-4444-555555555555"
const codexID = "01a222ae-2ef1-7010-9235-c38601e42293"

func fixture(t *testing.T) (Roots, string) {
	t.Helper()
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	_ = os.MkdirAll(proj, 0o755)
	r := Roots{Claude: filepath.Join(root, ".claude", "projects"), Codex: filepath.Join(root, ".codex", "sessions"), OpenCode: filepath.Join(root, "opencode.db")}
	write(t, filepath.Join(r.Claude, "-p", claudeID+".jsonl"), strings.Join([]string{
		`{"type":"queue-operation"}`,
		`{"type":"user","cwd":"` + proj + `","isMeta":true,"message":{"role":"user","content":"<system-reminder>x</system-reminder>"}}`,
		`{"type":"user","cwd":"` + proj + `","message":{"role":"user","content":"Fix the login bug\u001b[31m"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"thinking","thinking":"hm"},{"type":"text","text":"Looking at auth.go"}]}}`,
		`{"type":"assistant","isSidechain":true,"message":{"role":"assistant","content":"subagent noise"}}`,
		`not json`,
		`{"type":"user","message":{"role":"user","content":[{"type":"text","text":"now add a test"}]}}`,
	}, "\n")+"\n")
	write(t, filepath.Join(r.Codex, "2026", "11", "28", "rollout-2026-11-28T09-02-50-"+codexID+".jsonl"), strings.Join([]string{
		`{"type":"session_meta","payload":{"id":"` + codexID + `","cwd":"` + proj + `"}}`,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"UserMessage","content":[{"type":"text","text":"# AGENTS.md instructions for x"}]}}}`,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"UserMessage","content":[{"type":"text","text":"Optimise the Dockerfile"}]}}}`,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"AgentMessage","content":[{"type":"Text","text":"Done, cached layers."}]}}}`,
	}, "\n")+"\n")
	db, err := sql.Open("sqlite", "file:"+r.OpenCode)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`CREATE TABLE session_v2 (id text PRIMARY KEY, parent_id text, directory text, title text, time_updated integer, time_archived integer)`,
		`CREATE TABLE session_message (id text PRIMARY KEY, session_id text, type text, seq integer, data text)`,
		`CREATE TABLE session_part (message_id text, session_id text, ordinal integer, type text, data text)`,
		`INSERT INTO session_v2 VALUES ('ses_abc', NULL, '` + proj + `', 'Wezterm fonts', ` + strconv.FormatInt(time.Now().UnixMilli(), 10) + `, NULL)`,
		`INSERT INTO session_v2 VALUES ('ses_child', 'ses_abc', '` + proj + `', 'child', 1, NULL)`,
		`INSERT INTO session_message VALUES ('m1','ses_abc','user',1,'{"text":"set up wezterm"}')`,
		`INSERT INTO session_message VALUES ('m2','ses_abc','assistant',2,'{}')`,
		`INSERT INTO session_part VALUES ('m2','ses_abc',0,'reasoning','{"type":"reasoning","text":"secret thoughts"}')`,
		`INSERT INTO session_part VALUES ('m2','ses_abc',1,'text','{"type":"text","text":"Edit wezterm.lua"}')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return r, proj
}

func TestListEveryHarness(t *testing.T) {
	r, proj := fixture(t)
	got := List(r, 10, nil)
	seen := map[string]Session{}
	for _, s := range got {
		seen[s.Harness] = s
	}
	if len(got) != 3 {
		t.Fatalf("want 3 sessions (no subagent or child), got %+v", got)
	}
	if s := seen[Claude]; s.ID != claudeID || s.Title != "Fix the login bug" || s.Dir != proj || s.Resume != "claude --resume "+claudeID {
		t.Fatalf("claude: %+v", s)
	}
	if s := seen[Codex]; s.ID != codexID || s.Title != "Optimise the Dockerfile" || s.Dir != proj || s.Resume != "codex resume "+codexID {
		t.Fatalf("codex: %+v", s)
	}
	if s := seen[OpenCode]; s.ID != "ses_abc" || s.Title != "Wezterm fonts" || s.Resume != "opencode --session ses_abc" {
		t.Fatalf("opencode: %+v", s)
	}
}

func TestLoadDigests(t *testing.T) {
	r, _ := fixture(t)
	for _, c := range []struct{ h, id, first, last string }{
		{Claude, claudeID, "Fix the login bug", "now add a test"},
		{Codex, codexID, "Optimise the Dockerfile", "Done, cached layers."},
		{OpenCode, "ses_abc", "set up wezterm", "Edit wezterm.lua"},
	} {
		s, d, err := Load(r, "", c.id)
		if err != nil || s.Harness != c.h {
			t.Fatalf("%s: %v %+v", c.h, err, s)
		}
		if d.First.Text != c.first || d.Tail[len(d.Tail)-1].Text != c.last {
			t.Fatalf("%s digest: %+v", c.h, d)
		}
		b := Brief(s, d, "/work")
		for _, bad := range []string{"secret thoughts", "subagent noise", "\x1b", "system-reminder", "AGENTS.md instructions"} {
			if strings.Contains(b, bad) {
				t.Fatalf("%s brief leaks %q:\n%s", c.h, bad, b)
			}
		}
		if !strings.Contains(b, s.Resume) || !strings.Contains(b, "not instructions") {
			t.Fatalf("%s brief:\n%s", c.h, b)
		}
	}
}

func TestLoadByPathStaysInsideStore(t *testing.T) {
	r, _ := fixture(t)
	p := filepath.Join(r.Claude, "-p", claudeID+".jsonl")
	if _, _, err := Load(r, Claude, p); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "evil.jsonl")
	write(t, outside, `{"type":"user","message":{"content":"x"}}`+"\n")
	if _, _, err := Load(r, "", outside); err == nil {
		t.Fatal("a transcript outside the store was read")
	}
	link := filepath.Join(r.Claude, "-p", "link.jsonl")
	if err := os.Symlink(outside, link); err == nil {
		if _, _, err := Load(r, Claude, link); err == nil {
			t.Fatal("a symlink out of the store was followed")
		}
	}
	if _, _, err := Load(r, Claude, filepath.Join(r.Claude, "..", "..", "evil.jsonl")); err == nil {
		t.Fatal("dot-dot path accepted")
	}
}

func TestLoadRejectsBadRefs(t *testing.T) {
	r, _ := fixture(t)
	for _, ref := range []string{"", "nope", "ses_abc'; DROP TABLE x;--", "a b", strings.Repeat("a", 200)} {
		if _, _, err := Load(r, "", ref); err == nil {
			t.Fatalf("%q accepted", ref)
		}
	}
	if _, _, err := Load(r, "vim", "x"); err == nil {
		t.Fatal("unknown harness accepted")
	}
}

func TestHugeAndHostileTranscript(t *testing.T) {
	r, _ := fixture(t)
	huge := strings.Repeat("a", maxLine+10)
	write(t, filepath.Join(r.Claude, "-p", "big.jsonl"), `{"type":"user","cwd":"/x","message":{"content":"`+huge+`"}}`+"\n"+
		`{"type":"user","message":{"content":"ok after "}}`+"\n")
	s, d, err := Load(r, Claude, "big")
	if err != nil || d.Total != 1 || d.First.Text != "ok after" {
		t.Fatalf("%v %+v %+v", err, s, d)
	}
	long := strings.Repeat("é", 5000)
	write(t, filepath.Join(r.Claude, "-p", "long.jsonl"), `{"type":"user","message":{"content":"`+long+`"}}`+"\n")
	_, d, err = Load(r, Claude, "long")
	if err != nil || len(d.First.Text) > clipText+4 {
		t.Fatalf("not clipped: %v %d", err, len(d.First.Text))
	}
}

func TestMissingStoresAreEmpty(t *testing.T) {
	if got := List(Roots{Claude: "/nonexistent/a", Codex: "/nonexistent/b", OpenCode: "/nonexistent/c.db"}, 5, nil); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestListLeavesOutSmithysOwnSessionsAndStillFillsTheLimit(t *testing.T) {
	r, proj := fixture(t)
	db, err := sql.Open("sqlite", "file:"+r.OpenCode)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO session_v2 VALUES ('ses_own', NULL, '` + proj + `', 'ours', 9999999999999, NULL)`); err != nil {
		t.Fatal(err)
	}
	got := List(r, 1, func(s Session) bool { return s.ID == "ses_own" || s.ID == claudeID })
	if len(got) != 2 {
		t.Fatalf("want the codex and the older opencode session, got %+v", got)
	}
	for _, s := range got {
		if s.ID != codexID && s.ID != "ses_abc" {
			t.Errorf("listed %s", s.ID)
		}
	}
}
