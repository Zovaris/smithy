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
	{"ui.theme", "Theme"}, {"chat.transcript", "Transcript"}, {"chat.sidebar", "Sidebar"}, {"ui.agent_tabs", "Sessions as tabs"}, {"ui.images", "Pictures in the chat"}, {"ui.reduce_motion", "Reduce motion"}, {"ui.splash", "Opening animation"}, {"ui.home_art", "Home background"}, {"ui.home_art_vis", "Background visibility"}, {"ui.transparency", "Translucent window"}, {"ui.transparency_level", "Transparency"}, {"ui.voice", "Read-aloud voice"}, {"ui.sounds", "Sounds"},
	{"session.model", "Model for new sessions"}, {"btw.model", "Model for side questions (/btw)"}, {"roles.main", "Main model chain"}, {"roles.btw", "/btw model chain"},
	{"agent.effort", "Effort"}, {"agent.permissions", "Agent permissions"}, {"agent.code_mode", "Code mode"}, {"agent.timeout", "Stop a run after (min)"}, {"kit.mcp", "smithy MCP server"},
	{"tend.daemon", "Look after pull requests"}, {"tend.watch", "What it follows"}, {"tend.label", "Label of issues it may take"},
	{"serve", "Serve"}, {"auto.enabled", "Auto mode"}, {"auto.agent", "Agent that leads the work"}, {"auto.max_per_day", "Runs a day"}, {"auto.max_cost_per_day", "Spend a day"}, {"daemon.mode", "Keep smithy running"}, {"daemon.linger", "How long after the last window"},
	{"notify.kinds", "Notify about"}, {"notify.style", "Message style"}, {"notify.telegram.chat", "Telegram chat"},
}

// labels name the other settings so they read without the config key.
var labels = map[string]string{
	"usage.interval": "Usage scripts run every (min)", "usage.timeout": "Usage script timeout (s)",
	"you.accounts": "My accounts in chat apps", "you.asked": "Asked who I am", "people": "Other people in my channels",
	"tend.offered": "Tend offer answered", "tasks.location": "Task lists live in", "tasks.commit": "Commit specs and tasks", "tasks.ignore": "Keep uncommitted tasks out by",
	"git.branch": "Branch name template", "git.worktree": "Worktree path template", "git.worktree_auto_remove": "Remove merged worktrees on their own",
	"git.verify_signatures": "Check commit signatures on pull",
	"ci.none":               "No CI: trust the local tests", "warden.merge": "Merge a batch that passed", "warden.cleanup": "Cleanup after a batch", "warden.max": "Parallel workers at most",
	"warden.mode": "How a batch is checked", "warden.stuck_minutes": "Worker stuck after (min)", "warden.worker_model": "Worker model",
	"route.domain": "Words that are not a risk here", "stack.test": "Test command", "ask.timeout": "Wait for your answer (min)",
	"watch.events": "Events that wake a waiting agent", "watch.every": "Poll GitHub every (s)", "watch.max": "Give up waiting after (min)",
	"shell.background_after": "Move a !cmd to the background after",
	"guard.enabled":          "Ask before dangerous commands", "guard.block": "Also ask about commands like (regexes)", "guard.allow": "Never ask about commands like (regexes)",
	"guard.fetch_block": "Ask before fetching from", "guard.fetch_allow": "Fetch without asking from",
	"decide.url": "Decision model endpoint", "decide.model": "Decision model", "decide.key_env": "Variable with the decision key",
	"decide.enabled": "Use the decision model", "decide.timeout": "Decision model timeout (ms)",
	"auto.sources": "Take issues from", "auto.mode": "Which issues", "auto.label": "Label that opts an issue in", "auto.statuses": "Statuses that opt an issue in",
	"auto.spec_statuses": "Statuses that ask for a spec first", "auto.spec_review_status": "Status once the spec is written",
	"auto.model_prefix": "Label prefix for the model tier", "auto.speed_prefix": "Label prefix for the speed",
	"auto.model": "Model for builds", "auto.retry_stronger": "Retry blocked issues on a stronger model", "auto.hours": "Start work only between",
	"auto.every": "Look for issues every (s)", "auto.paused": "Serve paused", "pool.order": "Order the account pool tries agents in",
	"auto.session_hours": "The leading agent stops after (h)", "auto.merge": "Who merges the work",
	"auto.sandbox": "Run unattended work in a sandbox", "auto.sandbox_domains": "Sites the sandbox may also reach",
	"auto.sandbox_weaker_net": "Let Go tools check certificates in the sandbox",
	"client.local_daemon":     "Start smithy on this machine when the app opens", "daemon.port": "Port on this machine", "daemon.socket": "Also listen on a Unix socket", "files.show_sensitive": "Show the content of secret files", "daemon.listen": "Tailscale address to listen on",
	"webhooks.github_forward": "Repositories that report at once", "webhooks.github_events": "GitHub events they send", "daemon.allow": "Tailscale logins allowed", "daemon.origins": "Web origins allowed", "daemon.trusted_proxies": "Trusted reverse proxies", "remote.tailnet": "Smithy's own Tailscale node", "remote.tailnet_name": "Name of the node", "remote.tailnet_tags": "Tags of the node", "remote.tailnet_ephemeral": "Remove the node when it goes offline", "remote.tailnet_control_url": "Control server of the node",
	"roles.main": "New sessions run on (role chain)", "roles.btw": "Side questions run on (role chain)",
	"session.agent":  "Agent for new sessions",
	"schedule.grace": "Missed runs still start within (min)", "session.goal_max_turns": "Goal stops after (turns)", "session.goal_max_cost": "Goal stops after spending ($)",
	"sessions.auto_archive": "Archive idle sessions after", "session.max": "Sessions working at once", "session.auto_compact": "Compact a full conversation", "session.auto_compact_percent": "Compact it at (%)", "session.idle_compact": "Compact idle conversations after",
	"kit.skills": "Skills given to every agent", "kit.skills_off": "Skills left out of sessions",
	"ui.sounds_needs": "Sound when something needs you", "ui.sounds_done": "Sound when something finishes", "ui.sounds_failed": "Sound when something fails",
	"ui.sounds_bot": "Sound when a bot writes", "ui.sounds_volume": "Sound volume",
	"context.limit": "Context limit, all models", "context.limit_providers": "Context limit per provider", "context.limit_models": "Context limit per model",
	"connect.telegram.notify": "Telegram alerts channel", "connect.telegram.chat": "Telegram chat channel",
	"connect.telegram.kinds": "Telegram alerts about", "connect.telegram.users": "Telegram users who may answer",
	"connect.slack.notify": "Slack alerts channel", "connect.slack.chat": "Slack chat channel", "connect.slack.channel": "Slack channel to post in",
	"connect.push.kinds":  "Browser alerts about",
	"connect.slack.kinds": "Slack alerts about", "connect.slack.users": "Slack users who may answer",
	"connect.discord.notify": "Discord alerts channel", "connect.discord.chat": "Discord chat channel", "connect.discord.channel": "Discord channel to post in",
	"connect.discord.users": "Discord users who may answer", "connect.discord.kinds": "Discord alerts about",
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
