// Package agents runs headless coding agents (smithy agent, smithy consult), routes tasks to a
// model tier (smithy route), finds installed skills (smithy skills) and sets up the agent
// instructions block (smithy setup).
package agents

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/catalog"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/sandbox"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/skills"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/limits"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/pool"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/roles"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/roster"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

const agentUsage = `Harness-agnostic agent runner: runs one headless coding agent on a prompt file.
  smithy agent [--bg] [--cwd <dir>] [--log <file>] [--model <m>] [--effort low|medium] [--timeout <min>]
               [--readonly] [--profile auto] [--backend cli|api] [--role <role>] [--resume <session>] <prompt-file>
--role <role> runs on the roster (smithy roster): its first model with the role at the minimum tier
(--model cheap|mid|strong, default cheap) or above, then that model's fallbacks on a usage limit,
quota or auth error; the pick and each try are logged. With a roster, --model <tier> alone means
role build, and --model takes a roster id too (as smithy route prints it). Without one, only --role main|btw runs: roles.<role> (docs/roster.md).
--resume <session> continues a session of the harness itself (its id is in <log>.session after a
run with --log): the prompt is only the new message. Exit 76: it could not, and nothing ran.
Agent CLI: $AGENT_CLI picks one by name; else the first installed of the list below.
  AGENT_CMD   any shell command; gets the prompt on stdin and in $AGENT_PROMPT_FILE, the model
              in $AGENT_MODEL, and $AGENT_READONLY=1 for read-only runs
  claude      claude -p --permission-mode ${AGENT_PERMISSION_MODE:-auto}   (plan when read-only);
              JSON output unless $AGENT_ARGS picks a format: the log keeps the plain answer
              and the reported usage goes to <log>.usage.json and a usage event
  codex       codex exec --sandbox workspace-write, the repo's git dir writable and network on
              (so workers can commit, push and open PRs); read-only sandbox when read-only
  opencode    opencode run --standalone --auto (plan agent when read-only); -m provider/model
  agy         agy --mode auto --dangerously-skip-permissions -p (Antigravity; --mode plan when read-only)
  copilot     copilot --allow-all-tools --no-ask-user -p (GitHub Copilot CLI; --plan when read-only)
  grok        grok --always-approve -p (xAI Grok Build; no auto-approve when read-only)
  cursor      cursor-agent -p --force (Cursor CLI)
  pi          pi -p (--tools read when read-only)
  dsh         dsh headless --approval-policy never (DeepSeek Harness; model via a profile patch)
  qwen        qwen -p with auto-approve (Qwen Code; no auto-approve when read-only)
  freehand    freehand -p (Microsoft FreeHand; no sandbox or approvals, so no read-only runs)
AGENT_PROTOCOL=pty runs the CLI's interactive command in a terminal: the prompt is typed in, and
  status hooks (working, waiting, done) post to $SMITHY_HOOK_URL with $SMITHY_HOOK_TOKEN when the
  daemon set them.
AGENT_PROTOCOL=acp drives the CLI over the Agent Client Protocol instead: agy acp, copilot --acp,
  grok agent stdio, opencode acp, qwen --acp, freehand acp, or an AGENT_CMD that speaks ACP. The prompt goes over the protocol; the answer goes
  to the log; finished tool calls and permission answers become events (tool, permission); usage
  goes to <log>.usage.json and a usage event. smithy allows each permission request, and rejects
  it on a read-only run with an entry in the decisions log.
--backend api: smithy's own loop calls the provider with your key instead of a CLI;
  --model is <provider>/<model> (anthropic, openai, gemini, openrouter, deepseek, ollama), and
  AGENT_CLI or auto.agent api:<provider>/<model> picks it too. The key comes from smithy auth set
  <provider> only (never an env var or argv; ollama needs none). Text goes to the log; tool calls,
  permission answers and usage with cost become the same events as above; 429 and 5xx are retried.
Setting agent.permissions bypass (the Docker image's default): every CLI runs without its permission
  checks, claude with --permission-mode bypassPermissions and codex with
  --dangerously-bypass-approvals-and-sandbox, and the --profile auto rules below do not apply.
  Read-only runs and auto.sandbox native keep theirs.
--profile auto (smithy auto serve's orchestrator): claude runs with
  permission mode dontAsk and an allowed-tools list limited to Read, Edit, Write, Glob, Grep and Bash for
  git, gh, go/npm test and smithy; codex keeps --sandbox workspace-write with approval_policy never;
  opencode gets the same allow-list as OPENCODE_PERMISSION rules (also with --readonly: no edits,
  secret reads denied); the other CLIs keep their own headless mode above. Only claude and opencode
  can deny reads of ~/.smithy/auth.json and the other secrets: codex, agy, copilot, grok, pi, cursor and dsh
  can read them.
Effort: --effort, else $AGENT_EFFORT, else the agent.effort setting (default medium). Anything
above medium is capped at medium. Passed as --effort (claude) or -c model_reasoning_effort
(codex), and as $AGENT_EFFORT to every CLI; the others keep their own default and say so.
Timeout: --timeout, else the agent.timeout setting (minutes, default 90; 0 = none). When it
passes, the agent's whole process group is killed (Unix; on Windows only the agent process), "timed out after Nm" goes to the log and
smithy agent exits 124; --bg runs are watched by a detached smithy that does the same.
Pool (smithy pool, off until an account is added): a run of a pooled harness (AGENT_CLI=pool: any)
uses the least recently used account that is not limited, through its harness's config-dir env var
(AGENT_CLI=pool: harnesses in pool.order first, falling back down it, logged as pool_fallback);
a usage-limit result marks it limited; a read-only or untouched run reruns once on the next one,
any other exits 75 with its warden card blocked (relaunch in the same worktree).
Extra flags for the chosen CLI: $AGENT_ARGS. Workers get WARDEN_HARNESS set to the CLI and the
parent harness's variables removed, so their own scripts detect the right harness.
--bg prints ` + "`<pid> <log>`" + ` and returns at once; otherwise prints the agent's output when it ends
and exits with its code (output goes through a file, so a server the CLI leaves running can't
keep the caller waiting).`

// KnownCLIs is the one table of agent CLIs; CLIs, EffortFlags, ACPCLIs and the rest derive from it.
var KnownCLIs = catalog.Known

// CLIs is the order in which installed agent CLIs are picked when AGENT_CLI and AGENT_CMD are unset.
var CLIs = catalog.Names(nil)

// ParentVars are the harness variables removed from a worker's environment.
var ParentVars = []string{"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CODEX_THREAD_ID", "OPENCODE", "OPENCODE_SESSION_ID", "GEMINI_CLI", "PI_CODING_AGENT", "DSH_SESSION_ID", "AI_AGENT"}

// ErrNoCLI means no agent CLI is installed and AGENT_CMD is unset.
var ErrNoCLI = errors.New("no agent CLI found: install claude, codex, opencode, agy, copilot, grok, cursor (agent), pi or dsh, or set AGENT_CMD")

