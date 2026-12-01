package usage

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
