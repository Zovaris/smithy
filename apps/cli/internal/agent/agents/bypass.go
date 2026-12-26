package agents

import (
	"os"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// PermissionsEnv is the default of agent.permissions where smithy runs in a place of its own: the
// Docker image sets it to bypass. The setting wins over it.
const PermissionsEnv = "SMITHY_AGENT_PERMISSIONS"

// BypassSet reports whether agents run without their harness's permission checks
// (agent.permissions, from the user settings only).
func BypassSet() bool {
	v, src, err := config.Effective("agent.permissions")
	if err != nil {
		return false
	}
	if src == "default" {
		if e := os.Getenv(PermissionsEnv); e != "" {
			v = e
		}
	}
	return v == "bypass"
}

// bypass reports whether this run skips the permission checks. A read-only run never does, and
// neither does one the user put in the OS sandbox.
func (o Options) bypass() bool { return o.Bypass && !o.ReadOnly && o.Sandbox != "native" }

// BypassNote is what an unattended agent is told when nothing it runs is denied.
const BypassNote = "Unattended run: nobody is there to answer, so decide and finish the task. " +
	"To check something in a browser, start the one in the CHROME_PATH variable when that is set. " +
	"A check that can't run here is no reason to stop: finish, open the pull request and say in it what was not checked."

// everyTool is the allow-list that allows every tool of smithy's own API loop.
var everyTool = []string{"Read", "Edit", "Write", "Glob", "Grep", "Bash(*)"}
