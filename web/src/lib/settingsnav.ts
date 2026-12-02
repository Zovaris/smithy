// Settings as sections (#/settings/<id>): the fixed panels (agents, skills, harnesses, roles, keys,
// doctor, servers) around the config keys grouped by the daemon's `group`, else by key prefix.
import { controlOf, type Control, type SettingRow } from "./parity";

const PREFIX: Record<string, string> = {
  session: "Sessions", btw: "Sessions", kit: "Sessions", agent: "Sessions", ask: "Sessions", shell: "Sessions",
  ui: "Appearance",
  auto: "Serve", schedule: "Serve", decide: "Serve",
  tasks: "Tasks", git: "Tasks", stack: "Tasks",
  warden: "Warden", route: "Warden", pool: "Warden", models: "Warden",
  watch: "Watch", tend: "Watch", webhooks: "Watch",
  guard: "Guard",
  notify: "Notifications", connect: "Notifications",
  linear: "Linear", board: "Linear",
  daemon: "Daemon",
};
const ORDER = ["Sessions", "Appearance", "Serve", "Tasks", "Warden", "Watch", "Guard", "Notifications", "Linear", "Daemon"];
// Panels that hold more than keys, so they are listed even with no key in them.
const PANELS = ["Appearance", "Serve", "Guard", "Notifications"];

export const slug = (s: string) => s.toLowerCase().replace(/\W+/g, "-");

// groupOf is the one place a key's group is decided: the daemon's group when it sends one.
export const groupOf = (r: SettingRow) => r.group || PREFIX[r.key.split(".")[0]] || "Other";

const own = (r: SettingRow) => !r.key.startsWith("roles.") && !r.key.startsWith("provider.");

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

export type Section = { id: string; label: string };

const HEAD: Section[] = [
  { id: "agents", label: "Agents" },
  { id: "kit", label: "Session kit" },
  { id: "harnesses", label: "Harnesses" },
  { id: "roles", label: "Model roles" },
  { id: "keys", label: "API keys" },
];
const TAIL: Section[] = [{ id: "doctor", label: "Doctor" }, { id: "servers", label: "Servers" }];

export function sections(groups: ConfigGroup[]): Section[] {
  const mid: Section[] = groups.map((g) => ({ id: g.id, label: g.label }));
  for (const p of PANELS) {
    if (mid.some((s) => s.id === slug(p))) continue;
    const i = mid.findIndex((s) => ORDER.indexOf(s.label) > ORDER.indexOf(p) || !ORDER.includes(s.label));
    mid.splice(i < 0 ? mid.length : i, 0, { id: slug(p), label: p });
  }
  return [...HEAD, ...mid, ...TAIL];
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
