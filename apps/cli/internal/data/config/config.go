// Package config reads and writes smithy settings: <repo>/.smithy/config.json first, then
// ~/.smithy/config.json ($SMITHY_CONFIG), then built-in defaults. Models are stored per harness.
package config

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/x/fsx"
)

// Setting is one known key: its default ("ask" means no default, ask the user once), who uses
// it and what it does.
type Setting struct{ Key, Default, UsedBy, Meaning string }

// Known lists every setting `smithy config list` shows.
var Known = []Setting{
	{"you.name", "", "every session and bot", "what to call you"},
	{"you.language", "", "every session and bot", "the language you are answered in; empty: the one you write in"},
	{"you.talk", "", "every session and bot", "how you like to be talked to: short (and direct), warm, why (explains the why) or challenge (challenges you); empty: smithy's own way"},
	{"you.words", "", "every session and bot", "how you like to be talked to, in your own words"},
	{"you.work", "", "every session and bot", "what you work on"},
	{"you.accounts", "", "bots", "your accounts in chat apps, a comma list of <app>:<user id>; the only person an app's channels hear is taken for you"},
	{"you.asked", "false", "smithy web, bots", "true once smithy asked you who you are; it never asks again"},
	{"people", "", "bots", "what the other people in your chat channels told smithy about themselves, by account"},
	{"tasks.location", "repo", "smelt plan", "where task lists live: repo, local (~/.smithy/plans) or board"},
	{"tasks.commit", "ask", "smelt plan", "commit specs and tasks (docs/specs) or keep them out of git (.docs/specs)"},
	{"git.branch", "{type}/{key}-{slug}", "smelt warden", "branch name template: {type} feat/fix/docs/refactor/test/chore, {key} ticket or task id, {slug} from the title"},
	{"git.worktree", "{parent}/worktrees/{repo}-{branch}", "smelt warden tend", "worktree path template ({branch} with / as -)"},
	{"git.worktree_auto_remove", "false", "smithy daemon", "true: the daemon removes a project's worktree once its PR merged, when it is clean, unlocked and no session works in it (Settings > Storage, smithy storage)"},
	{"git.verify_signatures", "off", "smithy cleanup", "check commit signatures (smithy commit signatures) when smithy cleanup fast-forwards the local base branch to origin: off; warn names the new commits that are not validly signed and still fast-forwards; require names them and leaves the local base branch where it was"},
	{"tasks.ignore", "ask", "smelt plan", "with tasks.commit false: gitignore (commit a .gitignore line) or exclude (local .git/info/exclude)"},
	{"warden.merge", "ask", "warden", "auto: warden merges green PRs (workers never do); manual: warden lists green PRs for the user; unset: warden asks per batch"},
	{"warden.cleanup", "auto", "warden", "auto: end finished workers and remove worktrees and local branches without asking; ask: warden asks before ending them"},
	{"warden.max", "5", "warden", "parallel workers (a token-cost cap)"},
	{"warden.mode", "smelt normal", "warden", "batch check speed: smelt fast, smelt normal, smelt full or plain"},
	{"warden.stuck_minutes", "15", "warden", "minutes without a worker heartbeat (cards beat or cards set) before its item is stuck"},
	{"warden.worker_model", "route", "warden", "route: pick cheap/mid/strong per task; session: same model as the parent session; or one model name for every worker"},
	{"route.domain", "", "smithy route", "comma list of the product's own nouns (secret for a secret scanner) that never count as risk"},
	{"agent.effort", "medium", "smelt warden scout tend", "reasoning effort for every agent smithy starts: low or medium; anything higher is capped at medium"},
	{"agent.permissions", "default", "smithy agent", "default: each agent CLI keeps its permission checks, and unattended runs an allow-list; bypass: every one runs without them, for a machine or container of its own. Read from the user settings only; the Docker image starts with bypass"},
	{"ask.timeout", "10", "use-smithy smelt warden", "minutes to wait for the user's answer to a decision before smithy consult picks (0 = don't start the timer: wait for the answer)"},
	{"agent.code_mode", "false", "smithy agent --backend api", "true: the API loop also offers run_code, one sandboxed JavaScript program (QuickJS in WebAssembly: 64 MB, 30 s, no files or network) that calls the tools; off until the benchmark shows it saves tokens"},
	{"agent.timeout", "90", "smelt warden", "minutes before smithy agent kills a headless agent (0 = no limit)"},
	{"watch.events", "checks,merged,closed,conflict,review,comment,push,new,updated", "smithy wait", "which events wake an agent waiting on GitHub"},
	{"watch.every", "30", "smithy wait", "seconds between GitHub polls"},
	{"watch.max", "50", "smithy wait", "minutes before a heartbeat exit (4) when nothing happened"},
	{"tend.watch", "prs", "tend", "what /tend watch follows: a comma list of prs, issues, actions, base, alerts, or all"},
	{"tend.daemon", "off", "smithy tend", "how the daemon tends warden batch PRs: off, watch (show state only) or fix (start one tend session, auto profile, for red CI, a conflict or review threads; never merges); read from the user settings only; auto.paused holds fix to watch"},
	{"tend.label", "agent", "tend", "label of issues tend may queue for warden"},
	{"tend.offered", "false", "smithy web, smithy tui", "true once the one-time offer to set tend to fix (when a session first opens a PR while tend is off) was answered; it is never asked again"},
	{"stack.test", "", "smelt warden", "this repo's test command when smithy stack can't detect it (also stack.single, stack.lint, stack.typecheck, stack.dev, …); set with --repo"},
	{"shell.background_after", "30s", "smithy daemon", "how long a !cmd from the chat runs in place before it moves to a background task (/tasks lists it, its output streams there and the chat gets the run when it ends); a duration like 30s or 2m, 0 or off never (it is then killed after 2m)"},
	{"guard.enabled", "true", "smithy agent", "the dangerous-command guard: a shell command matching guard.block (or the built-in list) asks the user; nothing else asks"},
	{"guard.block", "", "smithy agent", "regexes the guard also blocks, added to its defaults (smithy guard list): a JSON list or one per line"},
	{"guard.allow", "", "smithy agent", "regexes that skip the guard; \"always allow this pattern\" adds to it"},
	{"guard.fetch_block", "", "smithy agent", "comma list of domain globs (*.example.com) whose fetches ask you first; fetch is otherwise open (HTTPS only)"},
	{"guard.fetch_allow", "", "smithy agent", "comma list of domain globs fetch reaches without asking; smithy guard suggest --add adds GitHub, model APIs, package registries and docs sites"},
	{"decide.url", "", "smithy decide", "decision model endpoint; set with decide.model to turn smithy decide on (a path ending in /scores uses the behavior format, else System One)"},
	{"decide.model", "", "smithy decide", "decision model id, e.g. span-01-free, jev-latest, kev-latest"},
	{"decide.key_env", "", "smithy decide", "name of the env var holding the key (never the key); empty for a local model"},
	{"decide.enabled", "true", "smithy decide", "false after three failed calls in a row; set true to turn it back on"},
	{"decide.timeout", "3000", "smithy decide", "milliseconds before a decide call is dropped"},
	{"auto.sources", "github", "smithy auto", "comma list of issue sources to poll: github, linear, board"},
	{"auto.mode", "labeled", "smithy auto", "labeled: only issues with the auto.label label or in an auto.statuses status; all: every issue that passes the source's filters"},
	{"auto.label", "auto", "smithy auto", "label that opts an issue in (auto.mode labeled)"},
	{"auto.statuses", "", "smithy auto", "comma list of status names that also opt an issue in, label or not (e.g. Approved); moving it out and back queues it again; Linear, and the board with board.linear_sync; empty = off"},
	{"auto.spec_statuses", "", "smithy auto", "ask for a spec, not a build (comma list, e.g. Accepted): a read-only agent writes it below the issue's text, and a person approves it by moving the issue to one of auto.statuses; empty = no spec step"},
	{"auto.spec_review_status", "", "smithy auto", "status an issue moves to once its spec is written (e.g. Spec in review); empty = it stays where it is"},
	{"auto.model_prefix", "model:", "smithy auto", "label prefix for the worker tier (model:cheap, model:mid, model:strong)"},
	{"auto.speed_prefix", "speed:", "smithy auto", "label prefix for the smelt speed (speed:fast, speed:normal, speed:full)"},
	{"auto.max_per_day", "50", "smithy auto", "issues launched per local calendar day, 0 = no daily limit (new values: 0 or 50 to 200; a value saved before stays as saved); the rest stay queued (an auto.hours window across midnight can launch up to 2x this overnight)"},
	{"auto.max_cost_per_day", "", "smithy auto serve", "USD of reported agent cost per local day; at or over it serve starts nothing new until tomorrow (running workers finish); only reported cost counts (claude), unknown cost counts as 0; empty = no cap"},
	{"usage.interval", "5", "smithy daemon", "minutes between two runs of a usage script (~/.smithy/usage/, docs/usage-scripts.md) while a client shows usage; 1 to 1440"},
	{"usage.timeout", "20", "smithy daemon", "seconds a usage script may run before the daemon stops it; 1 to 120"},
	{"auto.retry_stronger", "true", "smithy auto", "a launched issue reported blocked goes back to the queue once on the next model tier (cheap→mid→strong; unlabeled→strong) instead of being reported blocked; recorded as a retry_stronger event"},
	{"auto.hours", "", "smithy auto", "launch window HH:MM-HH:MM in local time (22:00-07:00 wraps midnight); empty = always"},
	{"auto.every", "60", "smithy auto", "seconds between polls of each source"},
	{"schedule.grace", "60", "smithy daemon", "minutes (at least 1) a scheduled run missed while the daemon was down may still start late, once, when it starts; an older miss is kept in the task's history as skipped"},
	{"client.local_daemon", "on", "smithy, desktop app", "on: bare smithy and the desktop app start this machine's daemon when none runs; off: they only connect, to the default saved server (else the first one); the installer's client role sets off"},
	{"daemon.port", "7477", "smithy daemon", "loopback-only port (127.0.0.1) of the daemon's API; daemon.listen adds a second listener on a Tailscale address only"},
	{"daemon.socket", "false", "smithy daemon", "true: the background daemon also listens on the Unix socket daemon.sock in the smithy home (mode 0600, same token as the port) and the local TUI uses it, falling back to the port; skipped on Windows"},
	{"files.show_sensitive", "false", "smithy daemon", "true: the read-only file explorer (/files) shows the content and diff of sensitive files (.env*, *.pem, *.key, id_* ssh keys, credential files, and files the secret scanner flags); false lists them with a notice instead"},
	{"daemon.mode", "linger", "smithy daemon", "how long the background daemon bare smithy, chat and web start lives: attached exits about 10s after the last client (TUI, web, app) closes, linger stays daemon.linger after that, persistent runs until smithy stop; running work always holds the exit until it ends. Schedules, chat-connector replies and webhooks only run while the daemon runs (persistent or smithy daemon install); attached pays a cold start on each reopen"},
	{"daemon.linger", "5m", "smithy daemon", "with daemon.mode linger: how long the daemon stays after the last client closes, or until running work ends, whichever is later; a duration like 30s, 5m or 2h (no 0: that is daemon.mode attached)"},
	{"daemon.listen", "", "smithy daemon", "this machine's Tailscale ip:port (e.g. 100.x.y.z:7478; any other address is refused, the listener is plain HTTP) the background daemon also listens on for other machines; every request there needs a paired device's token (smithy pair), never the daemon token or the Tailscale login header; empty: loopback only"},
	{"webhooks.github_forward", "", "smithy daemon", "comma list of owner/repo the daemon receives GitHub webhooks for through `gh webhook forward` (needs `gh extension install cli/gh-webhook` and the github_webhook secret); while deliveries arrive, tend and link polling drop to every 30 and 10 minutes"},
	{"webhooks.github_events", "pull_request,pull_request_review,check_suite,check_run,status,issues,issue_comment", "smithy daemon", "the GitHub events webhooks.github_forward asks for"},
	{"daemon.allow", "", "smithy daemon", "comma list of Tailscale logins (Tailscale-User-Login via tailscale serve) allowed to use the daemon's API; empty: only the local token and paired devices. The daemon checks each login with tailscale whois on the peer tailscale serve names, but a local user who knows an allowed peer's tailnet address can still pose as it, so smithy doctor warns; paired devices (smithy pair) are the safer way in"},
	{"remote.tailnet", "off", "smithy remote on --tailnet", "on: the daemon runs its own embedded tailnet node (no system Tailscale needed; state and keys in ~/.smithy/tsnet) and serves HTTPS on it; peers are identified by WhoIs, so daemon.allow logins cannot be spoofed there; off: no node. smithy remote on --tailnet / off --tailnet set it"},
	{"remote.tailnet_name", "", "smithy remote on --tailnet", "the embedded node's tailnet device name; empty: smithy-<this host>"},
	{"remote.tailnet_tags", "", "smithy remote on --tailnet", "comma list of ACL tags (tag:server) the embedded node advertises; a tagged node has no user login, so daemon.allow is not offered"},
	{"remote.tailnet_ephemeral", "false", "smithy remote on --tailnet", "true: the embedded node is removed from the tailnet soon after it goes offline"},
	{"remote.tailnet_control_url", "", "smithy remote on --tailnet", "the coordination server for the embedded node, e.g. a Headscale URL (best effort); empty: Tailscale's"},
	{"daemon.trusted_proxies", "", "smithy daemon", "comma list of IPs or CIDRs of reverse proxies in front of the daemon whose X-Forwarded-For or CF-Connecting-IP names the real client, for the pairing lockout and devices' last address; empty: every proxied client shares one lockout bucket (the global pairing cap still bounds guessing); the container port (SMITHY_DAEMON_LISTEN_ALL) serves these addresses besides the Docker host, over plain HTTP, so list only a proxy that ends TLS and reaches the daemon without crossing a network"},
	{"daemon.origins", "", "smithy daemon", "comma list of exact page origins (https://host[:port]; http only on localhost) a detached web client, such as the PWA hosted elsewhere, may call the API from: CORS for exactly those origins, no wildcard, no cookies, the client still needs a token or a daemon.allow login; empty: off, only the daemon's own page"},
	{"auto.enabled", "false", "smithy auto on|off", "the switch for auto mode: the daemon polls auto.sources and launches only while true; read from the user settings only; a running daemon picks it up on its next tick"},
	{"auto.paused", "false", "smithy auto", "true holds launches while auto is on (auto.enabled): smithy auto take and serve start nothing until it is false again; polling goes on"},
	{"auto.agent", "", "smithy auto serve", "agent CLI for serve's orchestrator and the spec step (claude, codex, opencode…, pool: any smithy pool account, or api:<provider>/<model>: smithy's own loop on your key, read from the user settings only); empty = the one smithy agent detects"},
	{"auto.model", "", "smithy agent", "the model every worker auto mode launches runs on, <agent>:<model>[#low|#medium] (e.g. opencode:openrouter/deepseek/deepseek-chat); it wins over the roster, tiers and auto.retry_stronger; read from the user settings only; empty = the roster or the warden's tier"},
	{"pool.order", "", "smithy agent", "comma list of harnesses a pool run (AGENT_CLI or auto.agent pool) tries in order, e.g. claude,codex: it stays on the first with a free account, falls back when all of that harness's accounts are limited (logged as pool_fallback) and goes back once a limit resets; empty = least recently used account of any harness"},
	{"auto.session_hours", "3", "smithy auto serve", "hours one orchestrator session may run before smithy agent ends it (its workers keep going)"},
	{"auto.sandbox", "off", "smithy agent", "isolation for unattended workers (--profile auto) on top of the allow-list: off or native (the OS sandbox: Seatbelt on macOS, bubblewrap on Linux; claude, codex and the api loop shell); fails closed: a worker whose sandbox can't start is not started; auto.sandbox* are read from the user settings only, never a repo's"},
	{"auto.sandbox_domains", "", "smithy agent", "comma list of extra hosts a native-sandboxed worker may reach (github.com, api.github.com, api.anthropic.com, api.linear.app always)"},
	{"auto.sandbox_weaker_net", "true", "smithy agent", "macOS native sandbox: enableWeakerNetworkIsolation so gh and other Go CLIs can verify TLS (opens the system TLS trust service to the worker); false turns it off and gh then fails inside workers"},
	{"ci.none", "false", "smithy verify", "true: this repo has no CI, so verify, wait and pr merge take a fresh passing local test receipt (smithy receipt run, clean tree, tests ran) on the PR's head commit as green instead of PR checks; no such receipt keeps the PR pending. false: PR checks only, and no checks is never green"},
	{"auto.merge", "manual", "tend auto", "merge mode for auto batches: manual, auto (all but the default branch), main (a chat's bot also merges its own pull requests there, once their checks pass)"},
	{"notify.telegram.chat", "", "smithy auto serve", "Telegram chat id serve notifies (bot token: smithy auth set telegram); empty = no notifications"},
	{"notify.style", "plain", "smithy auto serve", "Telegram message look: emoji (an icon per line) or plain (status tag, one monospace detail line, no emoji)"},
	{"notify.kinds", "pr_ready,blocked,stuck,decision,orchestrator_failed,serve_down,cap_reached,limited,spec_written,spec_failed,pr_merged,ci_red", "smithy daemon, smithy auto serve", "comma list of the events that send a message to your chat channels and browsers; report adds the weekly report"},
	{"connect.telegram.notify", "", "smithy daemon", "Telegram notifications channel: numeric id of a supergroup with topics, alerts only, a topic per session; empty = notify.telegram.chat, none = no alerts"},
	{"connect.telegram.chat", "", "smithy daemon", "Telegram chat channel: numeric id of a supergroup with topics; a new message starts a session in its own topic, replies continue it; empty = off"},
	{"connect.telegram.kinds", "", "smithy daemon", "comma list of kinds the daemon's Telegram connector sends; empty = notify.kinds; notify.telegram.chat must be a supergroup with topics, the bot an admin that can manage topics"},
	{"connect.telegram.users", "", "smithy daemon", "comma list of Telegram user ids whose buttons, topic replies and messages count; empty = send only"},
	{"connect.slack.notify", "", "smithy daemon", "Slack notifications channel id (C…), alerts only, a thread per session; empty = connect.slack.channel, none = no alerts"},
	{"connect.slack.chat", "", "smithy daemon", "Slack chat channel id (C…); a new message starts a session in its thread, replies continue it; empty = off"},
	{"connect.slack.channel", "", "smithy daemon", "Slack channel id (C…) the daemon's Slack connector posts in, a thread per session (tokens: smithy auth set slack and slack_app); empty = off"},
	{"connect.push.kinds", "", "smithy daemon", "comma list of kinds the daemon sends as Web Push to browsers that turned on Notify this device; empty = notify.kinds"},
	{"connect.slack.kinds", "", "smithy daemon", "comma list of kinds the daemon's Slack connector sends; empty = notify.kinds"},
	{"connect.slack.users", "", "smithy daemon", "comma list of Slack user ids whose buttons and thread replies count; empty = send only"},
	{"connect.discord.notify", "", "smithy daemon", "Discord notifications channel id, alerts only, a thread per session; empty = connect.discord.channel, none = no alerts"},
	{"connect.discord.chat", "", "smithy daemon", "Discord chat channel id in the same server; a new message starts a session in a thread on it, replies continue it; empty = off"},
	{"connect.discord.channel", "", "smithy daemon", "numeric Discord text channel id the daemon's Discord connector posts in, a public thread per session (token: smithy auth set discord); empty = off"},
	{"connect.discord.users", "", "smithy daemon", "comma list of Discord user ids whose buttons and thread replies count; empty = send only"},
	{"connect.discord.kinds", "", "smithy daemon", "comma list of kinds the daemon's Discord connector sends; empty = notify.kinds"},
	{"board.linear_sync", "false", "smithy board", "true: smithy board sync and the board source pull title, body, priority and labels from Linear (linear.* filters) and push states and PRs back"},
	{"linear.key_env", "LINEAR_API_KEY", "smithy auto", "name of the env var holding the Linear personal API key (never the key); wins over smithy auth set linear (~/.smithy/auth.json)"},
	{"linear.team", "", "smithy auto", "required: Linear team keys smithy may work in (e.g. ENG,OPS); empty, the Linear source refuses to poll"},
	{"linear.project", "", "smithy auto", "Linear project name filter; comma list"},
	{"linear.milestone", "", "smithy auto", "Linear project milestone name filter"},
	{"linear.cycle", "", "smithy auto", "Linear cycle filter: current or a cycle number"},
	{"linear.initiative", "", "smithy auto", "Linear initiative name filter (via the issue's project)"},
	{"linear.states", "unstarted,backlog", "smithy auto", "Linear workflow state types that count as new work"},
	{"session.agent", "", "smithy daemon", "agent a new session starts with when none is named (a CLI name, acp:<cli> or api:<provider>/<model>); the agent picker (ctrl+l, /agent) sets it and roles.main's primary follows; empty = the first installed CLI"},
	{"session.model", "", "smithy daemon", "model a new CLI session passes to its agent (--model); the picker (/model) sets it and roles.main's primary follows; switching session.agent brings back that agent's last pick (session.models.<agent>); empty = the agent's own default"},
	{"btw.model", "session", "smithy daemon", "model a /btw side thread runs on: session (the session's own harness and model) or <harness>:<model> (claude:haiku, opencode:deepseek/deepseek-chat, api:<provider>/<model>); the btw role's alias: roles.btw, when set, wins and adds fallbacks"},
	{"roles.main", "", "smithy daemon", "model chain for new sessions: <agent>:<model> entries, first is the primary, the rest fallbacks on a usage limit, quota or auth error (claude:opus,codex:gpt-5); empty = session.agent and session.model"},
	{"roles.btw", "", "smithy daemon", "model chain for /btw side questions; session = the session's own agent and model; empty = btw.model, else session"},
	{"session.goal_max_turns", "10", "smithy daemon", "turns the daemon sends on its own toward a session's /goal before it stops and leaves it to you"},
	{"session.goal_max_cost", "5", "smithy daemon", "USD of reported agent cost a /goal loop may spend before it stops (unknown cost counts as 0); 0 = no cost cap"},
	{"sessions.auto_archive", "off", "smithy daemon", "off, or a number of days (10d, 15d, 30d, 45): the daemon archives a session idle longer than that, every 15 minutes; a running one or one waiting on a decision never is. Archived sessions stay searchable and restorable (Settings > Storage, smithy storage)"},
	{"session.max", "20", "smithy daemon", "sessions working at once, 20 to 100; a start or message over it waits in a first-in first-out queue until one ends"},
	{"session.auto_compact", "false", "smithy daemon", "automatically summarize older conversation when context usage reaches session.auto_compact_percent; the full transcript stays available"},
	{"session.idle_compact", "30m", "smithy daemon", "off, or a number of minutes (15m, 30m, 40): compact a conversation once nobody wrote in it for that long; never while a turn runs or a question waits on you, and not again until there is new activity"},
	{"session.auto_compact_percent", "90", "smithy daemon", "percentage of the context window (the model’s, or context.limit when set) that starts automatic compaction: 50, 60, 70, 80 or 90; with session.auto_compact off a fixed safety net compacts at 95%"},
	{"context.limit", "", "smithy daemon, smithy agent", "cap on the context window for every model: empty for each model's own window, or a token count such as 400k (steps of 100k, or any count of at least 1000); a cap above a model's window changes nothing. It sets when auto-compaction starts, the context usage shown, and what API sessions keep; context.limit_providers and context.limit_models override it"},
	{"context.limit_providers", "", "smithy daemon, smithy agent", "context window cap per agent or API provider, comma separated name=size: claude=200k,api:openrouter=400k; overrides context.limit"},
	{"context.limit_models", "", "smithy daemon, smithy agent", "context window cap per model, comma separated model=size: claude-opus-4-1=600k; overrides context.limit_providers and context.limit"},
	{"kit.mcp", "true", "smithy agent", "false: driven CLIs don't get smithy's own MCP server (smithy mcp); /skills in the TUI and the web Setup screen toggle it"},
	{"kit.skills", "", "smithy agent", "comma list of installed skills linked into every driven CLI that takes skills (claude, codex, opencode, pi); /skills toggles them"},
	{"kit.skills_off", "", "smithy agent", "comma list of skills that sessions of claude, codex and opencode started by smithy leave out, by name, wherever they come from; no skill file is touched. The web Skills page switches them"},
	{"ui.sounds", "true", "web", "false turns every sound of the web and desktop app off"},
	{"ui.sounds_needs", "true", "web", "a short sound when something needs you"},
	{"ui.sounds_done", "true", "web", "a short sound when a session or a task finishes"},
	{"ui.sounds_failed", "true", "web", "a short sound when something fails"},
	{"ui.sounds_bot", "true", "web", "a short sound when a bot writes to you"},
	{"ui.sounds_volume", "50", "web", "how loud the sounds are, 0 to 100"},
	{"ui.theme", "steel", "smithy, smithy stats, web", "color theme the TUI and web share: steel (graphite, ember accent), frost, plum, moss, dune, dusk, rose, flexoki or tinta, each a full palette; /theme and the web palette pick it"},
	{"ui.home_art", "random", "web (desktop app)", "Home background in the desktop app: random (a public-domain painting picked per launch, never the last one twice), 0 to 19 for one painting, or off"},
	{"ui.home_art_vis", "60", "web (desktop app)", "how strongly the Home background shows, 0 to 100"},
	{"ui.transparency", "auto", "web (desktop app)", "the desktop window's translucent ground over the system material: auto (on for macOS, off elsewhere), on or off; never on Linux or with the system's Reduce transparency"},
	{"ui.transparency_level", "75", "web (desktop app)", "how solid the translucent window's tint over the desktop is, 40 to 95 (percent); lower lets more of the desktop through"},
	{"ui.voice", "", "web", "the voice read aloud uses: a voice name the browser lists, or empty for the system's default voice"},
	{"ui.agent_tabs", "false", "smithy", "true shows the open sessions as tabs under the chat header; false puts an agents chip in the header that opens the agents panel (tab, /agents)"},
	{"ui.splash", "true", "smithy", "false skips the short wordmark animation when smithy opens; it never plays without a terminal, color or motion, or under 80×24"},
	{"ui.images", "hover", "smithy", "how the chat shows images: hover (a chip; pointing at it or selecting its message opens a preview) or inline (the picture in the transcript)"},
	{"ui.reduce_motion", "false", "smithy, smithy stats", "true draws every frame still: no splash, shimmer or sliding bars (like SMITHY_REDUCE_MOTION)"},
}

