import { MAC, keys } from "./keys";
// What the bench says in little room: the status bar's limit windows as a row of dots and the keys
// of the view in front (components/shellbar.tsx), and a sidebar row's age. Only numbers the daemon
// reported are shown.
// One agent's plan limits as GET /v1/usage/limits gives them: the windows the agent itself
// reported (claude in its turns, codex from its CLI), a pool account's limit until it lifts, and
// the agent's runs in the last 7 days (the list comes most used first).
export type LimitWindow = { id: string; minutes?: number; utilization: number; resets_at?: number; status?: string; label?: string };
export type AgentLimits = { agent: string; source?: string; at?: number; windows: LimitWindow[]; limited_until?: number; turns: number; script?: string; error?: string; spend_today?: number };

// agentName is an agent without its kind: api:openkodo is openkodo.
export const agentName = (agent: string) => agent.replace(/^(acp|api):/, "");

// barAgent is the agent whose limits the bar shows: the agent of the session in front, else the
// most used agent that has reported a limit, else the most used one. A window past its reset and
// a limit that has lifted are left out; an agent with no report has no window (the bar then says
// so, it never draws a number).
export function barAgent(agents: AgentLimits[] | undefined, current: string | undefined, now: number): AgentLimits | undefined {
  const name = current?.replace(/^acp:/, "");
  const all = (agents ?? []).map((a) => ({ ...a, windows: a.windows.filter((w) => !w.resets_at || w.resets_at > now), limited_until: a.limited_until && a.limited_until > now ? a.limited_until : undefined }));
  if (name) return all.find((x) => x.agent === name) ?? { agent: name, windows: [], turns: 0 };
  return all.find((x) => x.windows.length || x.limited_until) ?? all[0];
}

// windowName is a window's short label and its full name; a usage script's own label is the full
// name, and the short one too for a window that is not the 5-hour, weekly or monthly one.
export function windowName(w: LimitWindow): [string, string] {
  if (w.id === "five_hour") return ["5h", w.label || "5-hour limit"];
  if (w.id === "seven_day") return ["week", w.label || "Weekly limit"];
  if (w.id === "month") return ["month", w.label || "Monthly limit"];
  if (w.label || !w.minutes) return [w.label || w.id, w.label || w.id];
  const m = w.minutes, [n, u, word] = m % 1440 === 0 ? [m / 1440, "d", "day"] : m % 60 === 0 ? [m / 60, "h", "hour"] : [m, "m", "minute"];
  return [n + u, `${n}-${word} limit`];
}

// meter is a share (0 to 1) as a percent, with the tone that warns: wait from 75%, fail from 90%.
export function meter(share: number): { pct: number; tone: "" | "wait" | "fail" } {
  const s = Math.min(1, Math.max(0, share));
  return { pct: Math.round(s * 100), tone: s >= 0.9 ? "fail" : s >= 0.75 ? "wait" : "" };
}

// dots is how many of n dots a share fills: whole dots, at least one once anything is used.
export function dots(share: number, n: number): number {
  const s = Math.min(1, Math.max(0, share));
  return s > 0 ? Math.max(1, Math.floor(s * n + 1e-9)) : 0;
}

// short is an age in the sidebar's width: "4 min ago" as 4m.
export const short = (age: string) => age.replace(/ (\w)\w* ago$/, "$1");

const PAGE: [string, string][] = [["alt+N", "new session"], ["alt+[", "sidebar"], ["alt+shift+1–0", "pages"]];
const KEYS: Record<string, [string, string][]> = {
  session: [["↵", "send"], ["/", "commands"], ["alt+]", "side panel"], ["alt+[", "sidebar"]],
  new: [["↵", "start"], ["/", "commands"], ["alt+[", "sidebar"]],
};

// barKeys is the keys the bar names for a view: the view's own, then the palette, each written the
// way the OS writes it (lib/keys.ts).
export const barKeys = (view: string, mac = MAC): [string, string][] =>
  [...(KEYS[view] ?? PAGE), ["mod+K", "commands"] as [string, string]].map(([k, l]) => [keys(k, mac), l]);
