package agents

import "github.com/Zovaris/smithy/apps/cli/internal/agent/agents/skills"

// Usage texts for `smithy <command> --help`, printed by the dispatcher.
var (
	AgentUsage   = agentUsage
	ConsultUsage = consultUsage
	RouteUsage   = routeUsage
	SkillsUsage  = skills.Usage
	SetupUsage   = setupUsage
)
