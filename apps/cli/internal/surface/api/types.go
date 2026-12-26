package api

import (
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/skills"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

// AgentChoice is the agent (and model, for a CLI) new sessions start with.
type AgentChoice struct {
	Agent string `json:"agent"`
	Model string `json:"model,omitempty"`
}

// ModelReq is a model as a person named it, for the MCP tool model. Scope is conversation or default.
type ModelReq struct {
	Agent  string `json:"agent,omitempty"`
	Model  string `json:"model"`
	Effort string `json:"effort,omitempty"`
	Scope  string `json:"scope"`
}

// MergeReq is a pull request a chat session wants merged, for the MCP tool merge. Checked is what the
// session ran on it and what came out, in its own words.
type MergeReq struct {
	PR      string `json:"pr"`
	Checked string `json:"checked"`
}

// IssueReq is an issue a chat session wants filed, for the MCP tool issue.
type IssueReq struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// RoutineReq is what a chat session wants done with the routines of its channel, for the MCP tool routine.
// Action is add, on, off or list.
type RoutineReq struct {
	Action string `json:"action"`
	Name   string `json:"name,omitempty"`
	Prompt string `json:"prompt,omitempty"`
	Cron   string `json:"cron,omitempty"`
	TZ     string `json:"tz,omitempty"`
	// Event starts it instead of Cron: a GitHub event a schedule takes, with Label for issue_labeled.
	Event string `json:"event,omitempty"`
	Label string `json:"label,omitempty"`
}

// WakeReq is when a chat session comes back to its conversation by itself, for the MCP tool wake. Action is
// set, cancel or list; At is RFC 3339, and with PR it is the latest.
type WakeReq struct {
	Action  string `json:"action"`
	Note    string `json:"note,omitempty"`
	Minutes int    `json:"minutes,omitempty"`
	At      string `json:"at,omitempty"`
	PR      string `json:"pr,omitempty"`
	ID      string `json:"id,omitempty"`
}

// Wake is a time a session comes back to its conversation by itself, or sooner when something happens in PR.
type Wake struct {
	ID   string    `json:"id"`
	At   time.Time `json:"at"`
	PR   string    `json:"pr,omitempty"`
	Note string    `json:"note"`
	Seen string    `json:"seen,omitempty"` // how PR stood when it was last looked at
}

// BotReq is what a chat session asks about the bots, for the MCP tool bot. Action is list, ask or propose.
// ask sends Text to the bot Name; for propose the rest is the new bot's file and where it answers: Channel is one
// there is, NewChannel one to make on App.
type BotReq struct {
	Action       string `json:"action"`
	Name         string `json:"name,omitempty"`
	Text         string `json:"text,omitempty"`
	About        string `json:"about,omitempty"`
	Instructions string `json:"instructions,omitempty"`
	Autonomy     string `json:"autonomy,omitempty"`
	Model        string `json:"model,omitempty"`
	Effort       string `json:"effort,omitempty"`
	Skills       string `json:"skills,omitempty"`
	Face         string `json:"face,omitempty"`
	Channel      string `json:"channel,omitempty"`
	NewChannel   string `json:"new_channel,omitempty"`
	App          string `json:"app,omitempty"`
}

// PersonReq is what somebody asks smithy to know or to forget about them, for the MCP tool person.
type PersonReq struct {
	Name     string   `json:"name,omitempty"`
	Language string   `json:"language,omitempty"`
	Talk     string   `json:"talk,omitempty"`
	Words    string   `json:"words,omitempty"`
	Work     string   `json:"work,omitempty"`
	Forget   []string `json:"forget,omitempty"`
}

// NewBot is a bot that waits for a person's yes: its file, and the channel it answers in, by key, or the
// one to make: New, beside the channel Near, for the project Dir.
type NewBot struct {
	Name    string `json:"name"`
	Text    string `json:"text"`
	Channel string `json:"channel,omitempty"`
	New     string `json:"new,omitempty"`
	Near    string `json:"near,omitempty"`
	Dir     string `json:"dir,omitempty"`
}

// BusStartReq is what a session asks for when it starts a child session.
type BusStartReq struct {
	Agent   string `json:"agent"`
	Model   string `json:"model"`
	Effort  string `json:"effort"`
	Dir     string `json:"dir"`
	Message string `json:"message"`
}

// Channel is one chat channel of GET /v1/connect/channels. Key names it for a test; At is its place in
// connect.channels, -1 for a channel of the older setting From; Error is why it is off, or not
// working right now.
type Channel struct {
	Key     string   `json:"key"`
	At      int      `json:"at"`
	Name    string   `json:"name"`
	App     string   `json:"app"`
	Bot     string   `json:"bot"`
	As      string   `json:"as,omitempty"` // the bot file it answers as
	Channel string   `json:"channel"`
	Mode    string   `json:"mode"`
	Trigger string   `json:"trigger,omitempty"`
	Project string   `json:"project,omitempty"`
	Users   []string `json:"users"`
	Kinds   []string `json:"kinds"`
	Prompt  string   `json:"prompt,omitempty"`
	From    string   `json:"from,omitempty"`
	Error   string   `json:"error,omitempty"`
	// Locked is an entry smithy cannot read whole: it can be removed, not edited.
	Locked bool `json:"locked,omitempty"`
	// Older are the older settings that name the same place; removing the channel removes them.
	Older []string `json:"older,omitempty"`
	// Shared says who answers when other bots have a channel in the same place.
	Shared string `json:"shared,omitempty"`
}

// ChatBot is one bot connection. Its token is never in it.
type ChatBot struct {
	App      string `json:"app"`
	Name     string `json:"name"`
	Channels int    `json:"channels"`
	Stored   bool   `json:"stored"`
	Error    string `json:"error,omitempty"`
}

// ChatApp is a chat app and where a person finds what its forms ask for. Socket is the hint for its
// second token, "" for an app with one.
type ChatApp struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Channel string `json:"channel"`
	Users   string `json:"users"`
	Token   string `json:"token"`
	Socket  string `json:"socket,omitempty"`
}

