// What the web needs to do what the TUI does: the effort and model rules, images in a message,
// typed settings and the version line. What a composer line means lives in lib/commands (intent),
// so the command list stays out of the first load.
import type { Cmd } from "./commands";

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
  const hint = (e: string) =>
    e === "default" ? "off: back to the agent.effort setting" : e === effortMax() ? "the top level smithy allows" : "";
  return l.map((e) => ({ name: "effort " + e, hint: hint(e), kind: "action", fill: "/effort " + e }));
}

export const modelEditable = (agent: string) => !agent.startsWith("api:");

export function withImages(text: string, paths: string[]): string {
  return paths.length ? text + "\n\nAttached images:" + paths.map((p) => "\n" + p).join("") : text;
}

export type SettingRow = {
  key: string;
  label?: string;
  value: string;
  src: string;
  default: string;
  meaning: string;
  kind: string;
  options?: string[];
  secret?: boolean;
  group?: string;
  min?: number;
  max?: number;
  zero?: boolean;
};
export type Control = "toggle" | "select" | "number" | "list" | "text" | "secret";

// onValue is what turns a switch on: "true", or the other word of an enum that is one (remote.tailnet:
// on or off, auto.sandbox: native or off).
export const onOff = (r: SettingRow) => r.kind === "enum" && r.options?.length === 2 && r.options.includes("off");
export const onValue = (r: SettingRow) => (onOff(r) ? r.options!.find((o) => o !== "off")! : "true");

export function controlOf(r: SettingRow): Control {
  if (r.secret) return "secret";
  if (r.kind === "bool") return "toggle";
  if (r.kind === "enum") return onOff(r) ? "toggle" : "select";
  if (r.kind === "number" || r.kind === "list") return r.kind;
  return "text";
}

// versionLine is the build Settings shows: smithy and the daemon's version.
export const versionLine = (version: string) => "smithy" + (version ? " " + version.replace(/^(?=\d)/, "v") : "");

export const clock = (d: Date) => String(d.getHours()).padStart(2, "0") + ":" + String(d.getMinutes()).padStart(2, "0");