// Options are the flags of one agent run.
type Options struct {
	Bg         bool
	Cwd        string
	Log        string
	Model      string
	Effort     string
	ReadOnly   bool
	PromptFile string
	Timeout    time.Duration
	Profile    string
	Backend    string   // "api": smithy's own loop on the user's key (apiloop) instead of an agent CLI
	SmithyBins []string // absolute paths of the smithy binary and launcher, allowed under --profile auto
	AddDirs    []string // directories outside the working dir the agent may use (--add-dir), set under --profile auto
	// Sandbox is auto.sandbox for this run (off, native); SandboxSettings the claude
	// --settings JSON under native.
	Sandbox, SandboxSettings string
	PoolEnv                  []string   // the pool account's config-dir variable (smithy pool), added to the worker's env
	Account                  string     // the pool account this run uses
	poolSkip                 []string   // accounts already tried (limited) in this run
	poolStart                string     // the worktree's HEAD before the first attempt ("" when not a git repo)
	Bypass                   bool       // agent.permissions bypass: no permission checks by the harness (bypass())
	Resume                   string     // the harness session to continue; the prompt is then only the new message
	Inject                   *Injection // the run's injection kit (Inject), added before $AGENT_ARGS
	Role                     string     // the model role (roles.Names) whose chain the run follows (RunRole)
	asked                    string     // --model as given, a tier or roster id: a --bg run's supervisor resolves it again
	Title                    string
	Provider                 string
	fail                     *string
}

// ProfileEnv carries --profile to every smithy agent an agent starts, so workers under an
// unattended orchestrator get the same allow-list.
const ProfileEnv = "SMITHY_AGENT_PROFILE"

// ChatEnv marks the agent that answers in a chat thread: only its own MCP server gets the tool model, not
// one of an agent it starts.
const ChatEnv = "SMITHY_CHAT"

// BotSkillsEnv is the skills of the bot that answers, comma-separated: linked in besides kit.skills.
const BotSkillsEnv = "SMITHY_BOT_SKILLS"

// AppsEnv marks a session that may use one of the user's connected apps: it gets their MCP server.
const AppsEnv = "SMITHY_APPS"

// WorkerEnv names a warden worker's item (<batch>/<item>); commands only the orchestrator or the
// user may run (smithy auto report) refuse when it is set.
const WorkerEnv = "SMITHY_WARDEN_ITEM"

// checkTools run a repo's tests, linters and builds. All of them run code of the repo, which the
// worker writes, so one more test runner gives it nothing go test did not.
var checkTools = []string{"go test", "go vet", "go build", "gofmt -l", "go fmt",
	"node --test", "npm test", "npm run", "pnpm test", "pnpm run", "yarn test", "yarn run", "bun test", "bun run",
	"cargo test", "cargo check", "cargo clippy", "cargo build", "cargo fmt",
	"pytest", "python -m pytest", "python3 -m pytest", "uv run pytest", "poetry run pytest", "ruff check", "mypy",
	"make test", "make lint", "make check", "make build"}

// installTools install what a lockfile names, which a new worktree lacks. No arguments: a flag could
// name another registry or package.
var installTools = []string{"npm ci", "pnpm install --frozen-lockfile", "yarn install --frozen-lockfile", "yarn install --immutable",
	"bun install --frozen-lockfile", "go mod download", "cargo fetch --locked", "uv sync --locked", "uv sync", "poetry install"}

// ShowEnv names the folder in which the agent that shows a pull request writes its scripts and files.
const ShowEnv = "SMITHY_SHOW_DIR"

// AutoTools are the only tools a claude session under --profile auto may use; everything else
// is denied (permission mode dontAsk), so an unattended run never asks. agent.permissions bypass runs without them.
// smithy itself is allowed only by the absolute paths in Options.SmithyBins.
func AutoTools(smithy []string) []string {
	t := []string{"Read", "Edit", "Write", "Glob", "Grep", "Skill"}
	for _, g := range []string{"status", "diff", "add", "commit", "checkout", "switch", "branch", "log", "merge", "rev-parse", "show"} {
		t = append(t, "Bash(git "+g+" *)", "Bash(git "+g+")")
	}
	t = append(t, "Bash(git fetch)", "Bash(git fetch origin)", "Bash(git fetch origin *)", "Bash(git fetch --prune)", "Bash(git fetch --prune origin)",
		"Bash(git push origin *)", "Bash(git push -u origin *)", "Bash(git worktree list)", "Bash(git worktree list *)")
	for _, g := range []string{"pr create", "pr view", "pr checks", "pr list", "pr comment", "pr diff", "issue view", "issue comment", "run view", "run list"} {
		t = append(t, "Bash(gh "+g+" *)")
	}
	for _, c := range []string{"ls", "pwd", "cat", "head", "tail", "wc", "grep", "rg", "find", "which", "echo", "cd", "sort", "uniq", "diff", "test", "true", "sed -n", "basename", "dirname", "realpath", "date", "jq"} {
		t = append(t, "Bash("+c+")", "Bash("+c+" *)")
	}
	t = append(t, "mcp__smithy")
	for _, c := range checkTools {
		t = append(t, "Bash("+c+")", "Bash("+c+" *)")
	}
	for _, c := range installTools {
		t = append(t, "Bash("+c+")")
	}
	for _, b := range smithy {
		if filepath.IsAbs(b) {
			t = append(t, "Bash("+b+" *)", "Bash('"+b+"' *)", "Bash(\""+b+"\" *)")
		}
	}
	// a check the worker wrote in its scratch folder, a browser one for example: node --test runs its code too
	t = append(t, "Bash(node .smelt/*)", "Bash(node /*/.smelt/*)")
	// the scripts an agent writes to show what was built (work/auto/show.go)
	if d := os.Getenv(ShowEnv); filepath.IsAbs(d) {
		t = append(t, "Bash(node "+d+"/work/*)")
	}
	// the scripts of the skills installed next to smithy's own
	for _, r := range skillRoots(smithy) {
		t = append(t, "Bash(node "+r+"/*/scripts/*)")
	}
	return t
}

// SecretDenied keeps a claude session away from the secrets on disk (smithy's auth.json with
// source and bot tokens, pool accounts, ssh, gh, aws, netrc), through Read and shell readers.
// --profile auto and every --readonly claude run carry it.
func SecretDenied() []string {
	// shell readers must not reach the secrets the Read rules protect; pool accounts hold other accounts' logins
	d := []string{"Bash(*auth.json*)", "Bash(*.ssh*)", "Bash(*.config/gh*)", "Bash(*.aws*)", "Bash(*.netrc*)", "Bash(*.git-credentials*)",
		"Bash(*.smithy/accounts*)", "Bash(*daemon.token*)", "Bash(*auth.key*)",
		// glob and variable forms the literal rules miss (cat ~/.s*/id_*, $HOME/...); a best effort:
		// only the native sandbox fully keeps secrets out of reach
		"Bash(*~/.*)", "Bash(*$HOME*)", "Bash(*${HOME}*)", "Bash(*.smithy/auth*)", "Bash(*.s*/id_*)", "Bash(*.[*)",
		"Bash(*id_rsa*)", "Bash(*id_ed25519*)", "Bash(*id_ecdsa*)"}
	for _, f := range []string{"~/.smithy/auth.json", "~/.smithy/auth.key", "~/.smithy/daemon.token", "~/.smithy/accounts/**", "~/.ssh/**", "~/.config/gh/**", "~/.aws/**", "~/.netrc", "~/.git-credentials"} {
		d = append(d, "Read("+f+")")
	}
	return d
}