// ErrUnset means the key has no value and no default: ask the user once, then save it.
var ErrUnset = errors.New("unset")

// UserFile is the user's settings file.
func UserFile() string {
	if f := os.Getenv("SMITHY_CONFIG"); f != "" {
		return f
	}
	return filepath.Join(layout.Home(), "config.json")
}

// RepoFile is this repo's settings file ("" outside a repo). In a linked worktree it is the main
// checkout's, unless the worktree tracks its own, so one setting holds for every worktree.
func RepoFile() string {
	top := repoTop()
	if top == "" {
		return ""
	}
	return filepath.Join(top, ".smithy", "config.json")
}

// repoTTL is how long repoTop reuses its answer for one folder: finding it runs git up to three
// times, which made every settings read in the daemon cost tens of milliseconds.
const repoTTL = 2 * time.Second

type repoCache struct {
	cwd, top string
	at       time.Time
}

var (
	repoMemo    atomic.Pointer[repoCache]
	repoLookups atomic.Int64 // how many times repoTop asked git, for tests
)

// repoTop is the checkout whose .smithy holds this folder's repo settings ("" outside a repo).
func repoTop() string {
	cwd, _ := os.Getwd()
	if c := repoMemo.Load(); c != nil && c.cwd == cwd && time.Since(c.at) < repoTTL {
		return c.top
	}
	repoLookups.Add(1)
	top := settingsTop(cwd)
	repoMemo.Store(&repoCache{cwd: cwd, top: top, at: time.Now()})
	return top
}

