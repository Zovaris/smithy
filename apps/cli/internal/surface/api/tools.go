package api

import "time"

// Use is how often something was used, from the sessions' log: the last 7 and 30 days, today included.
type Use struct {
	Calls7   int        `json:"calls7"`
	Failed7  int        `json:"failed7"`
	Calls30  int        `json:"calls30"`
	Failed30 int        `json:"failed30"`
	Total    int        `json:"total"`
	Last     *time.Time `json:"last,omitempty"`
}

// ToolInfo is one tool. Switch is false for a tool smithy cannot take away by itself.
type ToolInfo struct {
	Name    string `json:"name"`
	About   string `json:"about,omitempty"`
	Group   string `json:"group,omitempty"`
	Who     string `json:"who,omitempty"` // "sessions": not in background work; "bots": only in chats; "": everywhere
	Enabled bool   `json:"enabled"`
	Switch  bool   `json:"switch"`
	Use     Use    `json:"use"`
}

// ToolServer is where tools come from. Kind: smithy (its MCP server), api (the tools of the agents smithy
// runs by itself), apps (Composio), external (a server smithy passes on), own (one an agent has by itself).
type ToolServer struct {
	Name      string     `json:"name"`
	Kind      string     `json:"kind"`
	Transport string     `json:"transport,omitempty"`
	At        string     `json:"at,omitempty"` // the host or the program, without arguments: those may hold a secret
	Enabled   bool       `json:"enabled"`
	Switch    bool       `json:"switch"`
	Agents    []string   `json:"agents"` // the agents that get it
	Use       Use        `json:"use"`
	Tools     []ToolInfo `json:"tools"`
}

// ToolList is GET /v1/tools. Silent are the agents whose sessions do not write their tool calls down, so
// no count has them.
type ToolList struct {
	Servers []ToolServer `json:"servers"`
	Silent  []string     `json:"silent"`
}

// SkillInfo is one skill, by name: the copies several agents have of it count as one.
type SkillInfo struct {
	Name  string `json:"name"`
	About string `json:"about,omitempty"`
	From  string `json:"from"` // smithy, user or project
	// Projects are the projects that have it, for a skill of a project.
	Projects []string `json:"projects,omitempty"`
	Path     string   `json:"path"`
	// Agents get it in the sessions smithy starts. Fixed get it too, and cannot be told to leave it out.
	Agents []string `json:"agents"`
	Fixed  []string `json:"fixed"`
	Every  bool     `json:"every"` // smithy hands it to every agent (kit.skills)
	On     bool     `json:"on"`
	Switch bool     `json:"switch"`
	Use    Use      `json:"use"`
}

// SkillList is GET /v1/skills. Missing are smithy's own skills that this machine does not have.
type SkillList struct {
	Skills  []SkillInfo `json:"skills"`
	Missing []string    `json:"missing"`
	Silent  []string    `json:"silent"`
}

// SkillText is GET /v1/skills/{name}: the skill's SKILL.md.
type SkillText struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Text string `json:"text"`
}

// SkillEdit is PUT /v1/skills/{name}. A nil field stays as it is.
type SkillEdit struct {
	On    *bool `json:"on,omitempty"`
	Every *bool `json:"every,omitempty"`
}
