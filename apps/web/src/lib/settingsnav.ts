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
  sec("This device", "appearance", "Appearance", "palette", "How smithy looks, here and in the terminal."),
  sec("This device", "notifications", "Notifications", "bell", "What smithy tells you about, and how."),
  sec("Agents and models", "agents", "Agents", "terminal", "The programs that do the work."),
  sec("Agents and models", "models", "Models", "users", "Which model does what, and who takes over at a limit."),
  sec(
    "Agents and models",
    "sessions",
    "Sessions",
    "chat",
    "How hard agents think, how long they run and what they remember.",
  ),
  sec("Agents and models", "safety", "Safety", "lock", "What agents may do without asking you."),
  sec("Agents and models", "kit", "Session kit", "spark", "The tools and skills every agent gets."),
  sec("Agents and models", "keys", "Keys", "key", "Kept on the daemon's machine and never shown in full again."),
  sec("Automation", "workflow", "Workflow", "board", "How an idea becomes a merged change."),
  sec("Automation", "tend", "Tend", "pulse", "Smithy watches your open pull requests and fixes what breaks."),
  sec("Automation", "serve", "Serve", "play", "Work smithy takes from your issues and does without you."),
  sec("Connections", "channels", "Channels", "chat", "Where your bots talk on Telegram, Slack and Discord."),
  sec("Connections", "servers", "Servers", "server", "The machines where smithy runs, and how to move between them."),
  sec(
    "Connections",
    "devices",
    "Devices",
    "phone",
    "Who can open this smithy: this browser, your phone, your other computers.",
  ),
  sec("System", "advanced", "Advanced", "settings", "How smithy runs on its machine."),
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
  prompt: "sessions",
  guard: "safety",
  permissions: "safety",
  remote: "devices",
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
// `about` says what the box is for. `fold` is what a box says while nothing in it is set, for the ones
// most people never need; `old` boxes show only once something in them is set, because another page
// does the same better. A key no box names (one a newer daemon adds) sits under More in its group's section.
export type Part = { label: string; keys: string[]; more?: string[]; about?: string; fold?: string; old?: boolean };
export const PARTS: Record<string, Part[]> = {
  appearance: [
    { label: "Reading aloud", keys: ["ui.voice"] },
    { label: "In the terminal", keys: ["ui.agent_tabs", "ui.images", "ui.splash"], about: "Changes nothing here" },
  ],
  models: [
    { label: "For new work", keys: ["session.model", "warden.worker_model", "btw.model"] },
    {
      label: "Decision model",
      about: "A small model for small choices",
      fold: "Not in use. A small, fast model can settle the small choices so your agents ask less.",
      keys: ["decide.enabled", "decide.model", "decide.url", "decide.key_env", "decide.timeout"],
    },
    { label: "Account pool", keys: [], more: ["pool.order"] },
  ],
  sessions: [
    {
      label: "How it works",
      keys: ["agent.effort", "ask.timeout", "agent.timeout", "session.max"],
      more: ["agent.code_mode", "shell.background_after"],
    },
    {
      label: "Goals",
      about: "A session that goes on by itself until it gets there",
      keys: ["session.goal_max_turns", "session.goal_max_cost"],
    },
    {
      label: "Long conversations",
      keys: ["session.auto_compact", "session.auto_compact_percent", "session.idle_compact", "context.limit"],
      more: ["context.limit_providers", "context.limit_models"],
    },
    { label: "Old sessions", keys: ["sessions.auto_archive"] },
  ],
  safety: [
    {
      label: "On this machine",
      keys: ["agent.permissions", "guard.enabled", "files.show_sensitive"],
      more: ["guard.block", "guard.allow"],
    },
    { label: "On the web", keys: ["guard.fetch_allow", "guard.fetch_block"] },
    {
      label: "Work without you",
      keys: ["auto.sandbox", "auto.sandbox_domains"],
      more: ["auto.sandbox_weaker_net"],
    },
  ],
  workflow: [
    {
      label: "Task lists",
      about: "What a plan is broken into",
      keys: ["tasks.location", "tasks.commit", "tasks.ignore"],
    },
    {
      label: "Batches",
      about: "Several tasks built side by side",
      keys: ["warden.merge", "warden.cleanup", "warden.max", "warden.mode"],
      more: ["warden.stuck_minutes"],
    },
    {
      label: "Linear",
      fold: "Not in use. Smithy can take work from Linear and keep the board in step with it.",
      keys: [
        "linear.team",
        "board.linear_sync",
        "linear.states",
        "linear.project",
        "linear.milestone",
        "linear.cycle",
        "linear.initiative",
        "linear.key_env",
      ],
    },
    {
      label: "Git",
      about: "For every repo",
      keys: ["git.verify_signatures"],
      more: ["git.branch", "git.worktree", "ci.none", "route.domain"],
    },
  ],
  tend: [
    { label: "In the background", keys: ["tend.daemon"] },
    { label: "When you ask an agent to tend", keys: ["tend.watch", "tend.label"] },
    { label: "Waiting for GitHub", keys: [], more: ["watch.events", "watch.every", "watch.max"] },
  ],
  serve: [
    { label: "Auto mode", keys: ["auto.enabled"] },
    { label: "Who does it", keys: ["auto.agent", "auto.model", "auto.merge"], more: ["auto.retry_stronger"] },
    {
      label: "Where work comes from",
      keys: ["auto.sources", "auto.mode", "auto.label", "auto.statuses"],
      more: ["auto.every", "auto.model_prefix", "auto.speed_prefix"],
    },
    {
      label: "A spec first",
      fold: "Off. An agent can write a spec in the issue first, and build it once you approve.",
      keys: ["auto.spec_statuses", "auto.spec_review_status"],
    },
    {
      label: "Limits",
      keys: ["auto.max_per_day", "auto.max_cost_per_day", "auto.hours"],
      more: ["auto.session_hours"],
    },
    { label: "Automations", keys: [], more: ["schedule.grace"] },
  ],
  notifications: [{ label: "What smithy tells you", keys: ["notify.kinds"], more: ["connect.push.kinds"] }],
  channels: ["telegram", "slack", "discord"].map((a) => ({
    label: a[0].toUpperCase() + a.slice(1) + ", older settings",
    about: "A channel above does the same",
    old: true,
    keys: [
      ...(a === "telegram" ? ["notify.telegram.chat"] : []),
      ...["channel", "notify", "chat", "kinds", "users"].map((k) => `connect.${a}.${k}`),
      ...(a === "telegram" ? ["notify.style"] : []),
    ],
  })),
  devices: [
    {
      label: "How they reach this machine",
      fold: "Not set up here. Run smithy remote on in a terminal and it does it for you.",
      keys: [
        "daemon.allow",
        "daemon.listen",
        "remote.tailnet",
        "remote.tailnet_name",
        "remote.tailnet_tags",
        "remote.tailnet_ephemeral",
        "remote.tailnet_control_url",
        "daemon.origins",
        "daemon.trusted_proxies",
      ],
    },
  ],
  advanced: [
    { label: "In the background", keys: ["daemon.mode", "daemon.linger"], more: ["daemon.port", "daemon.socket"] },
    {
      label: "GitHub webhooks",
      fold: "Not in use. GitHub can tell smithy at once what happens in a repo, instead of smithy asking now and then.",
      keys: ["webhooks.github_forward", "webhooks.github_events"],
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
  Safety: "safety",
  Workflow: "workflow",
  Tend: "tend",
  Serve: "serve",
  Notify: "notifications",
  Access: "devices",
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

// UNDER are settings that do nothing until another one has a value: they show with it.
const UNDER: [key: RegExp, parent: string, on: (v: string) => boolean][] = [
  [/^remote\.tailnet_/, "remote.tailnet", (v) => v === "on"],
  [/^auto\.sandbox_/, "auto.sandbox", (v) => v !== "off"],
  [/^daemon\.linger$/, "daemon.mode", (v) => v === "linger"],
  [/^session\.auto_compact_percent$/, "session.auto_compact", (v) => v === "true"],
  [/^tasks\.ignore$/, "tasks.commit", (v) => v !== "true"],
  [/^auto\.label$/, "auto.mode", (v) => v !== "all"],
];
function shown(r: SettingRow, rows: SettingRow[]): boolean {
  const u = UNDER.find((x) => x[0].test(r.key));
  const p = u && rows.find((x) => x.key === u[1]);
  return !p || u[2](p.value || p.default);
}

export type Boxed = Pick<Part, "label" | "about" | "fold" | "old"> & { rows: SettingRow[]; more: SettingRow[] };

// partsOf is a section's rows under its boxes, in the order PARTS names them.
export function partsOf(id: string, rows: SettingRow[]): Boxed[] {
  const spec: Part[] = [...(PARTS[id] ?? []), { label: "More", keys: [] }];
  const out = spec.map(({ label, about, fold, old }): Boxed => ({ label, about, fold, old, rows: [], more: [] }));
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

// closed says a box waits: nothing in it is set, so it is one line (fold) or is not there (old).
export const closed = (p: Boxed) => !!(p.fold || p.old) && !p.rows.some((r) => r.src !== "default" && !!r.value);

// A label ends in its unit for the terminal, "(min)"; here the unit stands beside the number.
const UNIT = / \((min|s|h|ms|%|\$|turns)\)$/;
const UNITS: Record<string, string> = { s: "sec", h: "hours", $: "$" };
export const unitOf = (r: SettingRow): string => {
  const u = UNIT.exec(r.label ?? "")?.[1] ?? "";
  return UNITS[u] ?? u;
};
// titleOf is how a row reads: the daemon's label (the TUI's too) without its unit, else the key.
export const titleOf = (r: SettingRow) => r.label?.replace(UNIT, "") || r.key;
export const rowId = (key: string) => "s-" + key.replace(/\W/g, "-");

// stepNum is one press of + or -: by ten over 60, never outside the limits. Below min there is only 0,
// and only when it counts (zero: "no limit").
export function stepNum(n: number, d: 1 | -1, min = 0, max = Infinity, zero = false): number {
  const to = n + d * (n > 60 || (n === 60 && d > 0) ? 10 : 1);
  if (to < min) return zero && d < 0 ? 0 : min;
  return Math.min(max, to);
}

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
  found("sessions", "set-prompt", "System prompt", "What smithy tells every agent about itself."),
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
  found("devices", "set-signout", "Sign out", "This browser stays signed in until you do."),
  found("devices", "set-devices", "Paired devices", "Revoke a phone or a computer."),
  found("devices", "set-pair", "Pair a device", "Full access or read only, with a QR code."),
  found("safety", "set-hosts", "Suggested sites", "Sites the guard may let agents open."),
  found("storage", "set-disk", "Disk use", "Sessions, database, logs and caches."),
  found("storage", "set-worktrees", "Worktrees", "Delete worktrees, or delete them after the merge."),
  found("doctor", "set-doctor", "Doctor", "Run the checks again."),
];

export function search(q: string, rows: SettingRow[]): Found[] {
  const t = q.trim().toLowerCase();
  if (!t) return [];
  const waits = new Set(SECTIONS.flatMap((x) => partsOf(x.id, rows).filter(closed)).flatMap((p) => p.rows));
  const keys = rows.flatMap((r) => {
    const at = placeOf(r);
    return at && shown(r, rows) && matchesRow(r, t)
      ? [
          {
            sec: at.sec,
            id: rowId(r.key),
            t: titleOf(r),
            d: plainHelp(r.key) ?? r.meaning,
            more: at.more || waits.has(r),
          },
        ]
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
  "pr_merged",
  "ci_red",
  "report",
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
  "ui.voice": "The voice that reads answers aloud on this device.",
  "ui.agent_tabs": "Your open sessions as tabs over the chat, instead of a list you open.",
  "ui.splash": "The short animation when smithy opens.",
  "ui.images": "On hover: a small mark that opens the picture. Shown: the picture itself, in the chat.",
  "tend.daemon":
    "What smithy does with a batch's open pull requests: nothing, show how they are, or also fix what breaks. It never merges them.",
  "tend.watch": "What an agent keeps an eye on in a repo when you type /tend watch.",
  "tend.label": "Issues with this label may become new work.",
  "watch.events": "What on GitHub wakes an agent that waits there.",
  "watch.every": "How often it looks.",
  "watch.max": "Then the agent comes back without news.",
  "git.verify_signatures":
    "Whether new commits are signed, checked when your branch catches up with GitHub. Warn names the ones that are not; Require also stops there.",
  "notify.kinds": "Which events send a message. Pick the ones you want to hear about.",
  "notify.style": "How an alert to the Telegram chat above looks. Channels do not use it.",
  "notify.telegram.chat": "The Telegram chat that gets alerts. Leave empty for none.",
  "connect.telegram.notify":
    "The Telegram group for alerts, with a topic per session. Leave empty to use the Telegram chat above.",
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
  "warden.merge": "What happens to a batch's pull requests once their checks pass.",
  "warden.cleanup": "Whether finished workers, worktrees and branches go away on their own or after you say so.",
  "warden.max": "More is faster and spends your limits faster.",
  "warden.mode": "How thorough the check of the whole batch is before its pull requests.",
  "warden.stuck_minutes": "Without a sign of life from it.",
  "ci.none":
    "In every repo, a passing test run on this machine counts as green instead of the checks on GitHub. For one repo only, run smithy config set --repo ci.none true there.",
  "route.domain":
    "Your product's own words that sound risky but are not, such as secret in a secret scanner. They then do not send a task to a stronger model.",
  "board.linear_sync": "Board items take their title, text, priority and labels from Linear.",
  "linear.key_env": "The environment variable that holds your Linear API key, never the key itself.",
  "linear.team": "The Linear teams smithy may take work from. Required for Linear.",
  "linear.project": "Only issues in these projects.",
  "linear.milestone": "Only issues in this milestone.",
  "linear.cycle": "Only issues in this cycle: current, or its number.",
  "linear.initiative": "Only issues whose project is in this initiative.",
  "linear.states": "Which Linear states count as new work.",
  "daemon.mode":
    "How long smithy stays on once you close it. Schedules, chat channels and webhooks only work while it runs.",
  "daemon.linger": "Such as 5m or 1h. Running work always finishes first.",
  "daemon.port": "The port the daemon listens on, on this machine only.",
  "daemon.socket": "Also listen on a private Unix socket in the smithy home.",
  "daemon.listen": "This machine's Tailscale address and port, so your other devices can reach it.",
  "daemon.allow": "Tailscale logins that may open this smithy without pairing. Empty: only paired devices.",
  "remote.tailnet": "Run smithy's own Tailscale node, no Tailscale app needed.",
  "remote.tailnet_name": "The node's name on your tailnet. Empty: smithy and this computer's name.",
  "remote.tailnet_tags": "Tags the node advertises, such as tag:server.",
  "remote.tailnet_ephemeral": "Remove the node from your tailnet soon after it goes offline.",
  "remote.tailnet_control_url": "Another coordination server, such as Headscale. Empty: Tailscale's.",
  "daemon.trusted_proxies": "Addresses of reverse proxies in front of the daemon whose client address is believed.",
  "daemon.origins": "Web pages on other addresses that may use this daemon, such as https://smithy.example.com.",
  "webhooks.github_forward": "Written as owner/repo.",
  "webhooks.github_events": "Which GitHub events are forwarded.",
  "guard.enabled":
    "Wiping a disk or your home folder, a hard git reset, a forced push to main and the like wait for your answer.",
  "guard.fetch_allow": "Sites agents fetch from without asking, such as *.github.com.",
  "guard.fetch_block": "Sites agents ask before fetching from.",
  "guard.block": "Patterns, one per line, besides the ones smithy knows.",
  "guard.allow": "Patterns, one per line.",
  "usage.interval": "Your own scripts that say how much of a plan is left.",
  "usage.timeout": "Then it is stopped.",
  "auto.enabled": "Smithy looks for issues and starts to work on them on its own. Off, it does nothing until you ask.",
  "auto.sources": "Where smithy looks for issues.",
  "auto.mode": "Only the ones with your label or status, or every open issue it finds.",
  "auto.label": "Put this label on an issue to hand it over.",
  "auto.statuses":
    "Linear statuses that opt an issue in without the label, such as Approved. Separate names with commas. Empty: off.",
  "auto.spec_statuses":
    "Statuses where an agent writes a spec in the issue instead of building it, such as Accepted. Move it to an opt-in status to build. Empty: off.",
  "auto.spec_review_status": "Where an issue goes once its spec is written, such as Spec in review. Empty: it stays.",
  "auto.every": "How often it looks in each place.",
  "auto.model_prefix": "Label prefix that picks the worker tier, as in model:cheap.",
  "auto.speed_prefix": "Label prefix that picks the check speed, as in speed:fast.",
  "auto.agent": "It splits the work and hands it out. Default: the first one that is ready.",
  "auto.model": "The model that builds, as in codex:gpt-5.5. It wins over your list in Models. Empty: Models decides.",
  "auto.merge":
    "Only the last choice merges into the default branch, and lets a bot in a chat merge its own pull requests there.",
  "auto.retry_stronger": "A blocked issue goes back to the queue once, on the next stronger model.",
  "auto.max_per_day": "Issues launched a day at most, 50 to 200; the rest wait in the queue. 0: no daily limit.",
  "auto.max_cost_per_day": "Dollars a day at most; then nothing new starts until tomorrow. Empty: no cap.",
  "auto.hours": "A time window such as 22:00-07:00. Empty: any time.",
  "auto.session_hours": "The agents it started keep going.",
  "schedule.grace": "A run missed while smithy was off starts late, if it is not later than this.",
  "auto.sandbox":
    "The system itself then keeps an agent inside its folder. If the sandbox fails, the work does not start.",
  "auto.sandbox_domains": "Besides GitHub and the model APIs.",
  "auto.sandbox_weaker_net": "On macOS, lets gh and other Go tools check certificates inside the sandbox.",
  "agent.effort": "How hard agents think. Low is faster and cheaper.",
  "agent.permissions":
    "Its own default: each agent asks as it does outside smithy. Everything: it never asks, for a machine or container of its own.",
  "agent.timeout": "For agents that work in the background. 0: no limit.",
  "ask.timeout": "Then another agent picks for you. 0: always wait for you.",
  "agent.code_mode": "Agents that run on an API key may call their tools from small sandboxed programs. Experimental.",
  "session.max": "From 20 to 100. More wait in line and start as others finish.",
  "session.goal_max_turns": "Then it hands back to you.",
  "session.goal_max_cost": "Only what the agent reports counts. 0: no cap.",
  "session.auto_compact":
    "Older messages become a summary before the model runs out of room. You still see all of them. Off, it happens only at 95%.",
  "session.auto_compact_percent": "How full the model's context gets first.",
  "session.idle_compact": "Coming back to it then costs less.",
  "context.limit": "How much a model keeps in mind, in tokens. Less is cheaper, and it forgets sooner.",
  "context.limit_providers": "Wins over the limit for all models.",
  "context.limit_models": "Wins over the other two.",
  "sessions.auto_archive": "Archive sessions nobody used for this long. They stay searchable.",
  "shell.background_after": "How long a !command runs in the chat before it moves to a background task.",
  "files.show_sensitive": "In the file explorer, files such as .env open like any other.",
  "session.model": "Of the agent you chose in Agents.",
  "btw.model": "A quick question beside a session, without disturbing it.",
  "warden.worker_model": "For tasks built side by side. Picked per task: easy ones go to a cheaper model.",
  "pool.order": "Such as claude,codex. For work that may run on any of your accounts (smithy pool).",
  "decide.enabled": "Turns itself off after three failed calls.",
  "decide.model": "Its id. It works once this and its endpoint are set.",
  "decide.url": "The address it answers on.",
  "decide.key_env": "The environment variable that holds its key. Empty for a local model.",
  "decide.timeout": "Milliseconds before a decision call is dropped.",
  "connect.push.kinds":
    "Which events reach browsers that turned on Notify this device. Leave empty to use the events above.",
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