// AutoDenied always wins over AutoTools (Claude Code checks deny rules first): config and
// credential commands, network fetchers, secrets on disk and files that run code later.
func AutoDenied(smithy []string) []string {
	d := []string{"Bash(git -c *)", "Bash(git config *)", "Bash(gh api *)", "Bash(gh auth *)", "Bash(gh gist *)", "Bash(gh alias *)",
		"Bash(gh extension *)", "Bash(smithy auth *)", "Bash(smithy config set *)", "Bash(curl *)", "Bash(wget *)",
		// remote-exec and URL options of fetch/push, and file output of any git command
		"Bash(git * --upload-pack*)", "Bash(git * --receive-pack*)", "Bash(git * --exec*)", "Bash(git * --repo*)", "Bash(git * --output*)",
		"Bash(git remote add *)", "Bash(git remote set-url *)", "Bash(git remote rename *)",
		"Bash(git push * http*)", "Bash(git push * git@*)", "Bash(git push * ssh*)", "Bash(git push * file*)", "Bash(git checkout * -- /*)",
		// every shell redirect and tee: workers write files with Edit/Write, never through the shell
		"Bash(*>*)", "Bash(* | tee *)", "Bash(*|tee *)",
		"Bash(find * -exec*)", "Bash(find * -delete*)", "Bash(sed -n *w *)", "Bash(smithy pool *)"}
	for _, b := range smithy {
		if filepath.IsAbs(b) {
			d = append(d, "Bash("+b+" auth *)", "Bash("+b+" config set *)", "Bash("+b+" pool *)")
		}
	}
	// approvals and answers come only from the user's channels, never from a worker
	for _, b := range append([]string{"smithy"}, smithy...) {
		if b != "smithy" && !filepath.IsAbs(b) {
			continue
		}
		d = append(d, "Bash("+b+" proxy approve *)", "Bash("+b+" proxy deny *)", "Bash("+b+" rules *--yes*)")
		// memory writes from the shell would skip the user's approval of user memories (MCP only)
		for _, c := range []string{"add", "edit", "forget", "approve", "reject", "pin", "unpin", "import", "import-claude"} {
			d = append(d, "Bash("+b+" memory "+c+" *)", "Bash("+b+" memory "+c+")")
		}
		for _, c := range []string{"chat", "attach", "web", "stats", "tui"} {
			d = append(d, "Bash("+b+" "+c+")", "Bash("+b+" "+c+" *)")
		}
	}
	d = append(d, SecretDenied()...)
	for _, f := range []string{"~/.smithy/auth.json", "~/.smithy/auth.key", "~/.smithy/config.json", "~/.smithy/accounts/**", "~/.smithy/auto/*.json", "~/.smithy/pool.json", "~/.smithy/pool-state.json", "~/.ssh/**", "~/.config/**", "~/.aws/**", "~/.gitconfig", "~/.netrc",
		"~/.bashrc", "~/.bash_profile", "~/.profile", "~/.zshrc", "~/.zprofile", "~/.zshenv", "~/.claude/**",
		"**/.git/hooks/**", "**/.git/config", "**/.claude/settings*.json", "**/.smithy/config.json", "~/.smithy/warden/**/*.json"} {
		d = append(d, "Edit("+f+")") // Edit rules cover every file-editing tool, Write included
	}
	// warden cards change only through smithy's own commands, never the worker's edit tools
	if h := layout.WardenHome(); filepath.IsAbs(h) {
		d = append(d, "Edit(/"+filepath.ToSlash(h)+"/**/*.json)")
	}
	return append(d, poolDenied()...)
}

// Kind is the CLI kind of an agent name or path: its base name, with agent meaning cursor.
func Kind(cli string) string { return catalog.Kind(cli) }

// DefaultTimeout is the agent.timeout setting when unset, in minutes.
const DefaultTimeout = "90"

// ParseTimeout reads a timeout in minutes (fractions allowed); 0 → none. Anything else that is
// not a finite positive number warns and falls back to DefaultTimeout, so a typo keeps the cap.
func ParseTimeout(min string) time.Duration {
	f, err := strconv.ParseFloat(strings.TrimSpace(min), 64)
	if err == nil && f == 0 {
		return 0
	}
	if err != nil || f < 0 || math.IsInf(f, 0) || math.IsNaN(f) {
		fmt.Fprintf(os.Stderr, "smithy agent: timeout %q is not a number of minutes; using %sm\n", min, DefaultTimeout)
		f, _ = strconv.ParseFloat(DefaultTimeout, 64)
	}
	return time.Duration(f * float64(time.Minute))
}

func minutes(d time.Duration) string { return strconv.FormatFloat(d.Minutes(), 'g', -1, 64) }

func supervisor(o Options, log string) (*exec.Cmd, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	a := []string{"agent", "--timeout", minutes(o.Timeout), "--cwd", o.Cwd, "--log", log, "--effort", o.Effort}
	if m := cmp.Or(o.asked, o.Model); m != "" {
		a = append(a, "--model", m)
	}
	if o.ReadOnly {
		a = append(a, "--readonly")
	}
	if o.Profile != "" {
		a = append(a, "--profile", o.Profile)
	}
	if o.Role != "" {
		a = append(a, "--role", o.Role)
	}
	if o.Backend != "" {
		a = append(a, "--backend", o.Backend)
	}
	if o.Resume != "" {
		a = append(a, "--resume", o.Resume)
	}
	cmd := exec.Command(exe, append(a, o.PromptFile)...)
	cmd.Dir, cmd.Env = o.Cwd, Scrub(os.Environ())
	return cmd, nil
}

// Scrub drops the env vars that hold the Linear and Composio keys and the chat bots' tokens (LINEAR_API_KEY,
// TELEGRAM_API_KEY…, and the ones <service>.key_env names) so a child process, which may read
// injected issue text, cannot read them. Named bots' tokens are only in the key store.
func Scrub(base []string) []string {
	drop := map[string]bool{}
	for _, svc := range []string{"linear", "telegram", "slack", "slack_app", "discord", "composio"} {
		env := strings.ToUpper(svc) + "_API_KEY"
		drop[env], drop[config.Get(svc+".key_env", env)] = true, true
	}
	var env []string
	for _, kv := range base {
		if k, _, _ := strings.Cut(kv, "="); !drop[k] {
			env = append(env, kv)
		}
	}
	return env
}

// Spec is what to execute for one run: the argv, whether stdin is the prompt file (else the null
// device) and the harness name the worker sees in WARDEN_HARNESS.
type Spec struct {
	Argv        []string
	PromptStdin bool
	Harness     string
	ACP         bool
	PTY         bool
	Model       string // an ACP run's model, set over the protocol after session/new
}

// Efforts are the reasoning efforts smithy passes on, lowest first; MaxEffort is the cap.
var Efforts = []string{"low", "medium"}

// MaxEffort is the highest effort smithy ever asks an agent for.
const MaxEffort = "medium"

