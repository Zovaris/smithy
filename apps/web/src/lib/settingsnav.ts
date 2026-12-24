// doctor, servers) around the config keys grouped by the daemon's `group`, else by key prefix.
import { controlOf, type Control, type SettingRow } from "./parity";

// The daemon's groups (config.Groups), in its order; an older daemon without `group` gets Advanced.
const ORDER = ["Appearance", "Agent", "Models", "Workflow", "Tend", "Serve", "Notify", "Servers", "Advanced"];
const PANELS = ["Appearance", "Models", "Serve", "Notify", "Servers", "Advanced"];

export const slug = (s: string) => s.toLowerCase().replace(/\W+/g, "-");

export const groupOf = (r: SettingRow) => r.group || "Advanced";

// PANELED are keys a panel already edits (the theme picker, the Serve toggle, the default agent,
// the session kit, the read-aloud voice, the desktop app's local daemon switch, Storage's worktree switch); they get no
// second row.
const PANELED = [
  "ui.theme",
  "ui.home_art",
  "ui.home_art_vis",
  "ui.transparency",
  "ui.transparency_level",
  "ui.voice",
  "auto.paused",
  "session.agent",
  "kit.mcp",
  "kit.skills",
  "client.local_daemon",
  "git.worktree_auto_remove",
];

const own = (r: SettingRow) =>
  !r.key.startsWith("roles.") && !r.key.startsWith("provider.") && !PANELED.includes(r.key);

// titleOf is how a row reads: the daemon's label (the TUI's too), else the key.
export const titleOf = (r: SettingRow) => r.label || r.key;

// matchesRow is the settings filter: the label, the key or the meaning, ignoring case.
export function matchesRow(r: SettingRow, q: string): boolean {
  const t = q.trim().toLowerCase();
  return !t || [r.label, r.key, r.meaning].some((x) => x?.toLowerCase().includes(t));
}

export type ConfigGroup = { id: string; label: string; rows: SettingRow[] };

export function configGroups(rows: SettingRow[]): ConfigGroup[] {
  const out: ConfigGroup[] = [];
  for (const r of rows.filter(own)) {
    const label = groupOf(r);
    const g = out.find((x) => x.label === label);
    if (g) g.rows.push(r);
    else out.push({ id: slug(label), label, rows: [r] });
  }
  const at = (l: string) => (ORDER.includes(l) ? ORDER.indexOf(l) : ORDER.length);
  return out.sort((a, b) => at(a.label) - at(b.label));
}

