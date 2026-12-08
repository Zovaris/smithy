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

// Appearance shows its keys under a few labels: the window's, then motion's. A ui key not named
// here (one a newer daemon adds) sits under More.
const APPEARANCE: [string, string[]][] = [
  ["Window", ["ui.agent_tabs"]],
  ["Motion", ["ui.splash", "ui.reduce_motion"]],
];

export function appearanceParts(rows: SettingRow[]): { label: string; rows: SettingRow[] }[] {
  const named = APPEARANCE.flatMap(([, keys]) => keys);
  return [...APPEARANCE.map(([label, keys]) => ({ label, rows: rows.filter((r) => keys.includes(r.key)) })), { label: "More", rows: rows.filter((r) => !named.includes(r.key)) }];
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