// ClampEffort normalizes an effort: "" → MaxEffort, low and medium as they are, anything else
// (high, xhigh, max, unknown) → MaxEffort. capped reports whether a higher value was lowered.
func ClampEffort(e string) (effort string, capped bool) {
	e = strings.ToLower(strings.TrimSpace(e))
	switch e {
	case "":
		return MaxEffort, false
	case "minimal", "low":
		return "low", false
	case "medium":
		return "medium", false
	}
	return MaxEffort, true
}

// EffortRules are the effort rules clients show: the CLIs that take an effort flag, the levels a
// session may set, and the cap smithy lowers anything higher to.
type EffortRules struct {
	Agents []string `json:"agents"`
	Levels []string `json:"levels"`
	Max    string   `json:"max"`
}

// Effort is the one set of effort rules, from KnownCLIs and Efforts.
func Effort() EffortRules {
	return EffortRules{Agents: catalog.Names(func(a catalog.Agent) bool { return a.Effort }), Levels: slices.Clone(Efforts), Max: MaxEffort}
}

// DefaultEffort is the effort from $AGENT_EFFORT, else the agent.effort setting, clamped.
func DefaultEffort() string {
	e := os.Getenv("AGENT_EFFORT")
	if e == "" {
		e = config.Get("agent.effort", MaxEffort)
	}
	e, _ = ClampEffort(e)
	return e
}

// EffortFlags are the CLIs that take an effort flag; the rest only get $AGENT_EFFORT.
var EffortFlags = func() map[string]bool {
	m := map[string]bool{}
	for _, a := range KnownCLIs {
		if a.Effort {
			m[a.Name] = true
		}
	}
	return m
}()

// Bin is the executable name of an agent CLI.
func Bin(cli string) string {
	if a, ok := catalog.Lookup(cli); ok {
		return a.Bin
	}
	return cli
}

func installed(bin string) bool {
	_, err := exec.LookPath(bin)
	return err == nil
}

// ResolveCLI picks the CLI from AGENT_CLI, AGENT_CMD ("custom") or the first installed one.
func ResolveCLI(getenv func(string) string, have func(string) bool) string {
	cli := getenv("AGENT_CLI")
	if cli == "" && getenv("AGENT_CMD") == "" {
		for _, c := range CLIs {
			if have(Bin(c)) {
				cli = c
				break
			}
		}
	}
	if getenv("AGENT_CMD") != "" {
		cli = "custom"
	}
	return cli
}

// Build returns the command for cli. prompt is the prompt text (for CLIs that take it as an
// argument), extra the split $AGENT_ARGS and gitDir the repo's common git dir (codex only).
func Build(cli string, o Options, prompt string, extra []string, gitDir string, getenv func(string) string) (Spec, error) {
	var a []string
	o.Model = ResolveTier(cli, o.Model)
	opt := func(flag string) {
		if o.Model != "" {
			a = append(a, flag, o.Model)
		}
	}
	stdin := false
	path := cli
	var kit []string
	if o.Inject != nil {
		kit = o.Inject.Args
	}
	cli = Kind(cli)
	resume := resumeArgs(cli, o.Resume)
	switch p := getenv("AGENT_PROTOCOL"); p {
	case "", "cli":
	case "acp":
		return buildACP(cli, o, path, extra, getenv)
	case "pty":
		return buildPTY(cli, o, path, extra, getenv)
	default:
		return Spec{}, fmt.Errorf("smithy agent: AGENT_PROTOCOL=%s: want cli, acp or pty", p)
	}
	switch cli {
	case "custom":
		h := getenv("WARDEN_HARNESS")
		if h == "" {
			h = "unknown"
		}
		return Spec{Argv: []string{"bash", "-c", getenv("AGENT_CMD")}, PromptStdin: true, Harness: h}, nil
	case "claude":
		perm := getenv("AGENT_PERMISSION_MODE")
		if perm == "" {
			perm = "auto"
		}
		if o.Profile == "auto" {
			perm = "dontAsk"
		}
		if o.bypass() {
			perm = "bypassPermissions"
		}
		if o.ReadOnly {
			perm = "plan"
		}
		a = []string{"claude", "-p"}
		if !hasArg(extra, "--output-format") {
			a = append(a, "--output-format", "json")
		}
		a = append(a, "--permission-mode", perm)
		kit, kitPrompt := takeArg(kit, "--append-system-prompt")
		if e, p := takeArg(extra, "--append-system-prompt"); p != "" {
			extra, kitPrompt = e, strings.TrimSpace(p+"\n\n"+kitPrompt)
		}
		kit, kitSettings := takeArg(kit, "--settings")
		if o.Profile == "auto" && !o.ReadOnly {
			note := BypassNote
			if !o.bypass() {
				note = AutoNote
				a = append(append(a, "--allowedTools"), AutoTools(o.SmithyBins)...)
				a = append(append(a, "--disallowedTools"), AutoDenied(o.SmithyBins)...)
			}
			if kitPrompt != "" {
				note += "\n\n" + kitPrompt
				kitPrompt = ""
			}
			a = append(a, "--append-system-prompt", note)
			for _, d := range o.AddDirs {
				a = append(a, "--add-dir", d)
			}
		}
		if o.ReadOnly {
			a = append(append(a, "--disallowedTools"), SecretDenied()...)
		}
		if kitPrompt != "" {
			a = append(a, "--append-system-prompt", kitPrompt)
		}
		if o.Sandbox == "native" {
			if kitSettings != "" {
				a = append(a, "--settings", mergeSettings(kitSettings, o.SandboxSettings))
			} else {
				a = append(a, "--settings", o.SandboxSettings)
			}
		} else if kitSettings != "" {
			a = append(a, "--settings", kitSettings)
		}
		opt("--model")
		if o.Effort != "" {
			a = append(a, "--effort", o.Effort)
		}
		a = append(append(append(a, resume...), kit...), extra...)
		return Spec{Argv: withPath(a, path), PromptStdin: true, Harness: "claude-cli"}, nil
	case "codex":
		a = []string{"codex", "exec"}
		if o.ReadOnly {
			a = append(a, "--sandbox", "read-only")
		} else if o.bypass() {
			a = append(a, "--dangerously-bypass-approvals-and-sandbox")
		} else {
			a = append(a, "--sandbox", "workspace-write", "-c", "sandbox_workspace_write.network_access="+strconv.FormatBool(o.Sandbox != "native"))
			if gitDir != "" {
				a = append(a, "--add-dir", gitDir)
			}
			if o.Profile == "auto" {
				a = append(a, "-c", "approval_policy=never")
			}
		}
		opt("-m")
		if o.Effort != "" {
			a = append(a, "-c", "model_reasoning_effort="+o.Effort)
		}
		// codex's documented model_context_window sets the window it compacts against.
		if window, level := config.CapWindow(limits.Context("codex", o.Model), "codex", o.Model); level != "" {
			a = append(a, "-c", "model_context_window="+strconv.FormatInt(window, 10))
		}
		a = append(append(append(append(a, kit...), extra...), resume...), "-")
		stdin = true
	case "opencode":
		a = []string{"opencode", "run", "--standalone", "--archived"}
		if o.ReadOnly {
			a = append(a, "--agent", "plan")
		} else {
			a = append(a, "--auto")
		}
		a = append(a, resume...)
		opt("-m")
		a = append(append(append(a, kit...), extra...), prompt)
	case "agy":
		a = []string{"agy", "--mode", "plan"}
		if !o.ReadOnly {
			a = []string{"agy", "--mode", "auto", "--dangerously-skip-permissions"}
			if getenv("AGENT_AGY_MODE") == "default" {
				a = []string{"agy", "--dangerously-skip-permissions"}
			}
		}
		opt("--model")
		a = append(append(append(a, kit...), extra...), "-p", prompt)
	case "copilot":
		a = []string{"copilot", "--allow-all-tools", "--no-ask-user"}
		if o.ReadOnly {
			a = []string{"copilot", "--plan", "--no-ask-user"}
		}
		opt("--model")
		a = append(append(append(a, kit...), extra...), "-p", prompt)
	case "grok":
		a = []string{"grok"}
		if !o.ReadOnly {
			a = append(a, "--always-approve")
		}
		opt("-m")
		a = append(append(append(a, kit...), extra...), "-p", prompt)
	case "cursor":
		a = []string{"cursor-agent", "-p", "--force"}
		opt("--model")
		a = append(append(append(a, kit...), extra...), prompt)
	case "pi":
		a = []string{"pi", "-p"}
		if o.ReadOnly {
			a = append(a, "--tools", "read")
		}
		opt("--model")
		a = append(append(append(a, kit...), extra...), prompt)
	case "dsh":
		a = []string{"dsh", "headless"}
		if o.Model != "" {
			patch, err := dshModelPatch(o.Model)
			if err != nil {
				return Spec{}, err
			}
			a = append(a, "--patch", patch)
		}
		a = append(a, "--approval-policy", "never")
		if o.ReadOnly {
			a = append(a, "--permission-mode", "read-only")
		}
		a = append(append(append(a, kit...), extra...), "-")
		stdin = true
	default:
		c, ok := catalog.Lookup(cli)
		if !ok || len(c.Headless) < 2 {
			return Spec{}, ErrNoCLI
		}
		if o.ReadOnly && cli == "freehand" {
			return Spec{}, errors.New("smithy agent: freehand has no read-only mode (no sandbox, no approvals)")
		}
		for _, x := range c.Headless[:len(c.Headless)-1] {
			if x != "--yolo" || !o.ReadOnly {
				a = append(a, x)
			}
		}
		opt("--model")
		a = append(append(append(a, kit...), extra...), c.Headless[len(c.Headless)-1], prompt)
	}
	return Spec{Argv: withPath(a, path), PromptStdin: stdin, Harness: cli}, nil
}

