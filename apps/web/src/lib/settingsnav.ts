// The Settings pages: which section holds what, where each config key sits, how a key is edited and
// the words it is described with. No drawing here (screens/settings).
import { controlOf, type Control, type SettingRow } from "./parity";
import { freeOf } from "./settingwords";

export type Section = { id: string; label: string; group: string; icon: string; about: string };
const sec = (group: string, id: string, label: string, icon: string, about: string): Section => ({
  id,
  label,
  group,
  icon,
  about,
});
export const SECTIONS: Section[] = [
  sec("Personal", "you", "You", "user", "What to call you and how to talk to you, in every conversation."),
  sec("This device", "appearance", "Appearance", "palette", "How smithy looks on this device."),
  sec("This device", "servers", "Servers", "server", "The machines where smithy runs, and how to move between them."),
  sec("Agents and models", "agents", "Agents", "terminal", "The programs that do the work."),
  sec("Agents and models", "models", "Models", "users", "Which model does what, and who takes over at a limit."),
  sec("Agents and models", "sessions", "Sessions", "chat", "What a new coding session starts with."),
  sec("Agents and models", "kit", "Session kit", "spark", "The tools and skills every agent gets."),
  sec("Agents and models", "keys", "Keys", "key", "Kept on the daemon's machine and never shown in full again."),
  sec("Automation", "workflow", "Workflow", "board", "How an idea becomes a merged change."),
  sec("Automation", "tend", "Tend", "pulse", "Smithy watches your open pull requests and fixes what breaks."),
  sec("Automation", "serve", "Serve", "play", "Work that starts without you."),
  sec("Connections", "channels", "Channels", "chat", "Where your bots talk on Telegram, Slack and Discord."),
  sec("Connections", "notifications", "Notifications", "bell", "What smithy tells you about, and where."),
  sec("Connections", "devices", "Devices", "phone", "Phones and computers that can open this smithy."),
  sec("System", "advanced", "Advanced", "settings", "Access, safety and how smithy runs."),
  sec("System", "storage", "Storage", "db", "What smithy keeps on this disk."),
  sec("System", "doctor", "Doctor", "shield", "Checks that what smithy needs is in place."),
];

// Older addresses and the TUI's command names for the same pages.
const ALIAS: Record<string, string> = {
  harnesses: "kit",
  skills: "kit",
  agent: "sessions",
  notify: "channels",
  roster: "models",
  "api-keys": "keys",
  theme: "appearance",
  prompt: "serve",
};

