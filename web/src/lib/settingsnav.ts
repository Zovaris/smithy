// Settings as sections (#/settings/<id>): the fixed panels (agents, skills, harnesses, roles, keys,
// doctor, servers) around the config keys grouped by the daemon's `group`, else by key prefix.
import { controlOf, type Control, type SettingRow } from "./parity";

// The daemon's groups (config.Groups), in its order; an older daemon without `group` gets Advanced.
const ORDER = ["Appearance", "Agent", "Models", "Workflow", "Tend", "Serve", "Notify", "Servers", "Advanced"];
// Groups that hold a panel besides keys (theme, roles, serve, channels, servers, guard) are always listed.
const PANELS = ["Appearance", "Models", "Serve", "Notify", "Servers", "Advanced"];

export const slug = (s: string) => s.toLowerCase().replace(/\W+/g, "-");

export const groupOf = (r: SettingRow) => r.group || "Advanced";

// PANELED are keys a panel already edits (the theme picker, the Serve toggle, the default agent,
// the session kit, the desktop app's local daemon switch, Storage's worktree switch); they get no
// second row.
const PANELED = ["ui.theme", "ui.home_art", "ui.home_art_vis", "ui.transparency", "ui.transparency_level", "auto.paused", "session.agent", "kit.mcp", "kit.skills", "client.local_daemon", "git.worktree_auto_remove"];

const own = (r: SettingRow) => !r.key.startsWith("roles.") && !r.key.startsWith("provider.") && !PANELED.includes(r.key);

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
    { label: "Linear", keys: ["board.linear_sync", "linear.team", "linear.project", "linear.milestone", "linear.cycle", "linear.initiative", "linear.states"], more: ["linear.key_env"] },
  ],
};

export type Part = { label: string; rows: SettingRow[]; more: SettingRow[] };

