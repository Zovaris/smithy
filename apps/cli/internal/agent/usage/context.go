package usage

type ContextItem struct {
	Name   string `json:"name"`
	Tokens int64  `json:"tokens"`
}

// The prompt categories a ContextReport's Parts name, in the order they are shown.
const (
	PartSystem   = "System prompt"
	PartTools    = "Built-in tools"
	PartMCP      = "MCP tools"
	PartSkills   = "Skills"
	PartMemory   = "Memory files"
	PartMessages = "Messages"
	PartOther    = "Other"
)

// PartOrder is every category in display order.
var PartOrder = []string{PartSystem, PartTools, PartMCP, PartSkills, PartMemory, PartMessages, PartOther}

type ContextReport struct {
	Model       string        `json:"model"`
	Window      int64         `json:"window"`
	Used        int64         `json:"used"`
	System      int64         `json:"system"`
	Tools       int64         `json:"tools"`
	Skills      int64         `json:"skills"`
	History     int64         `json:"history"`
	Estimated   bool          `json:"estimated"`
	Breakdown   bool          `json:"breakdown"`
	SkillsKnown bool          `json:"skills_known"`
	ToolsKnown  bool          `json:"tools_known"`
	ToolDetails []ContextItem `json:"tool_details,omitempty"`
	// Parts is the estimated size of each prompt category; nil falls back to the fields above.
	Parts []ContextItem `json:"parts,omitempty"`
	// Reserved is what the harness keeps free before it compacts (Claude Code's autocompact buffer).
	Reserved int64 `json:"reserved,omitempty"`
	// LimitFrom is the context limit level (model, provider or global) that capped Window; "" when
	// Window is the model's own.
	LimitFrom string `json:"limit_from,omitempty"`
}

// Categories is the report's prompt categories, from Parts or the older System/Tools/Skills/History.
func (r ContextReport) Categories() []ContextItem {
	if len(r.Parts) > 0 {
		return r.Parts
	}
	out := []ContextItem{{Name: PartSystem, Tokens: r.System}}
	if r.ToolsKnown {
		out = append(out, ContextItem{Name: PartTools, Tokens: r.Tools})
	}
	if r.SkillsKnown {
		out = append(out, ContextItem{Name: PartSkills, Tokens: r.Skills})
	}
	out = append(out, ContextItem{Name: PartMessages, Tokens: r.History})
	return dropEmpty(out)
}

func dropEmpty(p []ContextItem) []ContextItem {
	out := make([]ContextItem, 0, len(p))
	for _, i := range p {
		if i.Tokens > 0 {
			out = append(out, i)
		}
	}
	return out
}

// Balance makes the estimated parts add up to the measured used: a residual of at most a tenth
// of used becomes Other, anything larger rescales every part by the same factor (the largest
// part takes the rounding). Empty parts are dropped; used 0 keeps the estimates as they are.
func Balance(parts []ContextItem, used int64) []ContextItem {
	out := dropEmpty(parts)
	est := int64(0)
	for _, p := range out {
		est += p.Tokens
	}
	if used <= 0 || est == used {
		return out
	}
	if est == 0 {
		return []ContextItem{{Name: PartOther, Tokens: used}}
	}
	if r := used - est; r > 0 && r*10 <= used {
		return append(out, ContextItem{Name: PartOther, Tokens: r})
	}
	total, big := int64(0), 0
	for i := range out {
		out[i].Tokens = out[i].Tokens * used / est
		total += out[i].Tokens
		if out[i].Tokens > out[big].Tokens {
			big = i
		}
	}
	out[big].Tokens += used - total
	return dropEmpty(out)
}