// ChannelList is GET /v1/connect/channels; Error is a problem that belongs to no channel. Rev names
// the settings the list was read from, and a change sends it back. Editable says whether this
// caller may change it.
type ChannelList struct {
	Channels []Channel `json:"channels"`
	Bots     []ChatBot `json:"bots"`
	Apps     []ChatApp `json:"apps"`
	Kinds    []string  `json:"kinds"`
	Rev      string    `json:"rev"`
	Editable bool      `json:"editable"`
	Error    string    `json:"error,omitempty"`
}

// ChannelEdit is POST (save) and DELETE /v1/connect/channels. At and Key are the channel's own; At -1
// with no Key adds a new one. Rev is the list's: the answer is 409 when the settings changed since.
type ChannelEdit struct {
	Rev     string  `json:"rev"`
	At      int     `json:"at"`
	Key     string  `json:"key"`
	Channel Channel `json:"channel"`
}

// BotTokens is PUT /v1/connect/bots/{app}/{bot}: an empty token keeps the stored one.
type BotTokens struct {
	Token  string `json:"token"`
	Socket string `json:"socket"`
}

// ChannelsSaved is the answer to a change of the channels or bots: the list after it, the changed
// channel's key, and whether the daemon must be restarted for it to count.
type ChannelsSaved struct {
	Key     string      `json:"key"`
	Restart bool        `json:"restart"`
	List    ChannelList `json:"list"`
}

// FieldError is a refused change with the form field it is about; Field "rev" means the settings
// changed since they were read.
type FieldError struct {
	Field string `json:"field"`
	Msg   string `json:"error"`
}

func (e *FieldError) Error() string { return e.Msg }

// ConnectTestResult is POST /v1/connect/test: one line per channel tried, or why none was.
type ConnectTestResult struct {
	Results []string `json:"results"`
	Error   string   `json:"error,omitempty"`
}

// ProviderTestResult is POST /v1/providers/{name}/test: the models the provider's endpoint
// listed, or why it could not be reached.
type ProviderTestResult struct {
	OK     bool     `json:"ok"`
	Models []string `json:"models"`
	Error  string   `json:"error,omitempty"`
}

// QuestionsMax is the most questions one ask may step through.
const QuestionsMax = 4

// Skipped is the answer a stepped ask records for a question the user skipped.
const Skipped = "skipped"

// Question is one step of a stepped ask.
type Question struct {
	Question string   `json:"question"`
	Topic    string   `json:"topic,omitempty"`
	Options  []string `json:"options,omitempty"`
	Previews []string `json:"previews,omitempty"`
	Other    bool     `json:"other,omitempty"` // a free-text answer is taken besides the options
}