func buildPTY(cli string, o Options, path string, extra []string, getenv func(string) string) (Spec, error) {
	if cli == "custom" {
		h := getenv("WARDEN_HARNESS")
		if h == "" {
			h = "unknown"
		}
		return Spec{Argv: []string{"bash", "-c", getenv("AGENT_CMD")}, Harness: h, PTY: true}, nil
	}
	if _, ok := catalog.Lookup(cli); !ok {
		return Spec{}, ErrNoCLI
	}
	a := []string{Bin(cli)}
	if o.Model != "" {
		a = append(a, "--model", o.Model)
	}
	a = append(a, extra...)
	return Spec{Argv: withPath(a, path), Harness: cli, PTY: true}, nil
}

var dshModel = regexp.MustCompile(`^[A-Za-z0-9._:@-]+(/[A-Za-z0-9._:@-]+)*$`)

// dshModelPatch writes the dsh patch layer that sets the agent's default model ([provider/]model,
// provider deepseek-official when none is named), since dsh headless has no model flag, and
// returns its path.
func dshModelPatch(model string) (string, error) {
	if !dshModel.MatchString(model) {
		return "", fmt.Errorf("smithy agent: dsh model %q: want [provider/]model", model)
	}
	provider, id, ok := strings.Cut(model, "/")
	if !ok {
		provider, id = "deepseek-official", model
	}
	body := "- id: agent-default-model\n  config:\n    provider: " + provider + "\n    model: " + id + "\n"
	sum := sha256.Sum256([]byte(body))
	f := filepath.Join(os.TempDir(), "smithy-dsh-model-"+hex.EncodeToString(sum[:6])+".yml")
	if b, err := os.ReadFile(f); err == nil && string(b) == body {
		return f, nil
	}
	tmp, err := os.CreateTemp(os.TempDir(), "smithy-dsh-model-*.tmp")
	if err != nil {
		return "", err
	}
	_, err = tmp.WriteString(body)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), f)
	}
	if err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return f, nil
}

// ACPCLIs are the CLIs smithy can drive over the Agent Client Protocol, with their ACP command.
var ACPCLIs = func() map[string][]string {
	m := map[string][]string{}
	for _, a := range KnownCLIs {
		if a.ACP != nil {
			m[a.Name] = a.ACP
		}
	}
	return m
}()

func buildACP(cli string, o Options, path string, extra []string, getenv func(string) string) (Spec, error) {
	if cli == "custom" {
		h := getenv("WARDEN_HARNESS")
		if h == "" {
			h = "unknown"
		}
		return Spec{Argv: []string{"bash", "-c", getenv("AGENT_CMD")}, Harness: h, ACP: true}, nil
	}
	base, ok := ACPCLIs[cli]
	if !ok {
		return Spec{}, fmt.Errorf("smithy agent: %s does not speak ACP (AGENT_PROTOCOL=acp drives agy, copilot, grok, opencode, qwen, freehand or an AGENT_CMD that does)", cli)
	}
	a := slices.Clone(base)
	a = append(a, extra...)
	return Spec{Argv: withPath(a, path), Harness: cli, ACP: true, Model: o.Model}, nil
}

func hasArg(a []string, flag string) bool {
	for _, x := range a {
		if x == flag || strings.HasPrefix(x, flag+"=") {
			return true
		}
	}
	return false
}

// jsonResult reports whether argv is a claude run smithy switched to --output-format json, whose
// result line Finish turns back into text and a usage sidecar.
func jsonResult(argv []string) bool {
	for i := 0; i+1 < len(argv); i++ {
		if argv[i] == "--output-format" && argv[i+1] == "json" {
			return Kind(argv[0]) == "claude"
		}
	}
	return false
}

// finish rewrites a claude json log to text and records its usage: the sidecar next to a named
// log and a "usage" event (batch and item from a <warden home>/<batch>/<item>.log path).
func finish(log string, named bool, base events.Event) {
	u, ok := usage.Finish(log)
	if !named {
		os.Remove(usage.Sidecar(log))
	}
	if !ok {
		return
	}
	e := base
	e.Kind, e.Usage = "usage", &u
	if named {
		e.Detail = filepath.Base(log)
		if dir := filepath.Dir(log); sandbox.RealPath(filepath.Dir(dir)) == sandbox.RealPath(layout.WardenHome()) {
			e.Batch, e.Item = filepath.Base(dir), strings.TrimSuffix(filepath.Base(log), ".log")
		}
	}
	_ = events.Append(e)
}

// withPath runs an absolute or relative CLI path in place of the bare name.
func withPath(a []string, path string) []string {
	if strings.ContainsRune(path, os.PathSeparator) || strings.ContainsRune(path, '/') {
		a[0] = path
	}
	return a
}

