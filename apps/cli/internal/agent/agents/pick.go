package agents

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roles"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// Pick is a model a person named: the agent that runs it (for smithy's own API loop
// api:<provider>/<model>, with Model empty) and the effort, "" for the usual one.
type Pick struct {
	Agent  string `json:"agent"`
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
}

// String is the form the auto.model setting keeps: <agent>:<model>[#<effort>].
func (p Pick) String() string {
	s := roles.Entry{Agent: p.Agent, Model: p.Model}.String()
	if p.Effort != "" {
		s += "#" + p.Effort
	}
	return s
}

// ParsePick reads what String writes.
func ParsePick(s string) (Pick, error) {
	s, effort, _ := strings.Cut(strings.TrimSpace(s), "#")
	e, err := roles.Parse(s)
	if err != nil {
		return Pick{}, err
	}
	if e.Agent == roles.Session {
		return Pick{}, fmt.Errorf("bad model %q: <agent>:<model>[#<effort>]", s)
	}
	if effort != "" {
		effort, _ = ClampEffort(effort)
	}
	return Pick{Agent: e.Agent, Model: e.Model, Effort: effort}, nil
}

func init() {
	config.NormalPick = func(raw string) (string, error) {
		p, err := ParsePick(raw)
		return p.String(), err
	}
}

// Text is p as a person reads it.
func (p Pick) Text() string {
	model := p.Model
	if a, ok := strings.CutPrefix(p.Agent, "api:"); ok {
		_, model, _ = strings.Cut(a, "/")
	}
	s := DisplayName(p.Agent)
	if model != "" {
		s += " with " + model
	}
	if p.Effort != "" {
		s += ", " + p.Effort + " effort"
	}
	return s
}

// PickOf is the model a person chose for the workers of item of a warden batch. The work packages set
// it: it is read from smithy's own state, never from a task file or an issue, whose text is untrusted.
var PickOf func(batch, item string) (Pick, bool)

// picked is the choice for the warden item whose brief or log o names.
func picked(o Options) (Pick, bool) {
	if PickOf == nil {
		return Pick{}, false
	}
	logs := []string{o.Log}
	if p, ok := strings.CutSuffix(o.PromptFile, ".brief.md"); ok {
		if abs, err := filepath.Abs(p); err == nil {
			logs = append(logs, abs+".log")
		}
	}
	for _, l := range logs {
		if batch, id := cardOf(l, o.Cwd); batch != "" {
			if p, ok := PickOf(batch, id); ok {
				return p, true
			}
		}
	}
	return Pick{}, false
}

// runPick runs o on p, whatever role, tier or agent the caller asked for.
func runPick(o Options, p Pick) int {
	if p.Effort != "" {
		o.Effort = p.Effort
	}
	o.Role, o.Backend = "", ""
	os.Unsetenv("AGENT_PROTOCOL")
	fmt.Fprintf(os.Stderr, "smithy agent: this task runs on %s, as a person chose\n", p.Text())
	return runEntry(o, roles.Entry{Agent: p.Agent, Model: p.Model}, nil)
}