// JoinAnswers is a stepped ask's one answer: a line per question, "<question> → <answer>"
// (Skipped for a skipped one), in order.
func JoinAnswers(qs []Question, as []string) string {
	var b strings.Builder
	for i, q := range qs {
		a := Skipped
		if i < len(as) && strings.TrimSpace(as[i]) != "" {
			a = strings.TrimSpace(as[i])
		}
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(q.Question + " → " + a)
	}
	return b.String()
}

// PreviewMax caps one option's preview: markdown with code fences, diffs or image links.
const PreviewMax = 8 << 10

// Decision is a question waiting on (or answered by) someone.
type Decision struct {
	ID       string   `json:"id"`
	Question string   `json:"question"`
	Options  []string `json:"options,omitempty"`
	Previews []string `json:"previews,omitempty"` // markdown per option, "" for none; at most PreviewMax bytes each
	Topic    string   `json:"topic,omitempty"`    // a short label for the card, e.g. "Landing page"
	// Questions, when set, makes this a stepped ask of 2 to QuestionsMax questions answered
	// together; Question, Options, Previews and Topic then mirror the first one.
	Questions []Question `json:"questions,omitempty"`
	Multi     bool       `json:"multi,omitempty"` // several options may be picked; the answer joins them with ", "
	Other     bool       `json:"other,omitempty"` // a free-text answer is taken besides the options
	Asked     time.Time  `json:"asked"`
	Session   string     `json:"session,omitempty"` // the session that asked; "" for a warden or workflow question
	Until     time.Time  `json:"until,omitzero"`    // when an unanswered secret: decision is denied
	Outcome   *Outcome   `json:"outcome,omitempty"`
	// Starts is the routine a yes turns on.
	Starts *workflow.Schedule `json:"starts,omitempty"`
	// Makes is the bot a yes creates.
	Makes *NewBot `json:"makes,omitempty"`
}

// DirList is GET /v1/fs: the folders inside Dir, hidden ones left out.
type DirList struct {
	Dir    string   `json:"dir"`
	Parent string   `json:"parent,omitempty"`
	Dirs   []string `json:"dirs"`
}

// KeyRow is one stored API key, masked.
type KeyRow struct {
	Service string `json:"service"`
	Masked  string `json:"masked"`
}

// KitChoice is what goes into every driven CLI (kit.mcp, kit.skills).
type KitChoice struct {
	MCP    bool     `json:"mcp"`
	Skills []string `json:"skills"`
}

