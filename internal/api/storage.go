package api

// StoragePart is one line of GET /v1/storage: what a kind of smithy data takes on disk. Clean
// names the POST /v1/storage/clean action that frees it ("" when none does); Within names the
// file it lives in when it is not a folder of its own (memory sits in smithy.db).
type StoragePart struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Bytes  int64  `json:"bytes"`
	Count  int    `json:"count,omitempty"`
	Path   string `json:"path,omitempty"`
	Within string `json:"within,omitempty"`
	Clean  string `json:"clean,omitempty"`
}

// StorageReport is GET /v1/storage: smithy's data by kind, Total the smithy home's disk use
// (memory is inside smithy.db, so it is not added twice). Prunable counts the archived sessions
// older than Days, the default of the "sessions" clean action.
type StorageReport struct {
	Home      string        `json:"home"`
	Total     int64         `json:"total"`
	Parts     []StoragePart `json:"parts"`
	Prunable  int           `json:"prunable"`
	Days      int           `json:"days"`
	AutoClean bool          `json:"auto_clean"`
}

// StorageClean is POST /v1/storage/clean: Action is sessions (archived sessions older than Days),
// vacuum (smithy.db), logs or caches.
type StorageClean struct {
	Action string `json:"action"`
	Days   int    `json:"days"`
}

// StorageFreed is what a clean or a worktree removal did: the space freed and how many items went;
// Kept names what was left and why.
type StorageFreed struct {
	Action  string   `json:"action"`
	Freed   int64    `json:"freed"`
	Removed int      `json:"removed"`
	Kept    []string `json:"kept,omitempty"`
}

// StoragePR is a worktree branch's newest pull request: OPEN, MERGED or CLOSED. Head is the
// commit its branch pointed at; a merged PR counts for a worktree only at that commit.
type StoragePR struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	URL    string `json:"url"`
	Head   string `json:"head,omitempty"`
}

// StorageWorktree is one linked worktree of a repo. Kind is smithy (at the git.worktree path),
// agent (under an agent's own folder such as .claude/worktrees) or other. Merged is true when its
// PR merged, or with no PR known when every commit on it is already in the base branch. Busy
// means a working session runs in it; Here that it holds the daemon's own folder. Neither can be
// removed; a Dirty one only with force.
type StorageWorktree struct {
	Path   string     `json:"path"`
	Branch string     `json:"branch"`
	Kind   string     `json:"kind"`
	Bytes  int64      `json:"bytes"`
	Dirty  bool       `json:"dirty,omitempty"`
	Locked bool       `json:"locked,omitempty"`
	Merged bool       `json:"merged,omitempty"`
	Busy   bool       `json:"busy,omitempty"`
	Here   bool       `json:"here,omitempty"`
	PR     *StoragePR `json:"pr,omitempty"`
}

// StorageRepo is one project repo and its linked worktrees (the main checkout is never listed).
type StorageRepo struct {
	Repo      string            `json:"repo"`
	Name      string            `json:"name"`
	Worktrees []StorageWorktree `json:"worktrees"`
	Error     string            `json:"error,omitempty"`
}

// StorageWorktrees is GET /v1/storage/worktrees: every known project repo's worktrees, and
// whether merged clean ones go on their own (git.worktree_auto_remove).
type StorageWorktrees struct {
	Repos []StorageRepo `json:"repos"`
	Auto  bool          `json:"auto"`
}

// StorageRemove is POST /v1/storage/worktrees/remove: one listed worktree of repo, or with Merged
// every merged one that is clean. Force removes a dirty one (the second confirm).
type StorageRemove struct {
	Repo   string `json:"repo"`
	Path   string `json:"path,omitempty"`
	Merged bool   `json:"merged,omitempty"`
	Force  bool   `json:"force,omitempty"`
}
