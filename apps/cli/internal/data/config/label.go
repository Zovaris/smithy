package config

import (
	"slices"
	"strings"
)

// HasLabel says whether k has a written label rather than one made from its key.
func HasLabel(k string) bool {
	_, ok := labels[k]
	return ok || slices.ContainsFunc(Curated, func(c Named) bool { return c.Key == k })
}

// Named is a setting key with the label people read it by.
type Named struct{ Key, Label string }

// Curated are the settings people change, in the order the TUI's /config lists them first.
var Curated = []Named{
	{"you.name", "Your name"}, {"you.language", "Answer me in"}, {"you.talk", "How to talk to me"}, {"you.words", "In my own words"}, {"you.work", "What I work on"},
	{"ui.theme", "Theme"}, {"chat.transcript", "Transcript"}, {"chat.sidebar", "Sidebar"}, {"ui.agent_tabs", "Show agent tabs"}, {"ui.images", "Chat images"}, {"ui.reduce_motion", "Reduce motion"}, {"ui.splash", "Splash"}, {"ui.home_art", "Home background"}, {"ui.home_art_vis", "Background visibility"}, {"ui.transparency", "Translucent window"}, {"ui.transparency_level", "Transparency"}, {"ui.voice", "Read-aloud voice"}, {"ui.sounds", "Sounds"},
	{"session.model", "New sessions start with model"}, {"btw.model", "Side questions (/btw) run on"}, {"roles.main", "Main model chain"}, {"roles.btw", "/btw model chain"},
	{"agent.effort", "Effort"}, {"agent.permissions", "Agent permissions"}, {"agent.code_mode", "Code mode"}, {"agent.timeout", "Turn timeout"}, {"kit.mcp", "smithy MCP server"},
	{"tend.daemon", "Tend"}, {"tend.watch", "Tend watches"}, {"tend.label", "Tend label"},
	{"serve", "Serve"}, {"auto.enabled", "Auto mode on"}, {"auto.agent", "Serve agent"}, {"auto.max_per_day", "Runs a day"}, {"auto.max_cost_per_day", "Spend a day"}, {"daemon.mode", "Daemon lifecycle"}, {"daemon.linger", "Daemon lingers after the last window"},
	{"notify.kinds", "Notify about"}, {"notify.style", "Message style"}, {"notify.telegram.chat", "Telegram chat"},
}

