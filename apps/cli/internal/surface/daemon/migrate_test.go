package daemon

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/migrate"
)

const importID = "11111111-2222-3333-4444-555555555555"

func importTest(t *testing.T) (*Server, string, string, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var sent []string
	sv, url, _ := sessionTest(t, nil)
	sv.Runners = func(agent, _, _, _ string) (Runner, error) {
		return &handoffRunner{agent: agent, mu: &mu, asked: new([]string), sent: &sent}, nil
	}
	dir := t.TempDir()
	root := t.TempDir()
	p := filepath.Join(root, "projects", "-p", importID+".jsonl")
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	body := `{"type":"user","cwd":"` + dir + `","message":{"role":"user","content":"Fix the login bug"}}` + "\n" +
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Looking at auth.go"}]}}` + "\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	sv.Migrate = migrate.Roots{Claude: filepath.Join(root, "projects"), Codex: filepath.Join(root, "none"), OpenCode: filepath.Join(root, "none.db")}
	return sv, url, dir, &sent
}

func TestImportStartsASessionFromASummary(t *testing.T) {
	sv, url, dir, sent := importTest(t)
	res := do(t, "GET", url+"/v1/migrate/sessions", "", auth)
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(buf.String(), importID) || !strings.Contains(buf.String(), "claude --resume "+importID) {
		t.Fatalf("list: %d %s", res.StatusCode, buf.String())
	}
	code, m := post(t, url+"/v1/migrate/import", `{"ref":"`+importID+`","to":"claude"}`)
	if code != 201 || m["harness"] != "claude" || m["dir"] == "" {
		t.Fatalf("import: %d %v", code, m)
	}
	id := m["session"].(string)
	s := waitStatus(t, sv, id, StatusDone)
	if resolved, _ := filepath.EvalSymlinks(dir); s.Dir != resolved {
		t.Fatalf("folder %s, want %s", s.Dir, resolved)
	}
	if len(*sent) != 1 {
		t.Fatalf("sent %v", *sent)
	}
	for _, want := range []string{"claude|# Imported session: Fix the login bug", "claude --resume " + importID, "> Fix the login bug", "> Looking at auth.go"} {
		if !strings.Contains((*sent)[0], want) {
			t.Errorf("first message lacks %q:\n%s", want, (*sent)[0])
		}
	}
}

func TestImportRefusesBadInput(t *testing.T) {
	_, url, _, _ := importTest(t)
	outside := filepath.Join(t.TempDir(), "x.jsonl")
	_ = os.WriteFile(outside, []byte(`{"type":"user","cwd":"/","message":{"content":"x"}}`+"\n"), 0o644)
	for _, body := range []string{
		`{"ref":""}`,
		`{"ref":"nope"}`,
		`{"ref":"` + outside + `"}`,
		`{"ref":"../../etc/passwd"}`,
		`{"harness":"vim","ref":"` + importID + `"}`,
		`{"ref":"` + importID + `","dir":"/no/such/folder"}`,
		`{"ref":"` + importID + `","to":"nope"}`,
	} {
		if code, m := post(t, url+"/v1/migrate/import", body); code != 400 {
			t.Errorf("%s: %d %v", body, code, m)
		}
	}
}

func TestImportListIsRefusedToReadOnlyDevices(t *testing.T) {
	sv, url, _, _ := importTest(t)
	ro, _ := pairDevice(t, sv, "screen", ScopeRO)
	if code, b := status(t, do(t, "GET", url+"/v1/migrate/sessions", "", bearer(ro))); code != 403 || strings.Contains(b, importID) {
		t.Fatalf("got %d %s", code, b)
	}
}

func TestMigrateCmdListsAndImports(t *testing.T) {
	sv, url, dir, _ := importTest(t)
	_ = sv
	env := func(in string) (MigrateEnv, *bytes.Buffer) {
		var out bytes.Buffer
		return MigrateEnv{Client: func() (*Client, error) { return &Client{Base: url, Token: testToken}, nil }, In: strings.NewReader(in), TTY: in != "", Out: &out, Err: &out}, &out
	}
	e, out := env("")
	if code := MigrateCmd([]string{"from"}, e); code != 0 || !strings.Contains(out.String(), "claude") || !strings.Contains(out.String(), "Fix the login bug") || !strings.Contains(out.String(), "smithy migrate from <id>") {
		t.Fatalf("list: %d %s", code, out.String())
	}
	e, out = env("1\n")
	if code := MigrateCmd([]string{"from", "--to", "claude"}, e); code != 0 || !strings.Contains(out.String(), "imported claude session "+importID) || !strings.Contains(out.String(), "claude --resume "+importID) {
		t.Fatalf("pick: %d %s", code, out.String())
	}
	e, out = env("")
	if code := MigrateCmd([]string{"from", importID, "--dir", dir, "--to", "claude", "--json"}, e); code != 0 || !strings.Contains(out.String(), `"source": "`+importID+`"`) {
		t.Fatalf("by id: %d %s", code, out.String())
	}
	e, out = env("")
	if code := MigrateCmd([]string{"from", "nope"}, e); code != 1 {
		t.Fatalf("bad id: %d %s", code, out.String())
	}
	if code := MigrateCmd([]string{"to"}, e); code != 2 {
		t.Fatal("usage")
	}
}

func TestImportListLeavesOutWhatSmithyStarted(t *testing.T) {
	_, url, _, _ := importTest(t)
	list := func() string {
		res := do(t, "GET", url+"/v1/migrate/sessions", "", auth)
		defer res.Body.Close()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(res.Body)
		return buf.String()
	}
	if !strings.Contains(list(), importID) {
		t.Fatal("a session of the person's own is not listed")
	}
	log := filepath.Join(SessionsDir(), "s-1", "turn-1.log")
	_ = os.MkdirAll(filepath.Dir(log), 0o755)
	if err := os.WriteFile(agents.SessionFile(log), []byte(importID+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(list(), importID) {
		t.Error("a session smithy started is offered for import")
	}
}