// Env is the worker's environment: base without the parent harness's variables, with
// WARDEN_HARNESS and the AGENT_* run variables set.
func Env(base []string, s Spec, o Options) []string {
	drop := map[string]bool{roles.ProviderEnv: true, ProfileEnv: true, sandbox.SandboxRoleEnv: true, WorkerEnv: true, ChatEnv: true, BotSkillsEnv: true, AppsEnv: true, "WARDEN_HARNESS": true, "AGENT_PROMPT_FILE": true, "AGENT_MODEL": true, "AGENT_READONLY": true, "AGENT_EFFORT": true}
	if len(o.PoolEnv) > 0 {
		for _, k := range PoolDropEnv {
			drop[k] = true
		}
	}
	for _, k := range ParentVars {
		drop[k] = true
	}
	if s.Harness == "opencode" && (o.Profile == "auto" || o.ReadOnly) {
		drop["OPENCODE_CONFIG"], drop["OPENCODE_CONFIG_CONTENT"], drop["OPENCODE_PERMISSION"] = true, true, true
	}
	var env []string
	for _, kv := range Scrub(base) {
		k, _, _ := strings.Cut(kv, "=")
		if !drop[k] {
			env = append(env, kv)
		}
	}
	ro := "0"
	if o.ReadOnly {
		ro = "1"
	}
	if o.Profile != "" {
		env = append(env, ProfileEnv+"="+o.Profile)
	}
	env = append(env, o.PoolEnv...)
	if batch, id := cardOf(o.Log, o.Cwd); batch != "" {
		env = append(env, WorkerEnv+"="+batch+"/"+id)
	}
	if o.Inject != nil {
		env = append(env, o.Inject.Env...)
	}
	env = append(env, opencodeEnv(s, o)...)
	return append(env, "AGENT_PROMPT_FILE="+o.PromptFile, "AGENT_MODEL="+o.Model, "AGENT_EFFORT="+o.Effort, "AGENT_READONLY="+ro, "WARDEN_HARNESS="+s.Harness)
}

// SplitArgs splits $AGENT_ARGS into words the way a shell would, honouring quotes and backslashes.
func SplitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	in, word := byte(0), false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case in == '\'':
			if c == '\'' {
				in = 0
			} else {
				cur.WriteByte(c)
			}
		case in == '"':
			if c == '"' {
				in = 0
			} else if c == '\\' && i+1 < len(s) && strings.IndexByte("\"\\$`", s[i+1]) >= 0 {
				i++
				cur.WriteByte(s[i])
			} else {
				cur.WriteByte(c)
			}
		case c == '\'' || c == '"':
			in, word = c, true
		case c == '\\' && i+1 < len(s):
			i++
			cur.WriteByte(s[i])
			word = true
		case c == ' ' || c == '\t' || c == '\n':
			if word {
				out = append(out, cur.String())
				cur.Reset()
				word = false
			}
		default:
			cur.WriteByte(c)
			word = true
		}
	}
	if word {
		out = append(out, cur.String())
	}
	return out
}

func absFile(p string) (string, error) {
	a, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	d, err := filepath.EvalSymlinks(filepath.Dir(a))
	if err != nil {
		return "", err
	}
	return filepath.Join(d, filepath.Base(a)), nil
}

// Run runs one agent and returns the exit code. In the background it prints `<pid> <log>`;
// otherwise it prints the agent's output once it ends.
func Run(o Options) int {
	if Started == nil || o.Bg {
		return run(o)
	}
	end := Started(o, ResolveCLI(os.Getenv, installed))
	rc := run(o)
	end(rc)
	return rc
}

// Started, when set, is told a headless run (not its --bg launcher) starts on cli and returns the
// call told its exit code: it emits session_started{parent, role, model} like daemon sessions.
var Started func(o Options, cli string) (end func(rc int))

// HarnessInstalled reports whether the harness's CLI is on PATH.
func HarnessInstalled(h string) bool { return harnessInstalled(h) }