// labels name the other settings so they read without the config key.
var labels = map[string]string{
	"usage.interval": "Usage scripts run every (min)", "usage.timeout": "Usage script timeout (s)",
	"you.accounts": "My accounts in chat apps", "you.asked": "Asked who I am", "people": "Other people in my channels",
	"tend.offered": "Tend offer answered", "tasks.location": "Task lists live in", "tasks.commit": "Commit specs and tasks", "tasks.ignore": "Keep uncommitted tasks out by",
	"git.branch": "Branch name template", "git.worktree": "Worktree path template", "git.worktree_auto_remove": "Remove merged worktrees on their own",
	"git.verify_signatures": "Check commit signatures on pull",
	"ci.none":               "This repo has no CI", "warden.merge": "Merging green batch PRs", "warden.cleanup": "Cleanup after a batch", "warden.max": "Parallel workers at most",
	"warden.mode": "Batch check speed", "warden.stuck_minutes": "Worker stuck after (min)", "warden.worker_model": "Worker model",
	"route.domain": "Product nouns that are not risk", "stack.test": "Test command", "ask.timeout": "Wait for your answer (min)",
	"watch.events": "Events that wake a waiting agent", "watch.every": "Poll GitHub every (s)", "watch.max": "Give up waiting after (min)",
	"shell.background_after": "Move a !cmd to the background after",
	"guard.enabled":          "Dangerous-command guard", "guard.block": "Also block (regexes)", "guard.allow": "Never block (regexes)",
	"guard.fetch_block": "Ask before fetching from", "guard.fetch_allow": "Fetch without asking from",
	"decide.url": "Decision model endpoint", "decide.model": "Decision model", "decide.key_env": "Decision key variable",
	"decide.enabled": "Decision model on", "decide.timeout": "Decision call timeout (ms)",
	"auto.sources": "Serve takes issues from", "auto.mode": "Serve takes which issues", "auto.label": "Label that opts an issue in", "auto.statuses": "Statuses that opt an issue in",
	"auto.spec_statuses": "Statuses that ask for a spec first", "auto.spec_review_status": "Status once the spec is written",
	"auto.model_prefix": "Label prefix for the model tier", "auto.speed_prefix": "Label prefix for the speed",
	"auto.model": "Model for builds", "auto.retry_stronger": "Retry blocked issues on a stronger model", "auto.hours": "Serve launches only between",
	"auto.every": "Serve polls each source every (s)", "auto.enabled": "Auto mode on", "auto.paused": "Serve paused", "pool.order": "Pool tries harnesses in order",
	"auto.session_hours": "Orchestrator session ends after (h)", "auto.merge": "Auto batches merge",
	"auto.sandbox": "Unattended workers' sandbox", "auto.sandbox_domains": "Sandbox may also reach",
	"auto.sandbox_weaker_net": "Sandbox lets Go CLIs verify TLS",
	"client.local_daemon":     "Start smithy on this machine when the app opens", "daemon.port": "Daemon port on this machine", "daemon.socket": "Daemon Unix socket", "files.show_sensitive": "File explorer shows secret files", "daemon.listen": "Daemon Tailscale address",
	"webhooks.github_forward": "Forward GitHub webhooks for", "webhooks.github_events": "GitHub webhook events", "daemon.allow": "Tailscale logins allowed", "daemon.origins": "Web origins allowed", "daemon.trusted_proxies": "Trusted reverse proxies", "remote.tailnet": "Embedded tailnet node", "remote.tailnet_name": "Tailnet device name", "remote.tailnet_tags": "Tailnet node tags", "remote.tailnet_ephemeral": "Ephemeral tailnet node", "remote.tailnet_control_url": "Tailnet control server",
	"roles.main": "New sessions run on (role chain)", "roles.btw": "Side questions run on (role chain)",
	"session.agent": "New sessions start with agent", "btw.model": "Side questions (/btw) run on", "session.model": "New sessions start with model",
	"schedule.grace": "Missed runs still start within (min)", "session.goal_max_turns": "Goal stops after (turns)", "session.goal_max_cost": "Goal stops after spending ($)",
	"sessions.auto_archive": "Archive idle sessions after", "session.max": "Sessions working at once", "session.auto_compact": "Automatically compact context", "session.auto_compact_percent": "Compact context at (%)", "session.idle_compact": "Compact idle conversations after",
	"kit.skills": "Skills given to every agent", "kit.skills_off": "Skills left out of sessions",
	"ui.sounds_needs": "Sound when something needs you", "ui.sounds_done": "Sound when something finishes", "ui.sounds_failed": "Sound when something fails",
	"ui.sounds_bot": "Sound when a bot writes", "ui.sounds_volume": "Sound volume",
	"context.limit": "Context limit, all models", "context.limit_providers": "Context limit per provider", "context.limit_models": "Context limit per model",
	"connect.telegram.notify": "Telegram alerts channel", "connect.telegram.chat": "Telegram chat channel",
	"connect.telegram.kinds": "Telegram sends these kinds", "connect.telegram.users": "Telegram users who may answer",
	"connect.slack.notify": "Slack alerts channel", "connect.slack.chat": "Slack chat channel", "connect.slack.channel": "Slack channel to post in",
	"connect.push.kinds":  "Web Push sends these kinds",
	"connect.slack.kinds": "Slack sends these kinds", "connect.slack.users": "Slack users who may answer",
	"connect.discord.notify": "Discord alerts channel", "connect.discord.chat": "Discord chat channel", "connect.discord.channel": "Discord channel to post in",
	"connect.discord.users": "Discord users who may answer", "connect.discord.kinds": "Discord sends these kinds",
	"board.linear_sync": "Board pulls from Linear", "linear.key_env": "Linear key variable", "linear.team": "Linear teams",
	"linear.project": "Linear projects", "linear.milestone": "Linear milestone", "linear.cycle": "Linear cycle",
	"linear.initiative": "Linear initiative", "linear.states": "Linear states that count as new work",
}

// Label is how key k reads in the TUI and the web: its curated label, else its last part in words.
func Label(k string) string {
	for _, c := range Curated {
		if c.Key == k {
			return c.Label
		}
	}
	if l, ok := labels[k]; ok {
		return l
	}
	parts := strings.Split(k, ".")
	l := strings.ReplaceAll(parts[len(parts)-1], "_", " ")
	if len(parts) > 2 {
		l = parts[len(parts)-2] + " " + l
	}
	return strings.ToUpper(l[:1]) + l[1:]
}