// LinkIssue is one issue a session links: a Linear issue (ID TK-123) or a GitHub issue (ID #12).
type LinkIssue struct {
	Kind      string `json:"kind"`
	ID        string `json:"id"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Status    string `json:"status"`
	Assignee  string `json:"assignee,omitempty"`
	Milestone string `json:"milestone,omitempty"`
}

// Mail is one message between two sessions of this daemon; N orders it (the store sequence).
type Mail struct {
	N    int64     `json:"n"`
	From string    `json:"from"`
	To   string    `json:"to"`
	Text string    `json:"text"`
	Time time.Time `json:"time"`
}

// Outcome is the recorded answer. Won is true only in the response to the answer that won.
type Outcome struct {
	ID     string    `json:"id"`
	Answer string    `json:"answer"`
	By     string    `json:"by"`
	At     time.Time `json:"at"`
	Won    bool      `json:"won"`
}

// Project is one folder new sessions on this daemon can start in.
type Project struct {
	Dir  string `json:"dir"`
	Name string `json:"name"`
}

// ProjectList is GET /v1/projects: this daemon's saved (pinned) projects in the order added, the
// default, and Known: every project it knows (saved ones, folders local clients opened, the
// folders of its sessions), last active first. Hidden is the folders removed from that list.
type ProjectList struct {
	Projects []Project `json:"projects"`
	Default  string    `json:"default,omitempty"`
	Known    []Known   `json:"known,omitempty"`
	Hidden   []string  `json:"hidden,omitempty"`
}

// Known is one project the daemon knows: a folder, resolved to its git root. A folder that is no
// git repo but holds repos one level down is a parent: Repos lists them, and the known projects
// inside it name it as their Parent. Sessions counts its sessions (a parent's include its repos').
type Known struct {
	Dir      string    `json:"dir"`
	Name     string    `json:"name"`
	Sessions int       `json:"sessions"`
	Last     time.Time `json:"last,omitzero"`
	Saved    bool      `json:"saved,omitempty"`
	Git      bool      `json:"git,omitempty"`
	Parent   string    `json:"parent,omitempty"`
	Repos    []string  `json:"repos,omitempty"`
}

// PromptState says which file the system prompt's base text comes from: the user file at Path
// when Active, else the default built into smithy.
type PromptState struct {
	Path   string `json:"path"`
	Active bool   `json:"active"`
}

// ScheduleDetail is GET /v1/schedules/{name}: the schedule, its source, the runs it started and,
// for a webhook on this machine, its token.
type ScheduleDetail struct {
	Info    workflow.SchedInfo `json:"info"`
	Source  string             `json:"source"`
	History []workflow.Record  `json:"history"`
	Hook    string             `json:"hook,omitempty"`
}

// ScheduleList is GET /v1/schedules.
type ScheduleList struct {
	Schedules []workflow.SchedInfo `json:"schedules"`
}

// Session is one conversation with an agent in a folder.
type Session struct {
	ID    string `json:"id"`
	Agent string `json:"agent"`
	Model string `json:"model,omitempty"`
	// Role is the model role (roles.main) whose chain the session follows on a usage limit;
	// Provider the custom provider its CLI reaches. Both empty for a session started on a named agent.
	Role     string `json:"role,omitempty"`
	Provider string `json:"provider,omitempty"`
	Effort   string `json:"effort,omitempty"`
	Dir      string `json:"dir"`
	// Instructions are the standing ones of a session in a chat, the channel's prompt last.
	Instructions string `json:"instructions,omitempty"`
	// Bot is the bot that answers in a chat session, Channel the chat channel it is in (<app>/<id>) and
	// Routine the schedule that started it.
	Bot     string    `json:"bot,omitempty"`
	Channel string    `json:"channel,omitempty"`
	Routine string    `json:"routine,omitempty"`
	Title   string    `json:"title"`
	Status  string    `json:"status"`
	Detail  string    `json:"detail,omitempty"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
	// Active is the last message in the session, you or the agent; its start before one.
	Active time.Time    `json:"active,omitempty"`
	Usage  *usage.Usage `json:"usage,omitempty"`
	PRs    []string     `json:"prs,omitempty"`
	Links  []string     `json:"links,omitempty"`
	Parent string       `json:"parent,omitempty"`
	// ForkOf is the session this one was forked from, at its message ForkAt (that message's
	// event seq); the fork starts with the conversation up to it.
	ForkOf string `json:"fork_of,omitempty"`
	ForkAt int64  `json:"fork_at,omitempty"`
	// CutFrom is the session a /cut continued into this one; CutTo the one this session was cut
	// into. The history before the cut stays in the older session.
	CutFrom string `json:"cut_from,omitempty"`
	CutTo   string `json:"cut_to,omitempty"`
	// Goal is pinned by a person (/goal); the daemon continues the session toward it.
	Goal      string `json:"goal,omitempty"`
	GoalState string `json:"goal_state,omitempty"`
	GoalTurns int    `json:"goal_turns,omitempty"`
	// Wakes is when a bot comes back to the conversation by itself.
	Wakes []Wake `json:"wakes,omitempty"`
	// Archived sessions stay in the store but leave the session lists until unarchived.
	Archived bool `json:"archived,omitempty"`
}

// SessionLinks is GET /v1/sessions/{id}/links: the PRs a session opened or works on (its
// branch's PR, a linked URL) and the issues named in its branch, PRs, prompts or /link refs.
type SessionLinks struct {
	Session string       `json:"session"`
	PRs     []ghx.PRLink `json:"prs"`
	Issues  []LinkIssue  `json:"issues"`
	URLs    []LinkURL    `json:"urls,omitempty"`
	Error   string       `json:"error,omitempty"`
	Checked time.Time    `json:"checked"`
}

// ChangePR is one open PR in a session's changes: its checks are ok, failing, pending or "".
type ChangePR struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	Branch string `json:"branch,omitempty"`
	Checks string `json:"checks,omitempty"`
	Draft  bool   `json:"draft,omitempty"`
}