// settingsTop is the checkout whose .smithy holds dir's repo settings ("" outside a repo).
func settingsTop(dir string) string {
	top := ghx.RepoRoot(dir)
	if top != "" {
		if _, err := ghx.Run("git", "-C", top, "ls-files", "--error-unmatch", ".smithy/config.json"); err != nil {
			if common, err := ghx.Run("git", "-C", top, "rev-parse", "--path-format=absolute", "--git-common-dir"); err == nil && filepath.Base(common) == ".git" {
				if main := filepath.Dir(common); main != top {
					top = main
				}
			}
		}
	}
	return top
}

// loadFile reads a settings file; a missing or empty file is an empty object, and one that
// exists but isn't a JSON object is an error naming the file, so it is never taken as unset.
func loadFile(file string) (map[string]any, error) { return load(file, json.Unmarshal) }

// loadExact is loadFile for a file that is written back: its numbers keep every digit.
func loadExact(file string) (map[string]any, error) {
	return load(file, func(b []byte, v any) error {
		if !json.Valid(b) {
			return json.Unmarshal(b, v) // its error names the place; a Decoder would stop at the first value
		}
		d := json.NewDecoder(bytes.NewReader(b))
		d.UseNumber()
		return d.Decode(v)
	})
}

func load(file string, decode func([]byte, any) error) (map[string]any, error) {
	m := map[string]any{}
	if file == "" {
		return m, nil
	}
	b, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return m, nil
	}
	if err := decode(b, &m); err != nil || m == nil {
		if err == nil {
			err = errors.New("null")
		}
		return nil, fmt.Errorf("%s is not a JSON object; fix or move it first: %v", file, err)
	}
	return m, nil
}