// sectionOf is the <id> of #/setup/<id> or #/settings/<id>; "" when the address names none.
export const sectionOf = (loc: string) => {
  const id =
    loc
      .replace(/^#?\/?/, "")
      .split("?")[0]
      .split("/")[1] ?? "";
  return ALIAS[id] ?? id;
};

// Settings opens on the section last viewed: a bare #/setup reads it from this device; a section
// named in the link wins and becomes the last.
const LAST = "smithy.settings.section";
type Store = Pick<Storage, "getItem" | "setItem">;
const local = (): Store | null => {
  try {
    return localStorage;
  } catch {
    return null;
  }
};
export function openSection(loc: string, store: Store | null = local()): string {
  let want = sectionOf(loc);
  if (!want) {
    try {
      want = store?.getItem(LAST) ?? "";
    } catch {
      want = "";
    }
  }
  if (!SECTIONS.some((x) => x.id === want)) return "agents";
  try {
    store?.setItem(LAST, want);
  } catch {
    /* private mode: Settings opens on the first section */
  }
  return want;
}

// A section's config keys under its boxes. The common keys show; `more` waits behind "Show advanced".
// A key no box names (one a newer daemon adds) sits under More in its group's section.
export type Part = { label: string; keys: string[]; more?: string[] };
export const PARTS: Record<string, Part[]> = {
  appearance: [{ label: "Details", keys: ["ui.splash", "ui.voice", "ui.images", "ui.agent_tabs"] }],
  models: [
    { label: "By default", keys: ["session.model", "btw.model", "warden.worker_model"], more: ["pool.order"] },
    {
      label: "Decision model",
      keys: ["decide.enabled", "decide.model", "decide.url"],
      more: ["decide.key_env", "decide.timeout"],
    },
  ],
  sessions: [
    {
      label: "How it works",
      keys: ["agent.effort", "agent.permissions", "session.max", "agent.timeout", "ask.timeout", "agent.code_mode"],
    },
    { label: "Goals", keys: ["session.goal_max_turns", "session.goal_max_cost"] },
    {
      label: "Context and history",
      keys: [
        "session.auto_compact",
        "session.auto_compact_percent",
        "session.idle_compact",
        "context.limit",
        "context.limit_providers",
        "context.limit_models",
        "sessions.auto_archive",
      ],
    },
    { label: "Chat", keys: ["shell.background_after", "files.show_sensitive"] },
  ],
  workflow: [
    { label: "Task lists", keys: ["tasks.location", "tasks.commit", "tasks.ignore"] },
    { label: "Batches", keys: ["warden.merge", "warden.cleanup", "warden.max", "warden.mode", "warden.stuck_minutes"] },
    {
      label: "Linear",
      keys: [
        "board.linear_sync",
        "linear.team",
        "linear.project",
        "linear.states",
        "linear.milestone",
        "linear.cycle",
        "linear.initiative",
      ],
      more: ["linear.key_env"],
    },
    {
      label: "This repo",
      keys: ["git.verify_signatures"],
      more: ["git.branch", "git.worktree", "stack.test", "ci.none", "route.domain"],
    },
  ],
  tend: [
    {
      label: "Pull requests",
      keys: ["tend.daemon", "tend.watch", "tend.label", "watch.events", "watch.every", "watch.max"],
    },
  ],
  serve: [
    { label: "Auto", keys: ["auto.enabled", "auto.agent", "auto.model", "auto.merge", "auto.retry_stronger"] },
    {
      label: "Where work comes from",
      keys: [
        "auto.sources",
        "auto.mode",
        "auto.label",
        "auto.statuses",
        "auto.spec_statuses",
        "auto.spec_review_status",
        "auto.every",
      ],
      more: ["auto.model_prefix", "auto.speed_prefix"],
    },
    {
      label: "Limits",
      keys: ["auto.max_per_day", "auto.max_cost_per_day", "auto.hours", "auto.session_hours"],
      more: ["schedule.grace"],
    },
    { label: "Sandbox", keys: ["auto.sandbox", "auto.sandbox_domains"], more: ["auto.sandbox_weaker_net"] },
  ],
  notifications: [
    {
      label: "What they tell you",
      keys: ["notify.kinds", "notify.style", "notify.telegram.chat", "connect.push.kinds"],
    },
  ],
  channels: ["telegram", "slack", "discord"].map((a) => ({
    label: a[0].toUpperCase() + a.slice(1) + " alerts",
    keys: ["channel", "notify", "chat", "kinds", "users"].map((k) => `connect.${a}.${k}`),
  })),
  advanced: [
    {
      label: "Smithy in the background",
      keys: ["daemon.mode", "daemon.linger"],
      more: ["daemon.port", "daemon.socket"],
    },
    {
      label: "Remote access",
      keys: [
        "daemon.listen",
        "daemon.allow",
        "remote.tailnet",
        "remote.tailnet_name",
        "remote.tailnet_tags",
        "remote.tailnet_ephemeral",
        "remote.tailnet_control_url",
      ],
    },
    { label: "Web and security", keys: ["daemon.trusted_proxies", "daemon.origins"] },
    { label: "GitHub webhooks", keys: ["webhooks.github_forward"], more: ["webhooks.github_events"] },
    {
      label: "Guard",
      keys: ["guard.enabled", "guard.fetch_allow", "guard.fetch_block"],
      more: ["guard.block", "guard.allow"],
    },
    { label: "Usage scripts", keys: [], more: ["usage.interval", "usage.timeout"] },
  ],
};

// OWN are keys a panel already edits (the theme tiles, the movement switches, the default agent, the
// session kit, the Skills page, the sounds, the desktop app's daemon switch, Storage's worktree switch) or
// that smithy keeps for itself (whether it already offered to tend): no row.
const OWN = [
  "ui.sounds",
  "ui.sounds_needs",
  "ui.sounds_done",
  "ui.sounds_failed",
  "ui.sounds_bot",
  "ui.sounds_volume",
  "tend.offered",
  "you.name",
  "you.language",
  "you.talk",
  "you.words",
  "you.work",
  "you.accounts",
  "you.asked",
  "people",
  "kit.skills_off",
  "ui.theme",
  "ui.home_art",
  "ui.home_art_vis",
  "ui.transparency",
  "ui.transparency_level",
  "ui.reduce_motion",
  "auto.paused",
  "session.agent",
  "kit.mcp",
  "kit.skills",
  "client.local_daemon",
  "git.worktree_auto_remove",
];
const GROUPS: Record<string, string> = {
  You: "you",
  Appearance: "appearance",
  Agent: "sessions",
  Models: "models",
  Workflow: "workflow",
  Tend: "tend",
  Serve: "serve",
  Notify: "notifications",
  Servers: "advanced",
};

const own = (r: SettingRow) => !r.key.startsWith("roles.") && !r.key.startsWith("provider.") && !OWN.includes(r.key);

export const groupOf = (r: SettingRow) => r.group || "Advanced";

// placeOf is where a config key is edited, "" when a panel of its own edits it.
export function placeOf(r: SettingRow): { sec: string; part: string; more: boolean } | null {
  if (!own(r)) return null;
  for (const [s, parts] of Object.entries(PARTS))
    for (const p of parts) {
      if (p.keys.includes(r.key)) return { sec: s, part: p.label, more: false };
      if (p.more?.includes(r.key)) return { sec: s, part: p.label, more: true };
    }
  return { sec: GROUPS[groupOf(r)] ?? "advanced", part: "More", more: false };
}

// shown leaves out the tailnet node's settings while the node is off.
const shown = (r: SettingRow, rows: SettingRow[]) =>
  !r.key.startsWith("remote.tailnet_") || rows.find((x) => x.key === "remote.tailnet")?.value === "on";

export type Boxed = { label: string; rows: SettingRow[]; more: SettingRow[] };

// partsOf is a section's rows under its boxes, in the order PARTS names them.
export function partsOf(id: string, rows: SettingRow[]): Boxed[] {
  const out: Boxed[] = [...(PARTS[id] ?? []), { label: "More", keys: [] }].map((p) => ({
    label: p.label,
    rows: [],
    more: [],
  }));
  const spec = PARTS[id] ?? [];
  for (const r of rows) {
    const at = placeOf(r);
    if (at?.sec !== id || !shown(r, rows)) continue;
    const b = out.find((x) => x.label === at.part)!;
    (at.more ? b.more : b.rows).push(r);
  }
  for (const [i, p] of spec.entries()) {
    const order = [...p.keys, ...(p.more ?? [])];
    for (const l of [out[i].rows, out[i].more]) l.sort((a, b) => order.indexOf(a.key) - order.indexOf(b.key));
  }
  return out.filter((x) => x.rows.length || x.more.length);
}

// titleOf is how a row reads: the daemon's label (the TUI's too), else the key.
export const titleOf = (r: SettingRow) => r.label || r.key;
export const rowId = (key: string) => "s-" + key.replace(/\W/g, "-");

// matchesRow is the settings search: the label, the key or the meaning, ignoring case.
export function matchesRow(r: SettingRow, q: string): boolean {
  const t = q.trim().toLowerCase();
  return !t || [r.label, r.key, r.meaning].some((x) => x?.toLowerCase().includes(t));
}

export type Found = { sec: string; id: string; t: string; d: string; more?: boolean };

// PANELS are the settings that are not one config key each, for the search.
const found = (sec: string, id: string, t: string, d: string): Found => ({ sec, id, t, d });
export const PANELS: Found[] = [
  found("you", "set-name", "Your name", "What smithy and your bots call you."),
  found("you", "set-language", "Answer me in", "The language you are answered in."),
  found("you", "set-work", "What you work on", "What smithy should know of your work."),
  found("you", "set-talk", "How to talk to you", "Tone and style: short, warm, explaining or challenging."),
  found("you", "set-people", "People in your channels", "Your chat accounts, and what smithy knows of others."),
  found("you", "set-forget", "Your data", "Delete your name and the rest."),
  found("appearance", "set-mode", "Light or dark", "Mode: system, light or dark."),
  found("appearance", "set-theme", "Colours", "The colour theme, shared with the terminal."),
  found("appearance", "set-home", "Behind the home", "Background: glow, painting, lines or none."),
  found("appearance", "set-forge", "The forge", "Fire at both sides of a chat while someone works."),
  found("appearance", "set-faces", "Faces move", "When they greet you, work or finish."),
  found("appearance", "set-still", "Reduce motion", "No movement, the same states."),
  found("appearance", "set-glass", "Translucent window", "Transparency in the desktop app."),
  found("servers", "set-servers", "Servers", "Switch, rename, remove or make a server the default."),
  found("servers", "set-add-server", "Add a server", "A join string, an address or a machine on your tailnet."),
  found("servers", "set-local", "Start smithy when the app opens", "Desktop app: the local daemon."),
  found("agents", "set-agents", "Agents", "Install, set a key and pick the agent new sessions start with."),
  found("models", "set-roster", "Models in order", "Levels, roles and fallbacks of each model."),
  found("models", "set-roles", "Roles", "What each role is for and what it may call."),
  found("models", "set-limits", "Spawn depth and running agents", "Limits of agents inside agents."),
  found("models", "set-providers", "Your own providers", "Custom OpenAI or Anthropic compatible services."),
  found("kit", "set-mcp", "smithy MCP server", "Smithy's own tools for every agent."),
  found("kit", "set-skills", "Skills for every agent", "Smithy hands them to agents that do not have them."),
  found("kit", "set-harnesses", "Installed in each agent", "Install or update smithy skills."),
  found("keys", "set-keys", "API keys", "Store, replace or remove a key."),
  found("channels", "set-channels", "Chat channels", "Telegram, Slack and Discord: add, test, who answers."),
  found("channels", "set-bots", "Channel bots", "Replace or remove a bot's token."),
  found("notifications", "set-device", "Notify this device", "Browser and desktop notifications."),
  found("notifications", "set-sounds", "Sounds", "Which moments make a sound, and how loud."),
  found("devices", "set-devices", "Paired devices", "Revoke a phone or a computer."),
  found("devices", "set-pair", "Pair a device", "Full access or read only, with a QR code."),
  found("advanced", "set-hosts", "Suggested sites", "Sites the guard may let agents open."),
  found("storage", "set-disk", "Disk use", "Sessions, database, logs and caches."),
  found("storage", "set-worktrees", "Worktrees", "Delete worktrees, or delete them after the merge."),
  found("doctor", "set-doctor", "Doctor", "Run the checks again."),
];

export function search(q: string, rows: SettingRow[]): Found[] {
  const t = q.trim().toLowerCase();
  if (!t) return [];
  const keys = rows.flatMap((r) => {
    const at = placeOf(r);
    return at && shown(r, rows) && matchesRow(r, t)
      ? [{ sec: at.sec, id: rowId(r.key), t: titleOf(r), d: plainHelp(r.key) ?? r.meaning, more: at.more }]
      : [];
  });
  return [...PANELS.filter((x) => (x.t + " " + x.d).toLowerCase().includes(t)), ...keys];
}

const KINDS = [
  "pr_ready",
  "blocked",
  "stuck",
  "decision",
  "orchestrator_failed",
  "serve_down",
  "cap_reached",
  "limited",
  "spec_written",
  "spec_failed",
];
// VOCAB are the list keys whose entries come from a fixed set.
export function vocabOf(key: string): string[] | undefined {
  if (key === "notify.kinds" || /^connect\.\w+\.kinds$/.test(key)) return KINDS;
  if (key === "tend.watch") return ["prs", "issues", "actions", "base", "alerts", "all"];
  if (key === "auto.sources") return ["github", "linear", "board"];
  if (key === "linear.states") return ["triage", "backlog", "unstarted", "started", "completed", "canceled"];
  if (key === "watch.events")
    return ["checks", "merged", "closed", "conflict", "review", "comment", "push", "new", "updated"];
  return undefined;
}

export type SettingControl = Control | "agent" | "model" | "multi" | "free" | "ctxlimit" | "ctxmap";

// controlFor picks the editor: a fixed value is a toggle, select or multi-select, never free text.
export function controlFor(r: SettingRow): SettingControl {
  if (r.secret) return "secret";
  if (r.key === "session.agent" || r.key === "auto.agent") return "agent";
  if (r.key === "session.model") return "model";
  if (r.key === "context.limit") return "ctxlimit";
  if (r.key === "context.limit_providers" || r.key === "context.limit_models") return "ctxmap";
  if (vocabOf(r.key)) return "multi";
  if (freeOf(r.key)) return "free";
  return controlOf(r);
}

// PLAIN is a setting's help as one plain sentence; the daemon's own text names keys and formats (it stays the row's tooltip).
const PLAIN: Record<string, string> = {
  "ui.voice": "The voice that reads answers aloud.",
  "ui.images": "On hover: a small mark that opens the picture. Shown: the picture itself, in the chat.",
  "tend.daemon":
    "What smithy does with a batch's open pull requests: nothing, show how they are, or also fix what breaks. It never merges them.",
  "tend.watch": "What an agent follows in a repo when you ask it to tend and watch.",
  "tend.label": "Issues with this label may be taken as new work while tending.",
  "watch.events": "What on GitHub wakes an agent that waits for it.",
  "watch.every": "Seconds between two looks at GitHub.",
  "watch.max": "Minutes an agent waits before it comes back without news.",
  "git.verify_signatures":
    "Whether new commits are signed, checked when your branch catches up with GitHub. Warn names the ones that are not; Require also stops there.",
  "notify.kinds": "Which events send a message. Pick the ones you want to hear about.",
  "notify.style": "How a Telegram message looks: with an icon per line, or plain text.",
  "notify.telegram.chat": "The Telegram chat that gets alerts. Leave empty for no Telegram alerts.",
  "connect.telegram.notify":
    "The Telegram group for alerts, with a topic per session. Leave empty to use the Telegram chat in Notifications.",
  "connect.telegram.chat":
    "The Telegram group where you can start and steer sessions by message. Leave empty to turn it off.",
  "connect.telegram.kinds": "Which events go to Telegram. Leave empty to use the ones chosen in Notifications.",
  "connect.telegram.users": "Who may answer from Telegram, by user id. Leave empty and Telegram only receives.",
  "connect.slack.notify":
    "The Slack channel for alerts, with a thread per session. Leave empty to use the Slack channel above.",
  "connect.slack.chat":
    "The Slack channel where you can start and steer sessions by message. Leave empty to turn it off.",
  "connect.slack.channel":
    "The Slack channel smithy posts in, with a thread per session. Leave empty to turn Slack off.",
  "connect.slack.kinds": "Which events go to Slack. Leave empty to use the ones chosen in Notifications.",
  "connect.slack.users": "Who may answer from Slack, by user id. Leave empty and Slack only receives.",
  "connect.discord.notify":
    "The Discord channel for alerts, with a thread per session. Leave empty to use the Discord channel above.",
  "connect.discord.chat":
    "The Discord channel where you can start and steer sessions by message. Leave empty to turn it off.",
  "connect.discord.channel":
    "The Discord channel smithy posts in, with a thread per session. Leave empty to turn Discord off.",
  "connect.discord.kinds": "Which events go to Discord. Leave empty to use the ones chosen in Notifications.",
  "connect.discord.users": "Who may answer from Discord, by user id. Leave empty and Discord only receives.",
  "tasks.location": "Where specs and task lists are kept: in the repo, on this machine only, or on the board.",
  "tasks.commit": "Whether specs and task lists are committed with the code or kept out of git.",
  "tasks.ignore":
    "How task lists kept out of git stay out: a committed .gitignore line or this clone's own exclude file.",
  "git.branch": "Placeholders: {type}, {key}, {slug}.",
  "git.worktree": "Placeholders: {parent}, {repo}, {branch}.",
  "warden.merge": "Whether green batch PRs merge on their own, are listed for you, or you are asked each time.",
  "warden.cleanup": "Whether finished workers, worktrees and branches go away on their own or after you say so.",
  "warden.max": "Caps how many workers run at once, and so the token cost.",
  "warden.mode": "How thoroughly each worker checks its change before the PR.",
  "warden.stuck_minutes": "Minutes without a sign of life before a worker is marked stuck.",
  "stack.test": "Used when smithy cannot tell this repo's test command on its own.",
  "ci.none": "For a repo without CI: a fresh passing local test run on the PR's commit stands in for checks.",
  "route.domain": "Your product's own words that sound risky but are not, such as secret in a secret scanner.",
  "board.linear_sync": "Board items take their title, text, priority and labels from Linear.",
  "linear.key_env": "The environment variable that holds your Linear API key, never the key itself.",
  "linear.team": "The Linear teams smithy may take work from. Required for Linear.",
  "linear.project": "Only issues in these projects.",
  "linear.milestone": "Only issues in this milestone.",
  "linear.cycle": "Only issues in this cycle: current, or its number.",
  "linear.initiative": "Only issues whose project is in this initiative.",
  "linear.states": "Which Linear states count as new work.",
  "daemon.mode":
    "How long the background daemon lives: with its windows, a while after the last one closes, or always.",
  "daemon.linger": "How long the daemon stays after the last window closes, such as 5m or 1h.",
  "daemon.port": "The port the daemon listens on, on this machine only.",
  "daemon.socket": "Also listen on a private Unix socket in the smithy home.",
  "daemon.listen": "This machine's Tailscale address and port, so your other devices can reach it.",
  "daemon.allow": "The Tailscale logins that may use this daemon. Empty: only you.",
  "remote.tailnet": "Run smithy's own Tailscale node, no Tailscale app needed.",
  "remote.tailnet_name": "The node's name on your tailnet. Empty: smithy and this computer's name.",
  "remote.tailnet_tags": "Tags the node advertises, such as tag:server.",
  "remote.tailnet_ephemeral": "Remove the node from your tailnet soon after it goes offline.",
  "remote.tailnet_control_url": "Another coordination server, such as Headscale. Empty: Tailscale's.",
  "daemon.trusted_proxies": "Addresses of reverse proxies in front of the daemon whose client address is believed.",
  "daemon.origins": "Web pages on other addresses that may use this daemon, such as https://smithy.example.com.",
  "webhooks.github_forward":
    "Repositories (owner/repo) whose GitHub events reach smithy at once, instead of by polling.",
  "webhooks.github_events": "Which GitHub events are forwarded.",
  "guard.enabled": "Ask before an agent runs a command that looks dangerous.",
  "guard.fetch_allow": "Sites agents fetch from without asking, such as *.github.com.",
  "guard.fetch_block": "Sites agents ask before fetching from.",
  "guard.block": "More command patterns to ask about, one per line.",
  "guard.allow": "Command patterns never asked about, one per line.",
  "usage.interval": "Minutes between two runs of a usage script.",
  "usage.timeout": "Seconds a usage script may run before it is stopped.",
  "auto.enabled": "Serve polls its sources and launches work only while this is on.",
  "auto.sources": "Where serve looks for issues.",
  "auto.mode": "Only issues with the opt-in label or status, or every issue that passes the filters.",
  "auto.label": "The label that opts an issue in.",
  "auto.statuses":
    "Linear statuses that opt an issue in without the label, such as Approved. Separate names with commas. Empty: off.",
  "auto.spec_statuses":
    "Statuses where an agent writes a spec in the issue instead of building it, such as Accepted. Move it to an opt-in status to build. Empty: off.",
  "auto.spec_review_status": "Where an issue goes once its spec is written, such as Spec in review. Empty: it stays.",
  "auto.every": "Seconds between two looks at each source.",
  "auto.model_prefix": "Label prefix that picks the worker tier, as in model:cheap.",
  "auto.speed_prefix": "Label prefix that picks the check speed, as in speed:fast.",
  "auto.agent": "The agent that runs serve's orchestrator. Default: the one smithy finds.",
  "auto.model":
    "The model that builds, as in codex:gpt-5.5. It wins over the roster. Empty: the roster or the task's tier picks.",
  "auto.merge":
    "Who merges what serve builds. Only the last choice lets a chat's bot merge its own pull requests into the default branch.",
  "auto.retry_stronger": "A blocked issue goes back to the queue once, on the next stronger model.",
  "auto.max_per_day": "Issues launched a day at most, 50 to 200; the rest wait in the queue. 0: no daily limit.",
  "auto.max_cost_per_day": "Dollars a day at most; at the cap serve starts nothing new until tomorrow. Empty: no cap.",
  "auto.hours": "A time window such as 22:00-07:00. Empty: any time.",
  "auto.session_hours": "Hours an orchestrator session may run; its workers keep going.",
  "schedule.grace": "Minutes a run missed while the daemon was down may still start late.",
  "auto.sandbox": "Run unattended workers inside the system's sandbox; a worker whose sandbox fails does not start.",
  "auto.sandbox_domains": "More sites a sandboxed worker may reach, besides GitHub and the model APIs.",
  "auto.sandbox_weaker_net": "On macOS, lets gh and other Go tools check certificates inside the sandbox.",
  "agent.effort": "How hard every agent smithy starts thinks.",
  "agent.permissions": "Everything: agents run any command without asking. For a container or machine of their own.",
  "agent.timeout": "Minutes before a headless agent is stopped. 0: no limit.",
  "ask.timeout": "Minutes smithy waits for your answer to a decision before it picks. 0: wait for you.",
  "agent.code_mode": "API agents may also run small sandboxed JavaScript programs.",
  "session.max": "Sessions working at once, 20 to 100; more wait in line and start as others finish.",
  "session.goal_max_turns": "Turns a session takes on its own toward a goal before it hands back to you.",
  "session.goal_max_cost": "Dollars a goal may spend before it stops. 0: no cap.",
  "session.auto_compact": "Summarize older messages when the context fills up; the full transcript is kept.",
  "session.auto_compact_percent":
    "How full the context gets before it is summarized. With auto-compaction off, a safety net compacts at 95%.",
  "session.idle_compact": "Summarize a conversation nobody wrote in for this long.",
  "context.limit": "Cap the context window of every model. A cap above a model's own window changes nothing.",
  "context.limit_providers": "Cap the context window per agent or provider; overrides the cap for all models.",
  "context.limit_models": "Cap the context window per model; overrides the provider and all-models caps.",
  "sessions.auto_archive": "Archive sessions nobody used for this long. They stay searchable.",
  "shell.background_after": "How long a !command runs in the chat before it moves to a background task.",
  "files.show_sensitive": "The file explorer also shows the content of secret files such as .env.",
  "session.model": "The model new sessions start with. Empty: the agent's own default.",
  "btw.model": "The model side questions (/btw) run on.",
  "warden.worker_model": "Which model batch workers use: picked per task, the session's, or one model for all.",
  "pool.order": "The agents a pool run tries, in order, such as claude,codex.",
  "decide.enabled": "Ask the decision model before small choices; turns off after three failed calls.",
  "decide.model": "The decision model's id. Set it with its endpoint to turn decisions on.",
  "decide.url": "The decision model's endpoint.",
  "decide.key_env": "The environment variable that holds its key. Empty for a local model.",
  "decide.timeout": "Milliseconds before a decision call is dropped.",
  "connect.push.kinds":
    "Which events reach browsers that turned on Notify this device. Leave empty to use the events chosen above.",
};

// plainHelp is a setting's help in plain words, or undefined to show the daemon's own text.
export const plainHelp = (key: string): string | undefined => PLAIN[key];

// help is a row's description. A toggle's config text says what "true" does ("true shows ..."); its
// row says what the on state does, in one sentence, and the toggle itself shows the default.
export function help(meaning: string, toggle: boolean): string {
  if (!toggle) return sentence(meaning);
  const off = /^false(?: skips |: driven CLIs don't get )(.+?)\s*(?:\(|;|$)/.exec(meaning);
  if (off) return (meaning.startsWith("false:") ? "Gives driven CLIs " : "Plays ") + off[1] + ".";
  const on = /^true\s+(.+?)\s*(?:;|$)/.exec(meaning);
  return on ? on[1][0].toUpperCase() + on[1].slice(1).replace(/\s*\([^)]*\)\s*$/, "") + "." : sentence(meaning);
}

// sentence writes the daemon's text (lower case, no full stop) as a sentence.
const sentence = (t: string) => (t ? t[0].toUpperCase() + t.slice(1) + (/[.!?:…)]$/.test(t) ? "" : ".") : t);

// testLine is a "Send test" result line in plain words; the daemon's no-connector error names keys.
export const testLine = (l: string): string =>
  /no chat connector is set up/i.test(l) ? "No channel is set up yet: add one first." : l;

// "Show advanced" is remembered on this device, for every page.
const ADV = "smithy.settings.advanced";
export function advancedShown(store: Store | null = local()): boolean {
  try {
    return store?.getItem(ADV) === "1";
  } catch {
    return false;
  }
}
export function showAdvanced(on: boolean, store: Store | null = local()) {
  try {
    store?.setItem(ADV, on ? "1" : "0");
  } catch {
    /* private mode: the disclosure starts closed */
  }
}
