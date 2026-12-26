package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/catalog"
	"github.com/Zovaris/smithy/apps/cli/internal/x/fsx"
)

// ExitLost is smithy agent's exit code when the session --resume names could not be continued.
// The harness did no work, so the caller can run the turn again in a new session.
const ExitLost = 76

var sessionID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

// CanResume reports whether smithy can continue a session of cli by its id over protocol
// ($AGENT_PROTOCOL). Over ACP the agent itself says so when it starts.
func CanResume(cli, protocol string) bool {
	switch protocol {
	case "acp":
		return true
	case "", "cli":
		a, _ := catalog.Lookup(Kind(cli))
		return len(a.Resume) > 0
	}
	return false
}

func resumeArgs(cli, id string) []string {
	if id == "" {
		return nil
	}
	a, _ := catalog.Lookup(cli)
	return withID(a.Resume, id)
}

func withID(args []string, id string) []string {
	var out []string
	for _, x := range args {
		out = append(out, strings.ReplaceAll(x, "{id}", id))
	}
	return out
}

// sessionGone asks a harness that would not say so itself whether it still has session id.
func sessionGone(cli, bin, id, dir string, env []string) bool {
	a, _ := catalog.Lookup(Kind(cli))
	if id == "" || len(a.HasSession) == 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, bin, withID(a.HasSession, id)...)
	c.Dir, c.Env = dir, env
	return c.Run() != nil
}

// SessionFile is where a run with --log leaves the id of the harness's own session.
func SessionFile(log string) string { return log + ".session" }

// ReadSession is the harness session a run's log belongs to, "" when it named none.
func ReadSession(log string) string {
	b, _ := os.ReadFile(SessionFile(log))
	if id := strings.TrimSpace(string(b)); sessionID.MatchString(id) {
		return id
	}
	return ""
}

// noteSession writes the id a JSON log names to its SessionFile. lost reports a run that failed
// before its harness opened any session.
func noteSession(cli, log string, rc int) (lost bool) {
	a, _ := catalog.Lookup(Kind(cli))
	if a.SessionKey == "" {
		return false
	}
	b, err := os.ReadFile(log)
	if err != nil {
		return false
	}
	id, opened := "", false
	for l := range bytes.Lines(b) {
		var ev map[string]json.RawMessage
		if l[0] != '{' || json.Unmarshal(l, &ev) != nil {
			continue
		}
		var kind, s string
		var turns int
		_ = json.Unmarshal(ev["num_turns"], &turns)
		_ = json.Unmarshal(ev["type"], &kind)
		_ = json.Unmarshal(ev[a.SessionKey], &s)
		if s == "" {
			continue
		}
		id = s
		// a harness that has no such session may still print a last line that repeats the id
		if opened = kind != "result" && kind != "error" || turns > 0; opened {
			break
		}
	}
	if (opened || rc == 0) && sessionID.MatchString(id) {
		_ = fsx.WriteAtomic(SessionFile(log), []byte(id+"\n"), 0o600)
	}
	return rc != 0 && !opened
}