// ValidKey reports whether key is non-empty with no empty dot-separated segment.
func ValidKey(key string) error {
	for _, p := range strings.Split(key, ".") {
		if strings.TrimSpace(p) == "" {
			return fmt.Errorf("bad key %q: it needs non-empty parts separated by single dots", key)
		}
	}
	return nil
}

const lockWait = 10 * time.Second

// WithLock runs f holding the lock file next to file; see withLock.
func WithLock(file string, f func() error) error { return withLock(file, f) }

// withLock runs f holding an advisory lock file next to file (created with O_EXCL, removed after).
func withLock(file string, f func() error) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	lock := file + ".lock"
	deadline := time.Now().Add(lockWait)
	for {
		l, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(l, "%d\n", os.Getpid())
			l.Close()
			break
		}
		if !os.IsExist(err) {
			return err
		}
		if staleLock(lock) && takeOver(lock) {
			continue
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s is locked by another smithy config write; remove it if no write is running", lock)
		}
		time.Sleep(10 * time.Millisecond)
	}
	defer os.Remove(lock)
	return f()
}

const lockStale = 30 * time.Second

var takeovers atomic.Int64

// takeOver moves a stale lock aside atomically (rename to a name only this call uses), so of two
// writers that both saw it stale only one gets it. Takeovers are serialised by a second O_EXCL
// file, so the lock is never missing while another takeover rechecks it; if what it moved turns
// out to be live (another writer took the lock in between), it puts it back and reports false.
func takeOver(lock string) bool {
	guard := lock + ".takeover"
	g, err := os.OpenFile(guard, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if fi, serr := os.Stat(guard); serr == nil && time.Since(fi.ModTime()) > lockStale {
			os.Remove(guard)
		}
		return false
	}
	g.Close()
	defer os.Remove(guard)
	if !staleLock(lock) {
		return false
	}
	aside := fmt.Sprintf("%s.stale.%d.%d", lock, os.Getpid(), takeovers.Add(1))
	if err := os.Rename(lock, aside); err != nil {
		return false
	}
	if staleLock(aside) {
		os.Remove(aside)
		return true
	}
	if err := os.Link(aside, lock); err == nil {
		os.Remove(aside)
		return false
	}
	os.Remove(aside)
	return false
}