// SessionChanges is the session_changes event: the git state of the session's folder (branch,
// uncommitted lines) and, when gh works there, the branch's open PR and your other open PRs.
type SessionChanges struct {
	Session string     `json:"session"`
	Branch  string     `json:"branch,omitempty"`
	Added   int        `json:"added"`
	Removed int        `json:"removed"`
	Files   int        `json:"files"`
	GH      bool       `json:"gh"`
	PR      *ChangePR  `json:"pr,omitempty"`
	Mine    []ChangePR `json:"mine,omitempty"`
	Checked time.Time  `json:"checked"`
}

// LinkURL is a linked URL that is neither a GitHub PR or issue nor a Linear issue: its host
// and path are what the sidebar shows.
type LinkURL struct {
	URL   string `json:"url"`
	Host  string `json:"host"`
	Title string `json:"title"`
}

// SessionList is GET /v1/sessions.
type SessionList struct {
	Sessions  []Session `json:"sessions"`
	LastAgent string    `json:"last_agent"`
	LastModel string    `json:"last_model,omitempty"`
	// Next and Total come with a page (?limit= or ?cursor=): the cursor of the next page ("" on
	// the last) and how many sessions match the filters.
	Next  string `json:"next_cursor,omitempty"`
	Total int    `json:"total,omitempty"`
}

// SettingRow is one known key with its effective value and where it comes from; secrets are masked.
type SettingRow struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"` // how people read the key, the same in the TUI and the web
	Value   string   `json:"value"`
	Src     string   `json:"src"`
	Default string   `json:"default"`
	Meaning string   `json:"meaning"`
	Secret  bool     `json:"secret,omitempty"`
	Kind    string   `json:"kind"`
	Options []string `json:"options,omitempty"`
	Group   string   `json:"group"` // the section it shows under, one of config.Groups
	Min     int      `json:"min,omitempty"`
	Max     int      `json:"max,omitempty"`  // of a number; 0: no top
	Zero    bool     `json:"zero,omitempty"` // 0 counts too, below min
}

// Settings is GET /v1/settings: every setting, the stored API keys and whether serve may launch.
type Settings struct {
	Settings []SettingRow `json:"settings"`
	Keys     []KeyRow     `json:"keys"`
	Serve    bool         `json:"serve"`
	Prompt   PromptState  `json:"prompt"`
}

// Setup is GET /v1/setup: what first run and the pickers show.
type Setup struct {
	Agents    []agents.Ready            `json:"agents"`
	Default   AgentChoice               `json:"default"`
	Chosen    bool                      `json:"chosen"` // false on first run: no agent picked or used yet
	Kit       KitChoice                 `json:"kit"`
	Skills    []string                  `json:"skills"`          // installed skills the kit can link in
	Paths     map[string]string         `json:"paths"`           // skill name to its SKILL.md, to invoke it from chat
	Descs     map[string]string         `json:"descs,omitempty"` // skill name to the one-line description in its SKILL.md frontmatter
	Harnesses []skills.HarnessInventory `json:"harnesses"`
	Effort    agents.EffortRules        `json:"effort"`            // the CLIs that take effort and the levels a session may set
	Welcome   bool                      `json:"welcome,omitempty"` // nobody asked you yet who you are, and you can answer here
}

// State is GET /v1/state.
type State struct {
	PID     int        `json:"pid"`
	Started time.Time  `json:"started"`
	LastSeq int64      `json:"last_seq"`
	Pending []Decision `json:"pending"`
	Serve   any        `json:"serve,omitempty"`
	Version string     `json:"version,omitempty"`
	// Mode is the daemon's lifecycle (attached, linger, persistent); Linger its duration in linger.
	Mode   string `json:"mode,omitempty"`
	Linger string `json:"linger,omitempty"`
	// ExitAt is when the daemon exits on its own, set only with no client and no running work.
	ExitAt *time.Time `json:"exit_at,omitempty"`
	// Working is true while work runs that closing the last client would not stop.
	Working bool `json:"working"`
	// Service is true when the daemon runs under an installed service (smithy daemon install).
	Service bool `json:"service,omitempty"`
	API     int  `json:"api"` // the API version (daemon.APIVersion) a bundled client checks before it talks
	// Sessions is N/max: sessions working now, session.max and how many wait in the queue.
	Sessions SessionSlots `json:"sessions"`
}

