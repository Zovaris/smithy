package daemon

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

var versionRe = regexp.MustCompile(`\d+(\.\d+)+[\w.+-]*`)

// versions holds what a CLI answered, by its path and when the file last changed.
var versions sync.Map

// agentVersion is GET /v1/agents/{id}/version: what the agent's CLI answers to --version, "" when
// it is not installed or does not say.
func (sv *Server) agentVersion(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !slices.Contains(agents.CLIs, id) {
		writeJSON(w, 404, map[string]string{"error": "no such agent: " + text.Clean(id)})
		return
	}
	v := ""
	all := sv.ready()
	if i := slices.IndexFunc(all, func(a agents.Ready) bool { return a.Name == id }); i >= 0 && all[i].Ready {
		v = cliVersion(r.Context(), all[i].Detail)
	}
	writeJSON(w, 200, map[string]string{"version": v})
}

func cliVersion(ctx context.Context, path string) string {
	fi, err := os.Stat(path)
	if err != nil {
		return ""
	}
	key := path + "@" + fi.ModTime().String()
	if v, ok := versions.Load(key); ok {
		return v.(string)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	cmd.Env = agents.Scrub(os.Environ()) // smithy's own keys are not the agent's
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	v := versionRe.FindString(string(out))
	versions.Store(key, v)
	return v
}