// staleLock reports whether lock was left by a writer that is gone (its pid is dead) or
// is older than lockStale.
func staleLock(lock string) bool {
	fi, err := os.Stat(lock)
	if err != nil {
		return false
	}
	if time.Since(fi.ModTime()) > lockStale {
		return true
	}
	b, err := os.ReadFile(lock)
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return false
	}
	return !pidAlive(pid)
}

// target resolves a symlinked config to the file it points at (so a write keeps the link)
// and refuses a read-only file.
func target(file string) (string, error) {
	if r, err := filepath.EvalSymlinks(file); err == nil {
		file = r
	}
	if fi, err := os.Stat(file); err == nil && fi.Mode().Perm()&0o200 == 0 {
		return "", fmt.Errorf("%s is read-only; make it writable to change it", file)
	}
	return file, nil
}

func lookup(m map[string]any, key string) (any, bool) {
	var cur any = m
	for _, p := range strings.Split(key, ".") {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = obj[p]; !ok || cur == nil {
			return nil, false
		}
	}
	return cur, true
}

func str(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}

func readKey(file, key string) (string, bool) {
	v, ok, _ := readKeyErr(file, key)
	return v, ok
}

func readKeyErr(file, key string) (string, bool, error) {
	m, err := loadFile(file)
	if err != nil {
		return "", false, err
	}
	v, ok := lookup(m, key)
	if !ok {
		return "", false, nil
	}
	return str(v), true, nil
}

