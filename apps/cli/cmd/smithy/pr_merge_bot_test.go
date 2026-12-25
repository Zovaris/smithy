package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
)

// smithy pr merge sends a bot's session to its tool merge, by what the daemon says of the session, and
// merges for everybody else: a terminal, a workflow step of the daemon, a warden in another session.
func TestPRMergeInABotsSessionPointsToTheTool(t *testing.T) {
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/hello":
			_, _ = w.Write([]byte(`{"smithy":true}`))
		case "/v1/sessions/bot":
			_, _ = w.Write([]byte(`{"id":"bot","bot":"main","instructions":"Be brief."}`))
		case "/v1/sessions/plain":
			_, _ = w.Write([]byte(`{"id":"plain"}`))
		default:
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"error":"no such session"}`))
		}
	}))
	defer hs.Close()
	repo, env := sandbox(t)
	home := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "SMITHY_HOME="); ok {
			home = v
		}
	}
	bin := filepath.Join(filepath.Dir(repo), "bin")
	gh := "#!/bin/sh\ncase \"$1 $2\" in 'pr view') echo '{\"state\":\"CLOSED\"}';; *) echo '{}';; esac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(gh), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SMITHY_HOME", home)
	if _, err := daemon.LoadToken(daemon.TokenFile(), true); err != nil {
		t.Fatal(err)
	}
	if err := daemon.WriteInfo(daemon.Info{PID: os.Getpid(), Addr: strings.TrimPrefix(hs.URL, "http://")}); err != nil {
		t.Fatal(err)
	}
	const tool, went = "smithy: merge pull requests with the tool merge, which checks them first", "it is closed"
	in := func(id string) []string {
		return append(append([]string{}, env...), "SMITHY_SESSION="+id, "SMITHY_SESSION_KEY=k")
	}
	try := func(name string, env []string, want string) {
		t.Helper()
		if out, errb, rc := run(t, repo, env, "pr", "merge", "7"); rc != 1 || !strings.Contains(errb, want) {
			t.Errorf("%s: %d %s%s", name, rc, out, errb)
		}
	}
	try("a bot's session", in("bot"), tool)
	try("another session", in("plain"), went)
	try("no session", env, went)
	try("a session the daemon does not know", in("gone"), "can't tell if this is a bot's session")
	if out, _, rc := run(t, repo, in("bot"), "pr", "merge", "--help"); rc != 0 || !strings.Contains(out, "smithy pr merge") {
		t.Errorf("help: %d %s", rc, out)
	}
	if out, errb, rc := run(t, repo, env, "config", "set", "mcp.tools.merge", "false"); rc != 0 {
		t.Fatalf("%s%s", out, errb)
	}
	try("a bot whose tool is off", in("bot"), went)
}