// SessionSlots counts live sessions against session.max.
type SessionSlots struct {
	Live   int `json:"live"`
	Max    int `json:"max"`
	Queued int `json:"queued"`
}

// TaskBoard is GET /v1/tasks: a project's task lists, the files `smithy tasks` reads.
type TaskBoard struct {
	Project  string     `json:"project"`
	Statuses []string   `json:"statuses"`
	Lists    []TaskList `json:"lists"`
}

// TaskCard is one task file. PRURL is PR when it is a web link; Blocked is a todo task still
// waiting on a blocker that is not done or dropped.
type TaskCard struct {
	File     string   `json:"file"`
	NN       string   `json:"nn"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	PR       string   `json:"pr,omitempty"`
	PRURL    string   `json:"pr_url,omitempty"`
	Blocked  bool     `json:"blocked,omitempty"`
	Blockers []string `json:"blockers"`
}

// TaskList is one task dir and its tasks in NN order; Project is the folder of the project it
// belongs to, Updated its newest task file's change.
type TaskList struct {
	Dir     string     `json:"dir"`
	Project string     `json:"project"`
	Name    string     `json:"name"`
	Updated time.Time  `json:"updated"`
	Tasks   []TaskCard `json:"tasks"`
}

// PlanList is GET /v1/plans: every plan in the plans folder (Home, <home>/<repo>/<plan>), the
// most recently changed first.
type PlanList struct {
	Home  string     `json:"home"`
	Plans []PlanInfo `json:"plans"`
}

// PlanInfo is one plan: its repo and name, its spec's title, when a file in it last changed, and
// its tasks per status; Blocked counts the todo tasks still waiting on a blocker. Why is the first
// paragraph of its spec, "" when that opens with something else. Session is the one it was made in,
// while the daemon still has it, and Project the folder of its repo, "" when no project has that name.
type PlanInfo struct {
	Repo    string         `json:"repo"`
	Name    string         `json:"name"`
	Title   string         `json:"title"`
	Why     string         `json:"why,omitempty"`
	Session string         `json:"session,omitempty"`
	Project string         `json:"project,omitempty"`
	Updated time.Time      `json:"updated"`
	Total   int            `json:"total"`
	Counts  map[string]int `json:"counts"`
	Blocked int            `json:"blocked"`
}

// Plan is GET /v1/plans/{repo}/{plan}: the plan, its spec.md ("" when it has none) and its tasks
// in NN order.
type Plan struct {
	Info  PlanInfo   `json:"info"`
	Spec  string     `json:"spec"`
	Tasks []TaskCard `json:"tasks"`
}

// PlanFile is GET /v1/plans/{repo}/{plan}/{file}: the text of the plan's spec.md or one task file,
// and the same text split into its "# " title, the `Key: value` header lines under it (Status,
// Blocked by, PR…) and the body after them, so clients show the header as a block of its own.
type PlanFile struct {
	Name   string      `json:"name"`
	Text   string      `json:"text"`
	Title  string      `json:"title"`
	Fields [][2]string `json:"fields"`
	Body   string      `json:"body"`
}

// TendList is GET /v1/tend.
type TendList struct {
	Mode string   `json:"mode"`
	PRs  []TendPR `json:"prs"`
}

// TendPR is what the daemon knows of one watched PR. Status: green, waiting, fixing (a tend
// session is working on it), needs-fix (watch mode: a fix is due), needs-you (tend's needs-you,
// or two tend sessions ended with the same action left), closed, error.
type TendPR struct {
	TendRef
	Action  string    `json:"action"`
	Checks  string    `json:"checks"`
	Status  string    `json:"status"`
	PID     int       `json:"pid,omitempty"`
	Log     string    `json:"log,omitempty"`
	Tries   int       `json:"tries,omitempty"`
	Total   int       `json:"total,omitempty"`
	Error   string    `json:"error,omitempty"`
	Checked time.Time `json:"checked"`
}

// TendRef is one PR to tend: a warden batch's (its card names the PR, its plan item the
// worktree) or a chat session's (a pr create it ran printed the PR; Dir is the session's folder).
type TendRef struct {
	URL     string `json:"url"`
	Batch   string `json:"batch"`
	Item    string `json:"item"`
	Session string `json:"session,omitempty"`
	Dir     string `json:"dir"`
}

// WorkflowDetail is GET /v1/workflows/{name}: the parsed file, its source, newest runs and the
// run in progress.
type WorkflowDetail struct {
	Info    workflow.Info     `json:"info"`
	Source  string            `json:"source"`
	History []workflow.Record `json:"history"`
	Running bool              `json:"running"`
	Live    *workflow.Record  `json:"live,omitempty"`
}

// WorkflowList is GET /v1/workflows.
type WorkflowList struct {
	Workflows []workflow.Info `json:"workflows"`
	Running   []string        `json:"running"`
}

// ShellLine is one line a `!cmd` printed; Err marks a stderr line.
type ShellLine struct {
	Text string `json:"text"`
	Err  bool   `json:"err,omitempty"`
}

// ShellRun is a finished `!cmd` as a session_shell event keeps it: its lines in the order printed
// (the first and last half of ShellMaxLines and ShellMaxBytes; when there was more, Cut is set
// and one "… N lines cut …" line sits between them), the exit code (-1 when it
// never ran or was killed, with Err set) and how long it took.
type ShellRun struct {
	ID     string      `json:"id"`
	Cmd    string      `json:"cmd"`
	Dir    string      `json:"dir,omitempty"`
	Code   int         `json:"code"`
	Err    string      `json:"error,omitempty"`
	TookMS int64       `json:"took_ms"`
	Lines  []ShellLine `json:"lines"`
	Cut    bool        `json:"cut,omitempty"`
	// Running is the answer for a command that went to the background: ID is its job's; the
	// session_shell event with the same ID brings the run when it ends.
	Running bool `json:"running,omitempty"`
	// Bg is a run that finished in the background.
	Bg bool `json:"bg,omitempty"`
}

// Job states.
const (
	JobRunning = "running"
	JobDone    = "done"
	JobFailed  = "failed"
	JobStopped = "stopped"
)

// Job is a command the daemon runs in the background: a `!cmd` sent there (or auto-backgrounded
// past shell.background_after) or a long agent command. GET /v1/jobs lists them without Lines;
// the live topic "jobs" carries each change and "job/<id>" its output.
type Job struct {
	ID      string      `json:"id"`
	Session string      `json:"session,omitempty"`
	Agent   bool        `json:"agent,omitempty"`
	Cmd     string      `json:"cmd"`
	Dir     string      `json:"dir,omitempty"`
	State   string      `json:"state"`
	Code    int         `json:"code"`
	Err     string      `json:"error,omitempty"`
	Started int64       `json:"started"`
	TookMS  int64       `json:"took_ms"`
	Lines   []ShellLine `json:"lines,omitempty"`
	Cut     bool        `json:"cut,omitempty"`
}

// JobOutput is a job's output on its live topic: new lines as they are printed, or (a snapshot)
// all it keeps.
type JobOutput struct {
	Lines []ShellLine `json:"lines"`
}

// ShellMaxLines and ShellMaxBytes cap what a `!cmd` keeps, half from the start, half from the end.
const (
	ShellMaxLines = 500
	ShellMaxBytes = 64 << 10
)

// BtwTurn is one earlier question and answer of a /btw side thread, sent with a follow-up.
type BtwTurn struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// BtwAnswer is a /btw side question and its answer, from the btw.model given a read-only snapshot
// of the session; it never enters the session's transcript or context. Error is set when it failed.
type BtwAnswer struct {
	ID       string   `json:"id"`
	Session  string   `json:"session"`
	Question string   `json:"question"`
	Answer   string   `json:"answer,omitempty"`
	Model    string   `json:"model,omitempty"`
	Error    string   `json:"error,omitempty"`
	CostUSD  *float64 `json:"cost_usd,omitempty"`
}

// Handoff is POST /v1/sessions/{id}/handoff: the Markdown file a subagent wrote from the session
// for another session, agent or harness to continue it, and, when it migrated, the session started
// on Agent and Model with the file as its first message.
type Handoff struct {
	Session  string `json:"session"`
	Path     string `json:"path"`
	Agent    string `json:"agent,omitempty"`
	Model    string `json:"model,omitempty"`
	Migrated string `json:"migrated,omitempty"`
}

// ImportableSession is one session another harness keeps on the machine (GET /v1/migrate/sessions).
type ImportableSession struct {
	Harness string    `json:"harness"`
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Dir     string    `json:"dir,omitempty"`
	Updated time.Time `json:"updated"`
	Resume  string    `json:"resume"`
}

// ImportedSession is POST /v1/migrate/import: the smithy session started from another harness's
// session Source, and the command that resumes the original there.
type ImportedSession struct {
	Session string `json:"session"`
	Harness string `json:"harness"`
	Source  string `json:"source"`
	Resume  string `json:"resume"`
	Dir     string `json:"dir"`
}

// TaskRunReq is the task_run tool's request: a shell command or a workflow name, run in the
// background in cwd (default: the session's folder) for at most timeout seconds; digest says
// what of the output the result message keeps.
type TaskRunReq struct {
	Command  string `json:"command,omitempty"`
	Workflow string `json:"workflow,omitempty"`
	Cwd      string `json:"cwd,omitempty"`
	Timeout  int    `json:"timeout,omitempty"`
	Digest   string `json:"digest,omitempty"`
}

// TaskRunView is a started task: its job id.
type TaskRunView struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

// TaskOutput is a task's full kept output (task_output).
type TaskOutput struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Code   int    `json:"code"`
	Output string `json:"output"`
	Cut    bool   `json:"cut,omitempty"`
}

// BotList is GET /v1/bots: the bots of this machine and what each one is doing. Editable is false for a
// client that may not change them.
type BotList struct {
	Bots     []BotInfo `json:"bots"`
	Dir      string    `json:"dir"`
	Editable bool      `json:"editable"`
	Said     string    `json:"said,omitempty"` // what came of a new bot's channel
}

// BotInfo is one bot. Text is its whole file; Ours says it is the one that comes with smithy. State is
// needs_you, working or idle, or off when the file has the mistake in Error.
type BotInfo struct {
	Name     string              `json:"name"`
	About    string              `json:"about,omitempty"`
	Path     string              `json:"path"`
	Ours     bool                `json:"ours"`
	Text     string              `json:"text"`
	Error    string              `json:"error,omitempty"`
	State    string              `json:"state"`
	Runs     string              `json:"runs,omitempty"` // the agent and model it runs on; "" for the default
	Effort   string              `json:"effort,omitempty"`
	Skills   []string            `json:"skills,omitempty"`
	Face     string              `json:"face,omitempty"` // a face it asks for; else its name gives one
	Merges   string              `json:"merges"`         // auto or manual, what counts now
	Channels []BotChannel        `json:"channels"`
	Waiting  []Decision          `json:"waiting"`
	Sessions []Session           `json:"sessions"` // the newest ones
	Routines []workflow.TaskInfo `json:"routines"`
}

// BotChannel is a chat channel a bot answers in; Error says why it is off.
type BotChannel struct {
	Name  string `json:"name"`
	App   string `json:"app"`
	Error string `json:"error,omitempty"`
}

// BotEdit is PUT /v1/bots/{name}. Was is the text the edit started from, "" for a new bot: a file that
// changed since is not written over. Channel or NewChannel, as in BotReq, also gives it where it answers.
type BotEdit struct {
	Text       string `json:"text"`
	Was        string `json:"was"`
	Channel    string `json:"channel,omitempty"`
	NewChannel string `json:"new_channel,omitempty"`
	App        string `json:"app,omitempty"`
}

// CronList is GET /v1/cron: the scheduled tasks, the template gallery and the tasks
// running now.
type CronList struct {
	Tasks     []workflow.TaskInfo `json:"cron"`
	Templates []workflow.Template `json:"templates"`
	Running   []string            `json:"running"`
}

// RunRequest is POST /v1/run: run something now. Workflow names a workflow or a template (a
// template runs its prompt); Prompt is a one-off prompt, kept as workflow Save when set.
type RunRequest struct {
	Workflow string            `json:"workflow,omitempty"`
	Prompt   string            `json:"prompt,omitempty"`
	Save     string            `json:"save,omitempty"`
	Dir      string            `json:"dir,omitempty"`
	Agent    string            `json:"agent,omitempty"`
	Model    string            `json:"model,omitempty"`
	Effort   string            `json:"effort,omitempty"`
	Inputs   map[string]string `json:"inputs,omitempty"`
	Via      string            `json:"via,omitempty"`
}

// RunStarted is what POST /v1/run started: a workflow run, or a session for a one-off prompt.
type RunStarted struct {
	Workflow string `json:"workflow,omitempty"`
	Session  string `json:"session,omitempty"`
}