func defaultOf(key string) string {
	for _, s := range Known {
		if s.Key == key {
			return s.Default
		}
	}
	return ""
}

// Effective returns a key's value and where it came from (repo, user or default); a settings
// file that isn't a JSON object is an error, not ErrUnset.
func Effective(key string) (string, string, error) { return Snapshot()(key) }

// Snapshot finds and reads the repo and user settings files once and returns an Effective that
// answers from them, for callers reading many keys at once.
func Snapshot() func(key string) (string, string, error) {
	type layer struct {
		m   map[string]any
		err error
		src string
	}
	var ls []layer
	for _, s := range [][2]string{{RepoFile(), "repo"}, {UserFile(), "user"}} {
		m, err := loadFile(s[0])
		ls = append(ls, layer{m, err, s[1]})
	}
	return func(key string) (string, string, error) {
		for _, l := range ls {
			if l.err != nil {
				return "", "", l.err
			}
			if v, ok := lookup(l.m, key); ok {
				if l.src == "repo" && UserOnly(key) {
					warnRepoKey(key)
					continue
				}
				return str(v), l.src, nil
			}
		}
		if d := defaultOf(key); d != "" && d != "ask" {
			return d, "default", nil
		}
		return "", "", ErrUnset
	}
}

// UserOnly reports a key read from the user's settings only: it picks where a stored key goes
// (provider.*, decide.url, usage.* for a usage script) or which env var is sent as one (*.key_env), so a checked-out repo
// setting it could hand the user's key to another host. The chat channels decide who can drive
// agents, so they are the user's too.
func UserOnly(key string) bool {
	return channelKey(key) || Personal(key) || key == "roster" || key == "kit.skills_off" || strings.HasPrefix(key, "roster.") || strings.HasPrefix(key, "provider.") || strings.HasPrefix(key, "usage.") || key == "decide.url" || key == "auto.model" || key == "agent.permissions" || strings.HasSuffix(key, ".key_env")
}

