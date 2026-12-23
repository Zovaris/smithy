package main

// Help groups, in the order `smithy help` lists them.
const (
	groupStart    = "Start here"
	groupDaily    = "Daily"
	groupAccounts = "Accounts and secrets"
	groupMaint    = "Maintenance"
	groupSkills   = "Used by the skills"
	groupHidden   = ""
)

var groupOrder = []string{groupStart, groupDaily, groupAccounts, groupMaint, groupSkills}

// helpDoc is what `smithy help <command>` adds around a command's usage text.
type helpDoc struct {
	group    string
	examples []string
	see      []string
}

// harnessSummary is the one-line help of each harness-only command, registered by registerHarness.
var harnessSummary = map[string]string{
	"daemon":   "run the auto loop with a local API (events, decisions)",
	"attach":   "watch a daemon live: events, decisions, reconnect and resume",
	"chat":     "fullscreen chat over a daemon (also bare smithy, which starts the daemon)",
	"stop":     "stop the local background daemon",
	"welcome":  "the first-run walk again: agents, model, API keys, notifications",
	"web":      "print or open the daemon's web UI link",
	"board":    "built-in tracker: add, list, show, set, claim, sync",
	"pair":     "one-time code another machine trades for a device token",
	"push":     "browsers that get this daemon's Web Push notifications: list, revoke",
	"storage":  "what smithy keeps on disk, its clean actions and project worktrees",
	"migrate":  "continue a Claude Code, Codex or OpenCode session in smithy",
	"servers":  "the daemons this machine talks to: list, add, use, discover",
	"remote":   "let your other machines in over Tailscale: on prints a join string",
	"join":     "connect this machine to another one's daemon with its join string or ssh://",
	"bridge":   "what smithy join ssh:// runs on the host: stdio to the local daemon",
	"mcp":      "MCP server (stdio) for driven CLIs: board, memory, ask, secret calls, search",
	"memory":   "memory every agent shares: list, search, add, edit, forget, approve, export, import",
	"workflow": "workflows: flows of steps you run: list, show, add, example, run, history, validate",
	"cron":     "run a workflow or a prompt on time (weekdays at 7:30, a cron line) or on a webhook, GitHub event or file change",
	"run":      "run a workflow, a cron template or a one-off prompt now",
}

