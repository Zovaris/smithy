package agents

import (
	"errors"
	"fmt"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/sandbox"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop/tools"
	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/proof"
)

// APIChat is what one daemon session on api:<provider>/<model> needs: the provider, the tools
// under the --profile auto rules (Tools.Permit is the policy a person may overrule) and Hard,
// the secret rules no answer overrules.
type APIChat struct {
	Provider    apiloop.Provider
	Name, Model string
	Tools       apiloop.Tools
	Hard        apiloop.Tools
	Close       func()
}

// ErrNoKey means an API agent has no key in smithy's auth store; a role chain moves past it.
var ErrNoKey = errors.New("no key")

// NewAPIChat builds an APIChat for target in cwd, with the same key, sandbox and tool rules as
// `smithy agent --backend api`.
func NewAPIChat(target, cwd string) (*APIChat, error) {
	name, model, err := apiloop.ParseTarget(target)
	if err != nil {
		return nil, err
	}
	if APIProvider == nil {
		return nil, errors.New("no API provider in this binary")
	}
	mode, err := sandbox.SandboxMode()
	if err != nil {
		return nil, fmt.Errorf("auto.sandbox: %v (fails closed)", err)
	}
	key := ""
	if info, _ := apiloop.Lookup(name); info.Service != "" {
		svc := info.Service
		if key = auth.Stored(svc); key == "" {
			return nil, fmt.Errorf("%w for %s; store one with: smithy auth set %s", ErrNoKey, name, svc)
		}
	}
	p, err := APIProvider(name, key, "")
	if err != nil {
		return nil, errors.New(proof.Redact(err.Error()))
	}
	set, err := apiTools(Options{Cwd: cwd}, model, mode, sandbox.HostProbe())
	if err != nil {
		return nil, fmt.Errorf("auto.sandbox: %v (fails closed)", err)
	}
	hard := &tools.Set{Cwd: cwd, Model: model, Allow: []string{"Read", "Edit", "Write", "Glob", "Grep", "Bash(*)"}, Deny: SecretDenied(), Hosts: set.Hosts}
	return &APIChat{Provider: p, Name: name, Model: model, Hard: hard,
		Tools: withCodeMode(withMemory(set, cwd, false), config.Get("agent.code_mode", "false") == "true"), Close: func() { set.Close() }}, nil
}