// RepoOnly reports keys read from one repo's settings and never from the user's: stack.*, the commands
// smithy stack could not detect there.
func RepoOnly(key string) bool { return strings.HasPrefix(key, "stack.") }

// ChannelsKey is the list of chat channels: a JSON list the connect package reads and checks.
const ChannelsKey = "connect.channels"

// CheckChannels validates a ChannelsKey value; the connect package sets it (it imports config).
var CheckChannels func(raw string) error

func channelKey(key string) bool {
	for _, p := range []string{ChannelsKey, "connect.telegram", "connect.slack", "connect.discord"} {
		if key == p || strings.HasPrefix(key, p+".") {
			return true
		}
	}
	return false
}

// warnedRepo holds the repo file and key pairs already warned about, so each repo warns once.
var warnedRepo sync.Map

func warnRepoKey(key string) {
	file := RepoFile()
	if _, done := warnedRepo.LoadOrStore(file+"\x00"+key, true); !done {
		fmt.Fprintf(os.Stderr, "smithy: %s in %s ignored: it is read from your own settings only (smithy config set %s …)\n", key, file, key)
	}
}

// UserGet reads key from the user's settings file only, never the repo's (a cloned repo must not
// loosen a security setting); fallback when unset. A file that can't be read is an error.
func UserGet(key, fallback string) (string, error) {
	v, ok, err := readKeyErr(UserFile(), key)
	if err != nil {
		return "", err
	}
	if !ok {
		return fallback, nil
	}
	return v, nil
}

// Get returns a key's effective value, or fallback when it is unset.
func Get(key, fallback string) string {
	if v, _, err := Effective(key); err == nil {
		return v
	}
	return fallback
}

// GetIn is Get as run in the project folder dir: its repo's settings, then the user's. An empty dir
// is the current folder.
func GetIn(dir, key, fallback string) string {
	if dir == "" {
		return Get(key, fallback)
	}
	if top := settingsTop(dir); top != "" && !UserOnly(key) {
		if v, ok := readKey(filepath.Join(top, ".smithy", "config.json"), key); ok {
			return v
		}
	}
	if v, ok := readKey(UserFile(), key); ok {
		return v
	}
	return cmp.Or(defaultOf(key), fallback)
}

// Set writes key = value into file; value is stored as JSON when it parses as JSON.
func Set(file, key, value string) error {
	if err := ValidKey(key); err != nil {
		return err
	}
	file, err := target(file)
	if err != nil {
		return err
	}
	return withLock(file, func() error { return set(file, key, value) })
}

func set(file, key, value string) error {
	m, err := loadExact(file)
	if err != nil {
		return err
	}
	var v any
	if err := json.Unmarshal([]byte(value), &v); err != nil {
		v = value
	}
	// A number a float64 cannot hold exactly (a Discord id) stays text, or its last digits change.
	if n, ok := v.(float64); ok && math.Abs(n) >= 1<<53 {
		v = strings.TrimSpace(value)
	}
	put(m, key, v)
	return writeJSON(file, m)
}

// put sets key in m, making the objects on the way.
func put(m map[string]any, key string, v any) {
	parts := strings.Split(key, ".")
	for _, p := range parts[:len(parts)-1] {
		next, ok := m[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[p] = next
		}
		m = next
	}
	m[parts[len(parts)-1]] = v
}

func writeJSON(file string, m map[string]any) error {
	b, _ := json.MarshalIndent(m, "", "  ")
	perm := os.FileMode(0o600)
	if fi, err := os.Stat(file); err == nil {
		perm = fi.Mode().Perm()
	}
	return fsx.WriteAtomic(file, append(b, '\n'), perm)
}

// Unset removes key from file; it reports whether the key was there.
func Unset(file, key string) (bool, error) {
	if err := ValidKey(key); err != nil {
		return false, err
	}
	file, err := target(file)
	if err != nil {
		return false, err
	}
	var found bool
	err = withLock(file, func() error {
		var err error
		found, err = unset(file, key)
		return err
	})
	return found, err
}

