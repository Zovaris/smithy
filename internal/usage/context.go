package usage

import "strings"

// contextWindows is each model family's context window in tokens, matched by substring in order.
var contextWindows = []struct {
	match string
	size  int64
}{
	{"[1m]", 1_000_000}, {"claude", 200_000}, {"opus", 200_000}, {"sonnet", 200_000}, {"haiku", 200_000},
	{"gpt-6.2-sol", 500_000}, {"gpt-6.1-terra", 500_000}, {"gpt-6.1-sol", 500_000},
	{"gpt-6", 272_000}, {"gpt-5.6", 272_000}, {"gpt-5", 400_000}, {"gpt-4.1", 1_000_000}, {"gpt-4o", 128_000}, {"o3", 200_000}, {"o4", 200_000},
	{"gemini", 1_000_000}, {"deepseek", 128_000}, {"qwen", 128_000}, {"kimi", 256_000}, {"glm", 128_000},
}

// ContextWindow is model's context window; 0 when unknown.
func ContextWindow(model string) int64 {
	model = strings.ToLower(model)
	for _, c := range contextWindows {
		if strings.Contains(model, c.match) {
			return c.size
		}
	}
	return 0
}

type ContextItem struct {
	Name   string `json:"name"`
	Tokens int64  `json:"tokens"`
}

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
}