// A page with many keys shows them under a few labels, Appearance's way. A part's keys are its
// common rows; its `more` keys are the rarely changed ones, behind the page's one "Show advanced".
// A key no part names (one a newer daemon adds) sits under More.
type PartSpec = { label: string; keys: string[]; more?: string[] };
const PARTS: Record<string, PartSpec[]> = {
  appearance: [
    { label: "Window", keys: ["ui.agent_tabs"] },
    { label: "Motion", keys: ["ui.splash", "ui.reduce_motion"] },
  ],
  workflow: [
    { label: "Task lists", keys: ["tasks.location", "tasks.commit", "tasks.ignore"] },
    { label: "Branches & worktrees", keys: [], more: ["git.branch", "git.worktree"] },
    { label: "Batches", keys: ["warden.merge", "warden.cleanup", "warden.max", "warden.mode", "warden.stuck_minutes"] },
    { label: "Checks", keys: [], more: ["stack.test", "ci.none", "route.domain"] },
    {
      label: "Linear",
      keys: [
        "board.linear_sync",
        "linear.team",
        "linear.project",
        "linear.milestone",
        "linear.cycle",
        "linear.initiative",
        "linear.states",
      ],
      more: ["linear.key_env"],
    },
  ],
  advanced: [
    {
      label: "Daemon",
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
    { label: "Web & security", keys: ["daemon.trusted_proxies", "daemon.origins"] },
    { label: "GitHub webhooks", keys: ["webhooks.github_forward"], more: ["webhooks.github_events"] },
    {
      label: "Guard",
      keys: ["guard.enabled", "guard.fetch_allow", "guard.fetch_block"],
      more: ["guard.block", "guard.allow"],
    },
    { label: "Usage scripts", keys: [], more: ["usage.interval", "usage.timeout"] },
  ],
  agent: [
    {
      label: "Effort and limits",
      keys: ["agent.effort", "agent.permissions", "agent.timeout", "ask.timeout", "agent.code_mode", "session.max"],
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
  models: [
    { label: "Models", keys: ["session.model", "btw.model", "warden.worker_model"], more: ["pool.order"] },
    {
      label: "Decision model",
      keys: ["decide.enabled", "decide.model", "decide.url"],
      more: ["decide.key_env", "decide.timeout"],
    },
  ],
  serve: [
    {
      label: "Sources",
      keys: [
        "auto.enabled",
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
    { label: "Workers", keys: ["auto.agent", "auto.model", "auto.merge", "auto.retry_stronger"] },
    {
      label: "Limits",
      keys: ["auto.max_per_day", "auto.max_cost_per_day", "auto.hours", "auto.session_hours"],
      more: ["schedule.grace"],
    },
    { label: "Sandbox", keys: ["auto.sandbox", "auto.sandbox_domains"], more: ["auto.sandbox_weaker_net"] },
  ],
  notify: [
    { label: "Alerts", keys: ["notify.kinds", "notify.style", "notify.telegram.chat", "connect.push.kinds"] },
    {
      label: "Telegram",
      keys: ["connect.telegram.notify", "connect.telegram.chat", "connect.telegram.kinds", "connect.telegram.users"],
    },
    {
      label: "Slack",
      keys: [
        "connect.slack.channel",
        "connect.slack.notify",
        "connect.slack.chat",
        "connect.slack.kinds",
        "connect.slack.users",
      ],
    },
    {
      label: "Discord",
      keys: [
        "connect.discord.channel",
        "connect.discord.notify",
        "connect.discord.chat",
        "connect.discord.kinds",
        "connect.discord.users",
      ],
    },
  ],
};

// shown leaves out a deprecated key nobody set and the tailnet node's settings while it is off.
function shown(r: SettingRow, rows: SettingRow[]): boolean {
  if (r.key.startsWith("remote.tailnet_")) return rows.find((x) => x.key === "remote.tailnet")?.value === "on";
  return true;
}

export type Part = { label: string; rows: SettingRow[]; more: SettingRow[] };

// partsOf is a page's rows under its labels, or undefined for a page shown as one list.
export function partsOf(id: string, rows: SettingRow[]): Part[] | undefined {
  const spec = PARTS[id];
  if (!spec) return undefined;
  const named = spec.flatMap((p) => [...p.keys, ...(p.more ?? [])]);
  const pick = (keys: string[]) => rows.filter((r) => keys.includes(r.key) && shown(r, rows));
  return [
    ...spec.map((p) => ({ label: p.label, rows: pick(p.keys), more: pick(p.more ?? []) })),
    { label: "More", rows: rows.filter((r) => !named.includes(r.key)), more: [] },
  ];
}

export function appearanceParts(rows: SettingRow[]): { label: string; rows: SettingRow[] }[] {
  return partsOf("appearance", rows)!.map(({ label, rows }) => ({ label, rows }));
}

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

export type Section = { id: string; label: string; group?: string };

// HEADINGS put the sections under a few headings in the side list; a section not named here
// (a group a newer daemon adds) sits under System.
const HEADINGS: [string, string[]][] = [
  ["This device", ["servers"]],
  ["Agents and models", ["agents", "kit", "harnesses", "keys", "agent", "models"]],
  ["Interface", ["appearance"]],
  ["Automation", ["workflow", "tend", "serve"]],
  ["Connections", ["notify", "devices"]],
  ["System", ["advanced", "storage", "doctor"]],
];
const headingOf = (id: string) => HEADINGS.findIndex(([, ids]) => ids.includes(id));

const HEAD: Section[] = [
  { id: "agents", label: "Agents" },
  { id: "kit", label: "Session kit" },
  { id: "harnesses", label: "Harnesses" },
  { id: "keys", label: "API keys" },
];
const TAIL: Section[] = [
  { id: "devices", label: "Devices" },
  { id: "storage", label: "Storage" },
  { id: "doctor", label: "Doctor" },
];

// NAMES are the side list's words for a daemon group whose own name reads too close to another
const NAMES: Record<string, string> = { Agent: "Sessions", Models: "Roster" };

export function sections(groups: ConfigGroup[]): Section[] {
  const mid: Section[] = groups.map((g) => ({ id: g.id, label: g.label }));
  for (const p of PANELS) {
    if (mid.some((s) => s.id === slug(p))) continue;
    const i = mid.findIndex((s) => ORDER.indexOf(s.label) > ORDER.indexOf(p) || !ORDER.includes(s.label));
    mid.splice(i < 0 ? mid.length : i, 0, { id: slug(p), label: p });
  }
  const at = (id: string) => (headingOf(id) < 0 ? HEADINGS.length - 1 : headingOf(id));
  for (const x of mid) x.label = NAMES[x.label] ?? x.label;
  return [...HEAD, ...mid, ...TAIL]
    .map((x, i) => ({ ...x, group: HEADINGS[at(x.id)][0], i }))
    .sort((a, b) => at(a.id) - at(b.id) || a.i - b.i)
    .map(({ id, label, group }) => ({ id, label, group }));
}

// sectionOf is the <id> of #/settings/<id> or #/setup/<id>; "" is the first section.
export const sectionOf = (loc: string) =>
  loc
    .replace(/^#?\/?/, "")
    .split("?")[0]
    .split("/")[1] ?? "";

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
  if (key === "auto.sources") return ["github", "linear", "board"];
  if (key === "linear.states") return ["triage", "backlog", "unstarted", "started", "completed", "canceled"];
  if (key === "watch.events")
    return ["checks", "merged", "closed", "conflict", "review", "comment", "push", "new", "updated"];
  return undefined;
}

export type SettingControl = Control | "agent" | "model" | "multi" | "ctxlimit" | "ctxmap";

// controlFor picks the editor: a fixed value is a toggle, select or multi-select, never free text.
export function controlFor(r: SettingRow): SettingControl {
  if (r.secret) return "secret";
  if (r.key === "session.agent" || r.key === "auto.agent") return "agent";
  if (r.key === "session.model") return "model";
  if (r.key === "context.limit") return "ctxlimit";
  if (r.key === "context.limit_providers" || r.key === "context.limit_models") return "ctxmap";
  if (vocabOf(r.key)) return "multi";
  return controlOf(r);
}

// PLAIN is a setting's help as one plain sentence; the daemon's own text names keys and formats (it stays the row's tooltip).
const PLAIN: Record<string, string> = {
  "notify.kinds": "Which events send a message. Pick the ones you want to hear about.",
  "notify.style": "How a Telegram message looks: with an icon per line, or plain text.",
  "notify.telegram.chat": "The Telegram chat that gets alerts. Leave empty for no Telegram alerts.",
  "connect.telegram.notify":
    "The Telegram group for alerts, with a topic per session. Leave empty to use the alerts chat above.",
  "connect.telegram.chat":
    "The Telegram group where you can start and steer sessions by message. Leave empty to turn it off.",
  "connect.telegram.kinds": "Which events go to Telegram. Leave empty to use the events chosen above.",
  "connect.telegram.users": "Who may answer from Telegram, by user id. Leave empty and Telegram only receives.",
  "connect.slack.notify":
    "The Slack channel for alerts, with a thread per session. Leave empty to use the Slack channel below.",
  "connect.slack.chat":
    "The Slack channel where you can start and steer sessions by message. Leave empty to turn it off.",
  "connect.slack.channel":
    "The Slack channel smithy posts in, with a thread per session. Leave empty to turn Slack off.",
  "connect.slack.kinds": "Which events go to Slack. Leave empty to use the events chosen above.",
  "connect.slack.users": "Who may answer from Slack, by user id. Leave empty and Slack only receives.",
  "connect.discord.notify":
    "The Discord channel for alerts, with a thread per session. Leave empty to use the Discord channel below.",
  "connect.discord.chat":
    "The Discord channel where you can start and steer sessions by message. Leave empty to turn it off.",
  "connect.discord.channel":
    "The Discord channel smithy posts in, with a thread per session. Leave empty to turn Discord off.",
  "connect.discord.kinds": "Which events go to Discord. Leave empty to use the events chosen above.",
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
    "How batches serve starts merge. The default branch is yours, except with main: then a chat's bot merges its own pull requests there too.",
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
  "agent.permissions": "bypass: agents run any command without asking. For a container or machine of their own.",
  "agent.timeout": "Minutes before a headless agent is stopped. 0: no limit.",
  "ask.timeout": "Minutes smithy waits for your answer to a decision before it picks. 0: wait for you.",
  "agent.code_mode": "API agents may also run small sandboxed JavaScript programs.",
  "session.max": "Sessions working at once, 20 to 100; more wait in line and start as others finish.",
  "session.goal_max_turns": "Turns a session takes on its own toward a goal before it hands back to you.",
  "session.goal_max_cost": "Dollars a goal may spend before it stops. 0: no cap.",
  "session.auto_compact": "Summarize older messages when the context fills up; the full transcript is kept.",
  "session.auto_compact_percent":
    "How full the context gets before it is summarized. With auto-compaction off, a safety net compacts at 95%.",
  "session.idle_compact": "Compact a conversation nobody wrote in for this long, such as 30m. Off: never.",
  "context.limit": "Cap the context window of every model. A cap above a model's own window changes nothing.",
  "context.limit_providers": "Cap the context window per agent or provider; overrides the cap for all models.",
  "context.limit_models": "Cap the context window per model; overrides the provider and all-models caps.",
  "sessions.auto_archive": "Archive sessions idle this long, such as 30d. Off: never.",
  "shell.background_after": "How long a !command runs in the chat before it moves to a background task.",
  "files.show_sensitive": "The file explorer also shows the content of secret files such as .env.",
  "session.model": "The model new sessions start with. Empty: the agent's own default.",
  "btw.model": "The model /btw side questions run on. session: the session's own.",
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

// testLine is a "Send test" result line in plain words; the daemon's no-connector error names keys.
export const testLine = (l: string): string =>
  /no chat connector is set up/i.test(l) ? "No channel is set up yet: add one first." : l;

// Settings opens on the section last viewed (the button, ⌥0, Back and reopen, a relaunch): a bare
// #/settings reads it from this device; a section named in the link wins and becomes the last.
// A section not listed yet (its group arrives with the settings) is kept, not overwritten.
const LAST = "smithy.settings.section";
type Store = Pick<Storage, "getItem" | "setItem">;
const local = (): Store | null => {
  try {
    return localStorage;
  } catch {
    return null;
  }
};
export function openSection(loc: string, nav: Section[], store: Store | null = local()): string {
  let want = sectionOf(loc);
  if (!want) {
    try {
      want = store?.getItem(LAST) ?? "";
    } catch {
      want = "";
    }
  }
  const id = nav.find((x) => x.id === want)?.id;
  if (!id) return nav.find((x) => x.id === "agents")?.id ?? nav[0]?.id ?? "agents";
  try {
    store?.setItem(LAST, id);
  } catch {
    /* private mode: Settings opens on the first section */
  }
  return id;
}

/**
 * saveNote is what the settings head says about saving: the Roster keeps an edit only on its Save
 * roster button; other sections with settings, Appearance, Kit and a filter save as you change them.
 */
export function saveNote(sec: string, q: string, rows: number): string {
  if (q.trim()) return "Saved as you change it";
  if (sec === "models") return "Changes keep when you save the roster";
  return sec === "appearance" || sec === "kit" || rows > 0 ? "Saved as you change it" : "";
}