func unset(file, key string) (bool, error) {
	m, err := loadExact(file)
	if err != nil || !drop(m, key) {
		return false, err
	}
	return true, writeJSON(file, m)
}

// drop removes key from m; it reports whether the key was there.
func drop(m map[string]any, key string) bool {
	parts := strings.Split(key, ".")
	for _, p := range parts[:len(parts)-1] {
		next, ok := m[p].(map[string]any)
		if !ok {
			return false
		}
		m = next
	}
	last := parts[len(parts)-1]
	_, ok := m[last]
	delete(m, last)
	return ok
}

// Normalize returns the value to save for key and a note for the user.
func Normalize(key, value string) (string, string, error) {
	if key == "roster" || strings.HasPrefix(key, "roster.") {
		if key != "roster" {
			return "", "", fmt.Errorf("%s: edit the roster as a whole (smithy roster, or smithy config set roster '<json>')", key)
		}
		if CheckRoster != nil {
			if err := CheckRoster(value); err != nil {
				return "", "", err
			}
		}
		return strings.TrimSpace(value), "", nil
	}
	if key == ChannelsKey || strings.HasPrefix(key, ChannelsKey+".") {
		if key != ChannelsKey {
			return "", "", fmt.Errorf("%s: edit the channels as a whole (smithy config set %s '<json>')", key, ChannelsKey)
		}
		if CheckChannels != nil {
			if err := CheckChannels(value); err != nil {
				return "", "", err
			}
		}
		return strings.TrimSpace(value), "", nil
	}
	if Personal(key) {
		v, err := normalizePersonal(key, value)
		return v, "", err
	}
	if strings.HasPrefix(key, "roles.") {
		return normalizeChain(key, value)
	}
	if key == "auto.model" && strings.TrimSpace(value) != "" && NormalPick != nil {
		v, err := NormalPick(value)
		return v, "", err
	}
	if strings.HasPrefix(key, "provider.") {
		return normalizeProvider(key, value)
	}
	if key == ContextLimitKey || key == ContextLimitProvidersKey || key == ContextLimitModelsKey {
		v, err := normalizeContextLimit(key, value)
		return v, "", err
	}
	if key == "ask.timeout" {
		v := strings.TrimSpace(value)
		if n, err := strconv.ParseFloat(v, 64); err != nil || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
			return "", "", fmt.Errorf("ask.timeout must be a non-negative number of minutes, got %q", value)
		}
		return v, "", nil
	}
	if key != "agent.effort" {
		v, err := typed(key, value)
		return v, "", err
	}
	switch v := strings.ToLower(strings.TrimSpace(value)); v {
	case "low", "medium":
		return v, "", nil
	case "high", "xhigh", "max":
		return "medium", fmt.Sprintf("agent.effort is capped at medium: saved medium, not %s", v), nil
	}
	return "", "", fmt.Errorf("agent.effort must be low or medium, got %q", value)
}

// NormalPick checks an auto.model value and gives it as saved; the agents package sets it (it imports config).
var NormalPick func(raw string) (string, error)

// CheckRoster validates a roster value; the roster package sets it (it imports config).
var CheckRoster func(raw string) error

const usage = `usage: smithy config <command>
  get <key>                             effective value (repo, user, default); exit 3 when unset
  set [--repo] <key> <value>            value stored as JSON when it is JSON
  unset [--repo] <key>                  remove a saved value (back to the default)
  list                                  every setting: value, source, what it does
Models per tier and role are the roster: smithy roster.
Unset with no default: ask the user once, then save with set (--repo when it only applies here).`

// readFail returns 3 for an unset value, else prints err and returns 1.
func readFail(err error) int {
	if errors.Is(err, ErrUnset) {
		return 3
	}
	fmt.Fprintln(os.Stderr, err)
	return 1
}

// Main runs `smithy config` and returns the exit code.
func Main(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	switch args[0] {
	case "get":
		if len(args) < 2 {
			return 2
		}
		if err := ValidKey(args[1]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		v, _, err := Effective(args[1])
		if err != nil {
			return readFail(err)
		}
		fmt.Println(v)
	case "set", "unset":
		rest, repo := args[1:], false
		if len(rest) > 0 && rest[0] == "--repo" {
			if _, err := scopeFile(true); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 2
			}
			rest, repo = rest[1:], true
		}
		if args[0] == "unset" {
			if len(rest) != 1 {
				fmt.Fprintln(os.Stderr, "usage: smithy config unset [--repo] <key>")
				return 2
			}
			if err := ValidKey(rest[0]); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 2
			}
			file, ok, err := Remove(repo, rest[0])
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			if !ok {
				fmt.Printf("%s was not set (%s)\n", rest[0], file)
				return 0
			}
			fmt.Printf("removed %s (%s)\n", rest[0], file)
			return 0
		}
		if len(rest) != 2 {
			fmt.Fprintln(os.Stderr, "usage: smithy config set [--repo] <key> <value>")
			return 2
		}
		if err := ValidKey(rest[0]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		if _, _, err := Normalize(rest[0], rest[1]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		file, val, note, err := Apply(repo, rest[0], rest[1])
		if note != "" {
			fmt.Fprintln(os.Stderr, note)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Printf("saved %s = %s (%s)\n", rest[0], val, file)
	case "list":
		for _, f := range []string{RepoFile(), UserFile()} {
			if _, err := loadFile(f); err != nil {
				return readFail(err)
			}
		}
		for _, s := range Known {
			v, src, err := Effective(s.Key)
			if err != nil {
				v, src = "unset", "-"
			}
			fmt.Printf("%-16s %-14s %-8s %s (used by %s)\n", s.Key, v, src, s.Meaning, s.UsedBy)
		}
	default:
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	return 0
}