func run(o Options) int {
	cli := ResolveCLI(os.Getenv, installed)
	if _, ok := APITarget(o, cli); ok {
		return runAPI(o, cli)
	}
	pf, err := absFile(o.PromptFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	o.PromptFile = pf
	if o.Cwd == "" {
		o.Cwd, _ = os.Getwd()
	}
	o.Bypass = BypassSet()
	if o.Profile == "auto" {
		o.SmithyBins = SmithyPaths()
		o.AddDirs = AutoDirs(o.SmithyBins)
	}
	gitDir := ""
	roleStart := ""
	if o.fail != nil && !o.ReadOnly {
		roleStart = head(ghx.Exec{}, o.Cwd)
	}
	ph := PoolHarness(cli)
	var acct pool.Account
	switch {
	case ph != "" && o.Bg:
		if cli == "pool" {
			cli = peekHarness(ph)
		}
	case ph != "":
		var rc int
		if acct, rc = acquire(ph, &o); rc != 0 {
			if len(o.poolSkip) > 0 {
				blockCard(o, o.poolSkip[0])
			}
			return rc
		}
		if len(o.poolSkip) == 0 {
			o.poolStart = head(ghx.Exec{}, o.Cwd)
		}
		if cli == "pool" && acct.Name != "" {
			cli = acct.Harness
		}
	}
	// after the pool picked the harness, so the check is the CLI that actually runs
	if o.Profile == "auto" && os.Getenv(sandbox.SandboxRoleEnv) != "orchestrator" {
		mode, err := sandbox.SandboxMode()
		if err == nil {
			err = sandbox.SandboxCheck(mode, cli, sandbox.HostProbe())
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "smithy agent: auto.sandbox: %v; worker not started (fails closed)\n", err)
			return 1
		}
		o.Sandbox = mode
	}
	if (Kind(cli) == "codex" && !o.ReadOnly) || o.Sandbox == "native" {
		gitDir, _ = ghx.Run("git", "-C", o.Cwd, "rev-parse", "--path-format=absolute", "--git-common-dir")
	}
	gocache := ""
	if o.Sandbox == "native" && Kind(cli) == "claude" {
		var err error
		if o.SandboxSettings, gocache, err = nativeSettings(&o, gitDir); err != nil {
			fmt.Fprintf(os.Stderr, "smithy agent: auto.sandbox: %v; worker not started (fails closed)\n", err)
			return 1
		}
	}
	prompt := ""
	{
		b, err := os.ReadFile(pf)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		prompt = strings.TrimRight(string(b), "\n")
	}
	if o.Inject == nil && os.Getenv("AGENT_PROTOCOL") != "acp" && os.Getenv("AGENT_PROTOCOL") != "pty" {
		in, err := RunKit(cli, o, os.Getenv)
		if err != nil {
			fmt.Fprintf(os.Stderr, "smithy agent: smithy mcp not given to %s: %v\n", cli, err)
		} else if in != nil {
			o.Inject = in
			if !o.Bg { // a detached run still needs its kit
				defer in.Remove()
			}
			if len(in.Unsupported) > 0 {
				fmt.Fprintf(os.Stderr, "smithy agent: %s can't take %s from smithy's kit; it runs without\n", cli, strings.Join(in.Unsupported, ", "))
			}
		}
	}
	if o.Resume != "" && !CanResume(cli, os.Getenv("AGENT_PROTOCOL")) {
		return ExitLost
	}
	s, err := Build(cli, o, prompt, SplitArgs(os.Getenv("AGENT_ARGS")), gitDir, os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	asJSON := jsonResult(s.Argv)
	env := Env(os.Environ(), s, o)
	if o.Provider != "" {
		pe, err := ProviderEnv(o.Provider)
		if err != nil {
			fmt.Fprintln(os.Stderr, "smithy agent:", err)
			if o.fail != nil {
				*o.fail = "auth"
			}
			return 1
		}
		env = append(env, pe...)
	}
	if gocache != "" {
		env = append(env, "GOCACHE="+gocache)
	}
	if o.Sandbox == "native" {
		env = append(env, sandbox.NativeGitEnv(env)...)
	}
	if fi, err := os.Stat(o.Cwd); err != nil || !fi.IsDir() {
		fmt.Fprintf(os.Stderr, "smithy agent: cd: %s: No such file or directory\n", o.Cwd)
		return 1
	}
	if _, err := exec.LookPath(s.Argv[0]); err != nil {
		fmt.Fprintf(os.Stderr, "smithy agent: %s: command not found\n", s.Argv[0])
		return 127
	}
	if !s.ACP && sessionGone(cli, s.Argv[0], o.Resume, o.Cwd, env) {
		return ExitLost
	}
	stdinPath := os.DevNull
	if s.PromptStdin {
		stdinPath = pf
	}
	stdin, err := os.Open(stdinPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer stdin.Close()
	log := o.Log
	var out *os.File
	if log == "" {
		out, err = os.CreateTemp("", "agent.")
		if err == nil {
			log = out.Name()
		}
	} else {
		path := log
		if !filepath.IsAbs(path) {
			path = filepath.Join(o.Cwd, path)
		}
		if len(o.poolSkip) > 0 {
			out, err = os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		} else {
			out, err = os.Create(path)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	cmd := exec.Command(s.Argv[0], s.Argv[1:]...)
	cmd.Dir, cmd.Env = o.Cwd, env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, out, out
	if o.Bg {
		if o.Timeout > 0 || asJSON || ph != "" || s.ACP {
			if cmd, err = supervisor(o, out.Name()); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
		detach(cmd)
		err = cmd.Start()
		out.Close()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		launchCard(log, o.Cwd, cmd.Process.Pid)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			var ee *exec.ExitError
			if err != nil && !(errors.As(err, &ee) && (ee.ExitCode() == 124 || ee.ExitCode() == ExitLimited)) {
				fmt.Fprintf(os.Stderr, "smithy agent: %s exited right after starting (%v): %s\n", s.Argv[0], err, lastLine(log))
				setCard(log, o.Cwd, "state=failed", "note=worker exited: "+lastLine(log))
				return 1
			}
		case <-time.After(startCheck):
		}
		fmt.Println(strconv.Itoa(cmd.Process.Pid), log)
		return 0
	}
	var rc int
	if s.PTY {
		rc = runPTY(s, o, prompt, env, out)
	} else if s.ACP {
		ao := o
		ao.Model = s.Model
		rc = runACP(cmd, ao, prompt, out)
	} else {
		rc = wait(cmd, o.Timeout, out)
	}
	out.Close()
	if o.Log != "" && !s.ACP && !s.PTY && noteSession(cli, out.Name(), rc) && o.Resume != "" {
		return ExitLost
	}
	if rc == ExitLost && s.ACP {
		return rc
	}
	if acct.Name != "" {
		_ = events.Append(events.Event{Kind: "run", Account: acct.Name, Agent: Kind(cli), Model: o.Model})
	}
	hit := acct.Name != "" && limited(acct, out.Name(), Kind(cli), rc)
	if asJSON {
		finish(out.Name(), o.Log != "", events.Event{Account: o.Account, Agent: Kind(cli), Model: o.Model})
	}
	if hit {
		if len(o.poolSkip) == 0 && (o.ReadOnly || untouched(ghx.Exec{}, o.Cwd, o.poolStart)) {
			if o.Log == "" {
				os.Remove(out.Name())
			}
			fmt.Fprintln(os.Stderr, "smithy agent: nothing changed yet; retrying once on the next pool account")
			o.poolSkip, o.PoolEnv, o.Account = []string{acct.Name}, nil, ""
			return run(o)
		}
		blockCard(o, acct.Name)
		rc = ExitLimited
	}
	if o.fail != nil && rc != 0 {
		why, ok := roles.Failover(Kind(cli), out.Name(), rc)
		if !ok && rc == ExitLimited {
			why, ok = "usage limit", true
		}
		if ok && (o.ReadOnly || untouched(ghx.Exec{}, o.Cwd, roleStart)) {
			*o.fail = why
			if o.Log == "" {
				os.Remove(out.Name())
			}
			return rc
		}
	}
	if b, err := os.ReadFile(out.Name()); err == nil {
		os.Stdout.Write(b)
	}
	if o.Log == "" {
		os.Remove(out.Name())
	}
	return rc
}

// startCheck is how long --bg watches a new agent for an immediate failure (bad login, bad flag).
var startCheck = 3 * time.Second

func lastLine(file string) string {
	b, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	l := lines[len(lines)-1]
	if len(l) > 300 {
		l = l[:300]
	}
	return l
}

func wait(cmd *exec.Cmd, timeout time.Duration, out *os.File) int {
	return waitUntil(cmd, timeout, out, nil)
}

func waitUntil(cmd *exec.Cmd, timeout time.Duration, out *os.File, ended <-chan struct{}) int {
	ownGroup(cmd)
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	var expired <-chan time.Time
	if timeout > 0 {
		t := time.NewTimer(timeout)
		defer t.Stop()
		expired = t.C
	}
	timedOut, stopped := false, false
	var grace <-chan time.Time
	for {
		select {
		case err := <-done:
			if timedOut {
				return 124
			}
			if stopped {
				return 0
			}
			if err != nil {
				return exitCode(err)
			}
			return 0
		case s := <-sig:
			forward(cmd, s)
		case <-ended:
			ended, grace = nil, time.After(acpGrace)
		case <-grace:
			stopped = true
			forward(cmd, syscall.SIGKILL)
		case <-expired:
			timedOut = true
			forward(cmd, syscall.SIGKILL)
			fmt.Fprintf(out, "smithy agent: timed out after %sm\n", minutes(timeout))
		}
	}
}

// AgentMain runs `smithy agent` and returns the exit code.
func AgentMain(args []string) int {
	o := Options{Model: os.Getenv("AGENT_MODEL"), Effort: os.Getenv("AGENT_EFFORT"), Timeout: ParseTimeout(config.Get("agent.timeout", DefaultTimeout))}
	if os.Getenv(ProfileEnv) == "auto" {
		o.Profile = "auto"
	}
	if o.Effort == "" {
		o.Effort = config.Get("agent.effort", MaxEffort)
	}
loop:
	for len(args) > 1 {
		switch args[0] {
		case "--bg":
			o.Bg, args = true, args[1:]
			continue
		case "--readonly":
			o.ReadOnly, args = true, args[1:]
			continue
		case "--cwd":
			o.Cwd = args[1]
		case "--log":
			o.Log = args[1]
		case "--model":
			o.Model = args[1]
		case "--effort":
			o.Effort = args[1]
		case "--role":
			if r, _ := rosterRoleNames(); !roles.Valid(args[1]) && !slices.Contains(r, args[1]) {
				fmt.Fprintf(os.Stderr, "smithy agent: unknown role %q (known: %s)\n", args[1], strings.Join(append(r, roles.Names...), ", "))
				return 2
			}
			o.Role = args[1]
		case "--timeout":
			o.Timeout = ParseTimeout(args[1])
		case "--resume":
			if !sessionID.MatchString(args[1]) {
				fmt.Fprintf(os.Stderr, "smithy agent: --resume %q is not a session id\n", args[1])
				return 2
			}
			o.Resume = args[1]
		case "--backend":
			if args[1] != "api" && args[1] != "cli" {
				fmt.Fprintf(os.Stderr, "smithy agent: unknown backend %q (known: cli, api)\n", args[1])
				return 2
			}
			o.Backend = args[1]
		case "--profile":
			if args[1] != "auto" {
				fmt.Fprintf(os.Stderr, "smithy agent: unknown profile %q (known: auto)\n", args[1])
				return 2
			}
			o.Profile = args[1]
		default:
			break loop
		}
		args = args[2:]
	}
	if len(args) == 1 && !isFile(args[0]) {
		fmt.Fprintf(os.Stderr, "smithy agent: prompt file not found: %s\n", args[0])
		return 2
	}
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, agentUsage)
		return 2
	}
	o.PromptFile = args[0]
	var capped bool
	asked := o.Effort
	if o.Effort, capped = ClampEffort(o.Effort); capped {
		fmt.Fprintf(os.Stderr, "smithy agent: effort %q capped at %s\n", asked, o.Effort)
	}
	rc, plain := runChosen(o)
	if plain {
		noteUse(o, rc)
	}
	return rc
}

func runChosen(o Options) (rc int, plain bool) {
	if p, ok := picked(o); ok {
		return runPick(o, p), false
	}
	if r, present := rosterRoleNames(); present {
		if rosterHas(o.Model) {
			o.asked = o.Model
			return RunModelChain(o, o.Model, nil), false
		}
		if roster.Tier(o.Model).Rank() >= 0 {
			o.asked = o.Model
		}
		if o.Role != "" {
			role, min := rosterRole(o.Role, o.Model)
			if slices.Contains(r, role) {
				return RunRoster(o, role, min, o.Role), false
			}
		} else if roster.Tier(o.Model).Rank() >= 0 {
			return RunRoster(o, roster.Build, o.Model, roster.Build), false
		}
	}
	if o.Role != "" {
		if !roles.Valid(o.Role) {
			fmt.Fprintf(os.Stderr, "smithy agent: role %s needs a roster (smithy onboard, or smithy roster model add)\n", o.Role)
			return 2, false
		}
		return RunRole(o), false
	}
	o.Provider = os.Getenv(roles.ProviderEnv)
	return Run(o), true
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

// SmithyPaths are the absolute paths of this smithy binary and the use-smithy launcher.
func SmithyPaths() []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	if exe, err := os.Executable(); err == nil {
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
		add(exe)
	}
	// Every skill's launcher: skills say `smithy` for `<skill-dir>/scripts/smithy`, so an
	// orchestrator following tend or warden runs their launcher, not use-smithy's.
	var roots []string
	if d := os.Getenv("SMITHY_SKILL_DIR"); d != "" {
		roots = append(roots, filepath.Dir(filepath.Dir(d)))
	}
	for _, s := range []string{"use-smithy", "tend", "warden", "smelt", "scout", "ledger", "hush"} {
		if p, ok := skills.FindSkill(s); ok {
			add(filepath.Join(filepath.Dir(p), "scripts", "smithy"))
			roots = append(roots, filepath.Dir(filepath.Dir(p)))
		}
	}
	for _, r := range roots {
		ents, _ := os.ReadDir(r)
		for _, e := range ents {
			l := filepath.Join(r, e.Name(), "scripts", "smithy")
			if fi, err := os.Stat(l); err == nil && !fi.IsDir() {
				add(l)
			}
		}
	}
	return out
}

// skillRoots are the folders of installed skills that hold one of bins, a <root>/<skill>/scripts/smithy.
func skillRoots(bins []string) []string {
	var out []string
	for _, b := range bins {
		if r := filepath.Dir(filepath.Dir(filepath.Dir(b))); filepath.IsAbs(b) && filepath.Base(filepath.Dir(b)) == "scripts" && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

// AutoDirs lists what an unattended agent needs outside its working dir: smithy's home (plans,
// batches, cards; secrets there stay behind the Read/Edit deny rules), each skills root, and the
// parent of the repo, where sibling worktrees are created. Claude Code otherwise refuses any
// Bash or file access outside the working dir in dontAsk mode.
func AutoDirs(bins []string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(d string) {
		if d != "" && d != "/" && !seen[d] {
			if fi, err := os.Stat(d); err == nil && fi.IsDir() {
				seen[d] = true
				out = append(out, d)
			}
		}
	}
	add(layout.Home())
	for _, r := range skillRoots(bins) {
		add(r)
	}
	if wd, err := os.Getwd(); err == nil {
		if top, err := ghx.Git(ghx.Exec{}, wd, "rev-parse", "--show-toplevel"); err == nil {
			add(filepath.Dir(top))
		}
	}
	return out
}

// AutoNote tells an unattended agent how to live with the allow-list instead of giving up.
const AutoNote = "Unattended run: shell access is limited by policy. If a command is denied, " +
	"use the Read, Grep and Glob tools for files, split chained commands into single ones, and " +
	"use smithy commands (smithy worktree add, smithy commit, smithy pr) instead of raw git or gh " +
	"where they exist. Report blocked only when a git, gh, test or smithy step your task needs " +
	"is denied in its simplest form. Run a skill's script by its full path: node <skill folder>/scripts/<file>. " +
	"To check something in a browser, write a script to .smelt/<name>.mjs and run node .smelt/<name>.mjs: it starts " +
	"the browser in the CHROME_PATH variable when that is set. A check that can't run here is no reason to stop: " +
	"finish, open the pull request and say in it what was not checked."

func rosterRoleNames() ([]string, bool) {
	r, err := roster.Current()
	if err != nil {
		return roster.BuiltIns, false
	}
	return r.RoleNames(), r.Present
}

// rosterHas says id is a model of the user's roster, as smithy route prints it.
func rosterHas(id string) bool {
	r, err := roster.Current()
	if err != nil {
		return false
	}
	_, ok := r.Find(id)
	return ok
}

// ResolveTier drops a tier name (cheap, mid, strong) that reached a CLI with no roster to resolve
// it: the CLI's default model runs, and stderr says so. Any other value is a model name and passes
// through.
func ResolveTier(cli, model string) string {
	switch model {
	case "cheap", "mid", "strong":
		fmt.Fprintf(os.Stderr, "smithy agent: no roster to pick a %s model from (smithy onboard, or smithy roster model add); using %s's default model\n", model, filepath.Base(cli))
		return ""
	}
	return model
}
