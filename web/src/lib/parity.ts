// What the web needs to do what the TUI does: the effort and model rules, what a composer line
// means (`!cmd`, a smithy command, or a message), images in a message, typed settings and the
// header line.
import { ACTIONS, type Cmd } from "./commands";

// Which agents take an effort and the levels (new session and the session picker) come from the
// daemon's GET /v1/setup `effort`; an older daemon without it gets smithy's own rule: claude and
// codex take one, capped at medium.
export type EffortRules = { agents: string[]; levels: string[]; max?: string };
const FALLBACK: EffortRules = { agents: ["claude", "codex"], levels: ["low", "medium"], max: "medium" };
let rules = FALLBACK;

export function setEffortRules(e?: Partial<EffortRules> | null) {
  rules = e?.agents?.length && e.levels?.length ? { agents: e.agents, levels: e.levels, max: e.max } : FALLBACK;
}

export function effortOptions(agent: string): string[] {
  return rules.agents.includes(agent.replace(/^acp:/, "")) ? ["", ...rules.levels] : [];
}

// effortLevels is every level, default ("") first, whatever the agent.
export const effortLevels = () => ["", ...rules.levels];

// effortMax is the top level smithy allows, the one the composer shimmers on.
export const effortMax = () => rules.max ?? rules.levels[rules.levels.length - 1];

// effortSuggest completes `/effort ` with the levels agent takes, default first; none once the
// level is typed out, or for an agent that keeps its own effort. agent "" is before any is known.
export function effortSuggest(input: string, agent: string): Cmd[] {
  const m = /^\/effort ([\w-]*)$/.exec(input);
  if (!m || (agent && !effortOptions(agent).length)) return [];
  const q = m[1].toLowerCase();
  const l = ["default", ...rules.levels].filter((e) => e.startsWith(q));
  if (l.length === 1 && l[0] === q) return [];
  const hint = (e: string) => (e === "default" ? "off: back to the agent.effort setting" : e === effortMax() ? "the top level smithy allows" : "");
  return l.map((e) => ({ name: "effort " + e, hint: hint(e), kind: "action", fill: "/effort " + e }));
}

export const modelEditable = (agent: string) => !agent.startsWith("api:");

export type Intent = { kind: "shell"; cmd: string; bg: boolean } | { kind: "action"; name: string; arg: string } | { kind: "send"; text: string };

export function intent(input: string): Intent {
  const t = input.trim();
  const bg = t.startsWith("!&"), cmd = t.slice(bg ? 2 : 1).trim();
  if (t[0] == "!" && cmd) return { kind: "shell", cmd, bg };
  const m = /^\/([\w-]+)(?:\s+([\s\S]*))?$/.exec(t);
  if (m && ACTIONS.some((a) => a.name === m[1])) return { kind: "action", name: m[1], arg: (m[2] ?? "").trim() };
  return { kind: "send", text: t };
}

export function withImages(text: string, paths: string[]): string {
  return paths.length ? text + "\n\nAttached images:" + paths.map((p) => "\n" + p).join("") : text;
}

export type SettingRow = { key: string; value: string; src: string; default: string; meaning: string; kind: string; options?: string[]; secret?: boolean };
export type Control = "toggle" | "select" | "number" | "list" | "text" | "secret";

export function controlOf(r: SettingRow): Control {
  if (r.secret) return "secret";
  if (r.kind === "bool") return "toggle";
  if (r.kind === "enum") return "select";
  if (r.kind === "number" || r.kind === "list") return r.kind;
  return "text";
}

export function groupSettings(rows: SettingRow[]): { group: string; rows: SettingRow[] }[] {
  const out: { group: string; rows: SettingRow[] }[] = [];
  for (const r of rows) {
    const g = r.key.startsWith("btw.") ? "session" : r.key.split(".")[0];
    const at = out.find((x) => x.group === g);
    if (at) at.rows.push(r);
    else out.push({ group: g, rows: [r] });
  }
  return out;
}

export function headerLine(version: string, dir: string): string {
  const v = version ? " " + version.replace(/^(?=\d)/, "v") : "";
  const p = dir.split("/").filter(Boolean).pop() ?? "";
  return "◆ smithy" + v + (p ? " · " + p : "");
}

export const clock = (d: Date) => String(d.getHours()).padStart(2, "0") + ":" + String(d.getMinutes()).padStart(2, "0");