var helpDocs = map[string]helpDoc{
	"setup":   {groupStart, []string{"smithy setup status", "smithy setup block add"}, []string{"doctor", "config"}},
	"onboard": {groupStart, []string{"smithy onboard", "smithy onboard --detect"}, []string{"roster", "setup"}},
	"doctor":  {groupStart, []string{"smithy doctor", "smithy doctor --quiet", "smithy doctor --fix"}, []string{"setup", "version"}},
	"version": {groupStart, []string{"smithy version", "smithy version --verbose"}, []string{"doctor"}},
	"status":  {groupStart, []string{"smithy status"}, []string{"tasks", "cards"}},

	"chat":     {groupDaily, []string{"smithy chat", "smithy chat --standalone", "smithy chat http://127.0.0.1:7477"}, []string{"stop", "daemon", "attach"}},
	"stop":     {groupDaily, []string{"smithy stop"}, []string{"chat", "daemon"}},
	"welcome":  {groupStart, []string{"smithy welcome"}, []string{"chat", "doctor"}},
	"tend":     {groupDaily, []string{"smithy tend", "smithy tend watch", "smithy tend off"}, []string{"auto", "daemon", "status"}},
	"daemon":   {groupDaily, []string{"smithy daemon", "smithy daemon --bg", "smithy daemon --once"}, []string{"chat", "stop", "web", "auto"}},
	"attach":   {groupDaily, []string{"smithy attach"}, []string{"daemon", "chat"}},
	"servers":  {groupDaily, []string{"smithy servers", "smithy servers discover", "smithy servers add home http://100.64.0.2:7478 --code ABCD-2345", "smithy servers use home"}, []string{"pair", "chat"}},
	"push":     {groupDaily, []string{"smithy push list", "smithy push revoke laptop"}, []string{"pair", "web"}},
	"pair":     {groupDaily, []string{"smithy pair", "smithy pair --ro", "smithy pair list", "smithy pair revoke laptop"}, []string{"servers", "daemon"}},
	"remote":   {groupDaily, []string{"smithy remote on", "smithy remote status", "smithy remote off"}, []string{"join", "pair"}},
	"join":     {groupDaily, []string{"smithy join smithy://pair/ABCD-2345/0123abcd/box/https://box.tail1234.ts.net", "smithy join https://box.tail1234.ts.net ABCD-2345", "smithy join ssh://me@box"}, []string{"remote", "servers"}},
	"bridge":   {groupHidden, []string{"smithy bridge"}, []string{"join", "pair"}},
	"web":      {groupDaily, []string{"smithy web", "smithy web open"}, []string{"daemon"}},
	"workflow": {groupDaily, []string{"smithy workflow example", "smithy workflow run repo-health", "smithy workflow history repo-health"}, []string{"cron", "run", "guard"}},
	"cron":     {groupDaily, []string{`smithy cron add brief --prompt "Sum up my open PRs" --when "weekdays at 7:30"`, `smithy cron add nightly --workflow repo-health --cron "0 9 * * 1-5"`, "smithy cron enable nightly", "smithy cron list"}, []string{"workflow", "run", "daemon"}},
	"run":      {groupDaily, []string{"smithy run repo-health", `smithy run "Sum up my open PRs"`, `smithy run "Sum up my open PRs" --save pr-sum`, "smithy run briefing"}, []string{"workflow", "cron"}},
	"memory":   {groupDaily, []string{"smithy memory list", `smithy memory add "Use Postgres for new services" --tags "database db"`, "smithy memory approve 12", "smithy memory export"}, []string{"mcp", "board"}},
	"board":    {groupDaily, []string{`smithy board add "Fix login" --priority 1`, "smithy board list --state todo", "smithy board show B-1"}, []string{"auto", "tasks"}},
	"bench":    {groupMaint, []string{"smithy bench list", "smithy bench run --agent claude --skills v0.22.0", "smithy bench run --agent codex --task bug-sum-last"}, []string{"agent", "receipt"}},
	"report":   {groupDaily, []string{"smithy report week"}, []string{"stats", "decisions"}},
	"stats":    {groupDaily, []string{"smithy stats", "smithy stats --server work"}, []string{"auto", "report"}},
	"auto":     {groupDaily, []string{"smithy auto serve", "smithy auto status", "smithy auto poll --source github"}, []string{"config", "stats", "notify"}},
	"tasks":    {groupDaily, []string{"smithy tasks board --all", "smithy tasks next"}, []string{"status"}},
	"wait":     {groupDaily, []string{"smithy wait pr:42", "smithy wait pr:42 run:123 --all"}, []string{"status"}},
	"receipt":  {groupDaily, []string{"smithy receipt run -- go test ./...", `smithy receipt run --claim "tests pass" -- npm test`, "smithy receipt list --md"}, []string{"scan", "verify"}},
	"rules":    {groupDaily, []string{"smithy rules", "smithy rules --ci --hook", "smithy rules --ci --only AGENTS.md:12,AGENTS.md:15"}, []string{"guard", "commit", "pr"}},
	"deps":     {groupHidden, []string{"smithy deps add zod", "smithy deps add --dev --with bun typescript @types/bun"}, []string{"auto", "worktree"}},
	"scan":     {groupDaily, []string{"smithy scan", "smithy scan --base main"}, []string{"receipt"}},
	"search":   {groupDaily, []string{`smithy search "retry policy"`, `smithy search "auth" --adr`}, []string{"adr", "drift"}},

	"auth":   {groupAccounts, []string{"smithy auth set linear < key.txt", "smithy auth list", "smithy auth remove linear"}, []string{"pool", "config"}},
	"pool":   {groupAccounts, []string{"smithy pool add work claude", "smithy pool login work", "smithy pool list"}, []string{"agent", "auth"}},
	"config": {groupAccounts, []string{"smithy config list", "smithy config get auto.sources", "smithy config set session.max 40"}, []string{"setup", "auth"}},
	"notify": {groupAccounts, []string{"smithy notify status", "smithy notify test"}, []string{"auth", "auto"}},

	"storage":   {groupMaint, []string{"smithy storage", "smithy storage clean sessions --days 30", "smithy storage worktrees", "smithy storage worktrees merged"}, []string{"cleanup", "worktree"}},
	"migrate":   {groupDaily, []string{"smithy migrate from", "smithy migrate from <session id>", "smithy migrate from --harness codex --to claude"}, []string{"storage"}},
	"cleanup":   {groupMaint, []string{"smithy cleanup . feat/42-login", "smithy cleanup . feat/42-login ../wt/login --force"}, []string{"worktree"}},
	"uninstall": {groupMaint, []string{"smithy uninstall", "smithy uninstall --yes"}, []string{"cleanup", "skills"}},
	"update":    {groupMaint, []string{"smithy update", "smithy update --check", "smithy update 0.23.0"}, []string{"version", "uninstall"}},
	"skills":    {groupMaint, []string{"smithy skills --list", "smithy skills smelt"}, []string{"setup"}},

	"adr":         {groupSkills, []string{`smithy adr "Use SQLite for the board"`}, []string{"search"}},
	"agent":       {groupSkills, []string{"smithy agent prompt.md", "smithy agent --model sonnet --timeout 30 prompt.md", "smithy agent --backend api --model anthropic/<model> prompt.md"}, []string{"pool", "route"}},
	"batch":       {groupSkills, []string{"smithy batch init ./tasks --repo ."}, []string{"brief", "cards"}},
	"brief":       {groupSkills, []string{"smithy brief skills-v021 v021-01"}, []string{"batch"}},
	"cards":       {groupSkills, []string{"smithy cards set my-batch t1 state=working", "smithy cards beat my-batch t1"}, []string{"status", "batch"}},
	"changed":     {groupSkills, []string{"smithy changed", "smithy changed main --csv"}, []string{"stack"}},
	"comments":    {groupSkills, []string{"smithy comments", "smithy comments --diff main"}, []string{"drift"}},
	"commit":      {groupSkills, []string{"smithy commit style", `smithy commit "fix: handle empty input" main.go`, "smithy commit signatures origin/main..HEAD --require"}, []string{"pr"}},
	"consult":     {groupSkills, []string{`smithy consult "Which cache?" "redis | memory"`}, []string{"decisions", "decide"}},
	"decide":      {groupSkills, []string{"smithy decide rules --base main", `smithy decide impact "Drop the v1 API?"`}, []string{"consult"}},
	"guard":       {groupSkills, []string{`smithy guard check "rm -rf /"`, "smithy guard list"}, []string{"agent", "config"}},
	"decisions":   {groupSkills, []string{"smithy decisions pending", "smithy decisions confirm --all"}, []string{"consult", "report"}},
	"drift":       {groupSkills, []string{"smithy drift", "smithy drift main"}, []string{"comments", "search"}},
	"guard-tests": {groupSkills, []string{"smithy guard-tests apps/cli/internal/x/x_test.go"}, []string{"stack"}},
	"harness":     {groupSkills, []string{"smithy harness"}, []string{"config"}},
	"mcp":         {groupSkills, []string{"smithy mcp", "smithy mcp --readonly"}, []string{"agent", "search", "board"}},
	"names":       {groupSkills, []string{`smithy names branch 42 "Add login"`, "smithy names worktree feat/42-add-login"}, []string{"worktree"}},
	"pr":          {groupSkills, []string{"smithy pr template", `smithy pr create --base main --title "Add login" --body-file body.md`}, []string{"commit", "pr-state"}},
	"pr-state":    {groupSkills, []string{"smithy pr-state 42"}, []string{"pr", "wait"}},
	"proxy":       {groupSkills, []string{"smithy proxy serve --allow api.github.com", "smithy proxy approve 3"}, []string{"auth", "agent"}},
	"roster":      {groupSkills, []string{"smithy roster", "smithy roster model add opencode:deepseek/deepseek-chat --tier cheap --roles build", "smithy roster resolve review --min mid"}, []string{"route", "config"}},
	"route":       {groupSkills, []string{"smithy route --file task.md", `smithy route --text "fix typo in README" --json`}, []string{"agent", "config"}},
	"stack":       {groupSkills, []string{"smithy stack", "smithy stack ../other-repo"}, []string{"changed"}},
	"task-dir":    {groupSkills, []string{"smithy task-dir add-login"}, []string{"tasks"}},
	"verify":      {groupSkills, []string{"smithy verify . feat/42-login 42"}, []string{"receipt", "pr-state"}},
	"wait-turn":   {groupSkills, []string{"smithy wait-turn my-batch t2"}, []string{"cards", "wait"}},
	"worktree":    {groupSkills, []string{"smithy worktree add . feat/42-login main"}, []string{"names", "cleanup"}},

	"guide":      {groupSkills, []string{"smithy guide delegate", "smithy guide settings"}, []string{"spawn", "config"}},
	"spawn":      {groupSkills, []string{"smithy spawn --role build brief.md", "smithy spawn --model opencode:deepseek/deepseek-chat brief.md"}, []string{"await", "roster"}},
	"await":      {groupSkills, []string{"smithy await t-0a1b2c3d4e", "smithy await t-0a1b2c3d4e --timeout 60"}, []string{"spawn", "answer"}},
	"get":        {groupSkills, []string{"smithy get t-0a1b2c3d4e"}, []string{"await"}},
	"cancel":     {groupSkills, []string{"smithy cancel t-0a1b2c3d4e"}, []string{"spawn"}},
	"answer":     {groupSkills, []string{`smithy answer t-0a1b2c3d4e "use sqlite"`}, []string{"await", "ask-parent"}},
	"ask-parent": {groupSkills, []string{`smithy ask-parent "sqlite or postgres?"`}, []string{"answer"}},
	"time":       {groupSkills, []string{"smithy time"}, nil},
	"spawn-run":  {groupHidden, []string{"smithy spawn-run t-0a1b2c3d4e"}, []string{"spawn"}},

	"engine-probe": {groupHidden, []string{"smithy engine-probe"}, nil},
}
