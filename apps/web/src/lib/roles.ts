// The roster (config.json `roster`, smithy roster): each model has one tier and a set of roles, each
// role lists the roles it may spawn, and limits cap depth and running agents. The Roster screen
// edits a copy with these pure helpers and saves it whole through PUT /v1/roster, which runs the
// same check as `smithy roster`; checkRoster mirrors it so the screen says what would be refused.
import type { SettingRow } from "./parity";

// A top model only settles decisions: the decide role resolves at top, else strong.
export const TIERS = ["cheap", "mid", "strong", "top"] as const;
export const tierLabel = (t: Tier) => (t === "top" ? "top · decide only" : t);
export type Tier = (typeof TIERS)[number];
export type Model = { id: string; tier: Tier; roles?: string[]; fallback?: string[] };
export type Role = { spawn: string[]; tools?: string[]; about?: string };
export type Limits = { max_depth: number; max_running: number };
export type Roster = { limits: Limits; models: Model[]; roles: Record<string, Role> };
export type RosterView = { roster: Roster; builtins: string[]; tiers: Tier[]; notes: string[] };

const idRe = /^([a-z][a-z0-9_-]{0,63}):([A-Za-z0-9._-]{1,64})\/([A-Za-z0-9._:/@+-]{1,128}?)(?:#([a-z]{1,16}))?$/;
const roleRe = /^[a-z][a-z0-9-]{0,31}$/;

// validId is smithy's model id check: <harness>:<provider>/<model>[#effort].
export function validId(id: string): boolean {
  const m = idRe.exec(id);
  return !!m && !id.endsWith("#") && !m[3].startsWith("-");
}
export const validRole = (n: string) => roleRe.test(n);

export const toggle = (xs: string[], x: string) => (xs.includes(x) ? xs.filter((y) => y !== x) : [...xs, x]);

export function addModel(r: Roster, id: string, tier: Tier): Roster {
  id = id.trim();
  if (!validId(id) || r.models.some((m) => m.id === id)) return r;
  return { ...r, models: [...r.models, { id, tier, roles: [], fallback: [] }] };
}

export const setModel = (r: Roster, id: string, p: Partial<Omit<Model, "id">>): Roster => ({ ...r, models: r.models.map((m) => (m.id === id ? { ...m, ...p } : m)) });

export function moveModel(r: Roster, i: number, d: -1 | 1): Roster {
  const j = i + d;
  if (j < 0 || j >= r.models.length) return r;
  const ms = [...r.models];
  [ms[i], ms[j]] = [ms[j], ms[i]];
  return { ...r, models: ms };
}

// removeModel drops a model and every fallback that named it.
export const removeModel = (r: Roster, id: string): Roster => ({
  ...r,
  models: r.models.filter((m) => m.id !== id).map((m) => ({ ...m, fallback: (m.fallback ?? []).filter((f) => f !== id) })),
});

export function addRole(r: Roster, name: string): Roster {
  name = name.trim();
  if (!validRole(name) || r.roles[name]) return r;
  return { ...r, roles: { ...r.roles, [name]: { spawn: [] } } };
}

export const setRole = (r: Roster, name: string, role: Role): Roster => ({ ...r, roles: { ...r.roles, [name]: role } });

// removeRole removes a custom role no model or role still names; built-ins are edited, never removed.
export function removeRole(r: Roster, name: string, builtins: string[]): { roster: Roster; error: string } {
  if (builtins.includes(name)) return { roster: r, error: name + " is a built-in role: edit it, it can't be removed" };
  const m = r.models.find((x) => x.roles?.includes(name));
  if (m) return { roster: r, error: m.id + " still has role " + name };
  const s = Object.entries(r.roles).find(([, x]) => x.spawn.includes(name));
  if (s) return { roster: r, error: "role " + s[0] + " still spawns " + name };
  const roles = { ...r.roles };
  delete roles[name];
  return { roster: { ...r, roles }, error: "" };
}

export const setLimit = (r: Roster, k: keyof Limits, v: number): Roster => ({ ...r, limits: { ...r.limits, [k]: v } });

// checkRoster is the first problem smithy would refuse the roster for, or "".
export function checkRoster(r: Roster): string {
  const { max_depth: d, max_running: n } = r.limits;
  if (!Number.isInteger(d) || d < 1 || d > 10) return "limits.max_depth must be 1-10";
  if (!Number.isInteger(n) || n < 0) return "limits.max_running must be 0 or more";
  for (const [name, role] of Object.entries(r.roles)) for (const s of role.spawn) if (!r.roles[s]) return `role ${name} spawns unknown role "${s}"`;
  const ids = new Set<string>();
  for (const m of r.models) {
    if (!validId(m.id)) return "bad model id " + m.id;
    if (ids.has(m.id)) return "model " + m.id + " listed twice";
    ids.add(m.id);
    for (const x of m.roles ?? []) if (!r.roles[x]) return `model ${m.id}: unknown role "${x}"`;
  }
  for (const m of r.models) for (const f of m.fallback ?? []) if (!ids.has(f) || f === m.id) return `model ${m.id}: fallback "${f}" is not another roster model`;
  return "";
}

export type Provider = { name: string; url: string; protocol: string; models: string };

// providersOf lists the custom providers /v1/settings names (provider.<name>.url, with .protocol
// for an API provider and its manual .models); their key stays in the daemon's auth store.
export function providersOf(rows: SettingRow[]): Provider[] {
  const val = (k: string) => rows.find((r) => r.key === k)?.value ?? "";
  return rows.flatMap((r) => {
    const m = /^provider\.([a-z][a-z0-9_-]*)\.url$/.exec(r.key);
    if (!m) return [];
    const p = "provider." + m[1] + ".";
    return [{ name: m[1], url: r.value, protocol: val(p + "protocol"), models: val(p + "models") }];
  });
}