// partsOf is a page's rows under its labels, or undefined for a page shown as one list.
export function partsOf(id: string, rows: SettingRow[]): Part[] | undefined {
  const spec = PARTS[id];
  if (!spec) return undefined;
  const named = spec.flatMap((p) => [...p.keys, ...(p.more ?? [])]);
  const pick = (keys: string[]) => rows.filter((r) => keys.includes(r.key));
  return [...spec.map((p) => ({ label: p.label, rows: pick(p.keys), more: pick(p.more ?? []) })), { label: "More", rows: rows.filter((r) => !named.includes(r.key)), more: [] }];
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
const TAIL: Section[] = [{ id: "devices", label: "Devices" }, { id: "storage", label: "Storage" }, { id: "doctor", label: "Doctor" }];

export function sections(groups: ConfigGroup[]): Section[] {
  const mid: Section[] = groups.map((g) => ({ id: g.id, label: g.label }));
  for (const p of PANELS) {
    if (mid.some((s) => s.id === slug(p))) continue;
    const i = mid.findIndex((s) => ORDER.indexOf(s.label) > ORDER.indexOf(p) || !ORDER.includes(s.label));
    mid.splice(i < 0 ? mid.length : i, 0, { id: slug(p), label: p });
  }
  const at = (id: string) => (headingOf(id) < 0 ? HEADINGS.length - 1 : headingOf(id));
  return [...HEAD, ...mid, ...TAIL]
    .map((x, i) => ({ ...x, group: HEADINGS[at(x.id)][0], i }))
    .sort((a, b) => at(a.id) - at(b.id) || a.i - b.i)
    .map(({ id, label, group }) => ({ id, label, group }));
}

// sectionOf is the <id> of #/settings/<id> or #/setup/<id>; "" is the first section.
export const sectionOf = (loc: string) => loc.replace(/^#?\/?/, "").split("?")[0].split("/")[1] ?? "";

const KINDS = ["pr_ready", "blocked", "stuck", "decision", "orchestrator_failed", "serve_down", "cap_reached", "limited"];
// VOCAB are the list keys whose entries come from a fixed set.
export function vocabOf(key: string): string[] | undefined {
  if (key === "notify.kinds" || /^connect\.\w+\.kinds$/.test(key)) return KINDS;
  if (key === "auto.sources") return ["github", "linear", "board"];
  if (key === "linear.states") return ["triage", "backlog", "unstarted", "started", "completed", "canceled"];
  if (key === "watch.events") return ["checks", "merged", "closed", "conflict", "review", "comment", "push", "new", "updated"];
  return undefined;
}

export type SettingControl = Control | "agent" | "model" | "multi";

// controlFor picks the editor: a fixed value is a toggle, select or multi-select, never free text.
export function controlFor(r: SettingRow): SettingControl {
  if (r.secret) return "secret";
  if (r.key === "session.agent" || r.key === "auto.agent") return "agent";
  if (r.key === "session.model") return "model";
  if (vocabOf(r.key)) return "multi";
  return controlOf(r);
}

// PLAIN is the Notify settings' help in plain words; the daemon's own text names keys and formats.
const PLAIN: Record<string, string> = {
  "notify.kinds": "Which events send a message. Pick the ones you want to hear about.",
  "notify.style": "How a Telegram message looks: with an icon per line, or plain text.",
  "notify.telegram.chat": "The Telegram chat that gets alerts. Leave empty for no Telegram alerts.",
  "connect.telegram.notify": "The Telegram group for alerts, with a topic per session. Leave empty to use the alerts chat above.",
  "connect.telegram.chat": "The Telegram group where you can start and steer sessions by message. Leave empty to turn it off.",
  "connect.telegram.kinds": "Which events go to Telegram. Leave empty to use the events chosen above.",
  "connect.telegram.users": "Who may answer from Telegram, by user id. Leave empty and Telegram only receives.",
  "connect.slack.notify": "The Slack channel for alerts, with a thread per session. Leave empty to use the Slack channel below.",
  "connect.slack.chat": "The Slack channel where you can start and steer sessions by message. Leave empty to turn it off.",
  "connect.slack.channel": "The Slack channel smithy posts in, with a thread per session. Leave empty to turn Slack off.",
  "connect.slack.kinds": "Which events go to Slack. Leave empty to use the events chosen above.",
  "connect.slack.users": "Who may answer from Slack, by user id. Leave empty and Slack only receives.",
  "connect.discord.notify": "The Discord channel for alerts, with a thread per session. Leave empty to use the Discord channel below.",
  "connect.discord.chat": "The Discord channel where you can start and steer sessions by message. Leave empty to turn it off.",
  "connect.discord.channel": "The Discord channel smithy posts in, with a thread per session. Leave empty to turn Discord off.",
  "connect.discord.kinds": "Which events go to Discord. Leave empty to use the events chosen above.",
  "connect.discord.users": "Who may answer from Discord, by user id. Leave empty and Discord only receives.",
  "tasks.location": "Where specs and task lists are kept: in the repo, on this machine only, or on the board.",
  "tasks.commit": "Whether specs and task lists are committed with the code or kept out of git.",
  "tasks.ignore": "How task lists kept out of git stay out: a committed .gitignore line or this clone's own exclude file.",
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
  "connect.push.kinds": "Which events reach browsers that turned on Notify this device. Leave empty to use the events chosen above.",
};

// plainHelp is a setting's help in plain words, or undefined to show the daemon's own text.
export const plainHelp = (key: string): string | undefined => PLAIN[key];

// testLine is a "Send test" result line in plain words; the daemon's no-connector error names keys.
export const testLine = (l: string): string => (/no chat connector is set up/i.test(l) ? "No channel is set up yet: add a Telegram, Slack or Discord channel below." : l);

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
  if (!id) return nav[0]?.id ?? "agents";
  try {
    store?.setItem(LAST, id);
  } catch {
    /* private mode: Settings opens on the first section */
  }
  return id;
}
