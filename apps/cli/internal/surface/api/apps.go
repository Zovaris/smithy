package api

// AppsReq is a call of a session's apps tools: Work searches, Tool runs.
type AppsReq struct {
	Work string         `json:"work,omitempty"`
	Tool string         `json:"tool,omitempty"`
	Args map[string]any `json:"args,omitempty"`
}

// AppUse is who may use a connected app and whether it asks. Nobody may until the user picks.
type AppUse struct {
	AllBots  bool     `json:"all_bots"`
	Bots     []string `json:"bots"`
	Sessions bool     `json:"sessions"`         // sessions that are not a bot's
	Ask      bool     `json:"ask"`              // ask before an action that is not marked as only reading
	Always   []string `json:"always,omitempty"` // actions the user said not to be asked about again
}

// AppInfo is an app of Composio. State: "" (not connected), waiting (the sign-in is open), connected, or
// broken (the sign-in ended or was taken back).
type AppInfo struct {
	Slug  string  `json:"slug"`
	Name  string  `json:"name"`
	About string  `json:"about,omitempty"`
	Tools int     `json:"tools,omitempty"`
	State string  `json:"state,omitempty"`
	Why   string  `json:"why,omitempty"`
	Setup bool    `json:"setup,omitempty"` // Composio has no sign-in of its own for it: it needs one made there first
	Use   *AppUse `json:"use,omitempty"`
}

// AppList is GET /v1/apps. Key is the stored key's last characters, never the key.
type AppList struct {
	Key      string    `json:"key,omitempty"`
	Env      string    `json:"env,omitempty"`      // the variable the key comes from, when it is not stored
	Personal bool      `json:"personal,omitempty"` // a personal key: Composio does not say which actions only read
	Error    string    `json:"error,omitempty"`
	Apps     []AppInfo `json:"apps"`
	Bots     []string  `json:"bots"`
}

// AppPage is GET /v1/apps/find.
type AppPage struct {
	Apps  []AppInfo `json:"apps"`
	Next  string    `json:"next,omitempty"`
	Total int       `json:"total"`
}

// AppLink is POST /v1/apps/{app}/connect: the page to sign in on, and the account to ask about.
type AppLink struct {
	URL     string `json:"url"`
	Account string `json:"account"`
}
