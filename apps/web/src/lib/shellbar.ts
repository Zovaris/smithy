import { MAC, keys } from "./keys";
// What the bench says in little room: the status bar's limit windows as a row of dots and the keys
// of the view in front (components/shellbar.tsx), and a sidebar row's age. Only numbers the daemon
// reported are shown.
// One agent's plan limits as GET /v1/usage/limits gives them: the windows the agent itself
// reported (claude in its turns, codex from its CLI), a pool account's limit until it lifts, and
// the agent's runs in the last 7 days (the list comes most used first).
export type LimitWindow = {
  id: string;
  minutes?: number;
  utilization: number;
  resets_at?: number;
  status?: string;
  label?: string;
};
export type AgentLimits = {
  agent: string;
  source?: string;
  at?: number;
  windows: LimitWindow[];
  limited_until?: number;
  turns: number;
  script?: string;
  error?: string;
  spend_today?: number;
};

// agentName is an agent without its kind: api:openkodo is openkodo.
export const agentName = (agent: string) => agent.replace(/^(acp|api):/, "");

// usageAgents is every agent the bar's usage popover lists, most used first: the daemon's list
// (GET /v1/usage/limits) with windows past their reset and lifted limits left out. When the
// daemon gave no list (an older one without the route), claude's windows from its sessions' own
// reports (session_limits, newest last) stand in, so a running claude session still shows them.
export function usageAgents(
  agents: AgentLimits[] | undefined,
  reported:
    | Record<
        string,
        { five_hour?: LimitWindow | Omit<LimitWindow, "id">; seven_day?: LimitWindow | Omit<LimitWindow, "id"> }
      >
    | undefined,
  now: number,
): AgentLimits[] {
  let list = agents;
  if (!list) {
    const last = Object.values(reported ?? {}).at(-1);
    const ws = last
      ? (
          [
            ["five_hour", 300, last.five_hour],
            ["seven_day", 10080, last.seven_day],
          ] as const
        ).flatMap(([id, minutes, w]) => (w ? [{ ...w, id, minutes }] : []))
      : [];
    list = ws.length ? [{ agent: "claude", source: "session", windows: ws, turns: 0 }] : [];
  }
  return list.map((a) => ({
    ...a,
    windows: a.windows.filter((w) => !w.resets_at || w.resets_at > now),
    limited_until: a.limited_until && a.limited_until > now ? a.limited_until : undefined,
  }));
}

// topWindow is the bar's one-line summary: the fullest 5-hour window of any agent (else its
// fullest window of any kind) and whose it is; nothing when no agent reported one.
export function topWindow(agents: AgentLimits[]): { a: AgentLimits; w: LimitWindow } | undefined {
  const all = agents.flatMap((a) => a.windows.map((w) => ({ a, w })));
  const five = all.filter((x) => x.w.id === "five_hour");
  return (five.length ? five : all).reduce<{ a: AgentLimits; w: LimitWindow } | undefined>(
    (m, x) => (!m || x.w.utilization > m.w.utilization ? x : m),
    undefined,
  );
}

// windowName is a window's short label and its full name; a usage script's own label is the full
// name, and the short one too for a window that is not the 5-hour, weekly or monthly one.
export function windowName(w: LimitWindow): [string, string] {
  if (w.id === "five_hour") return ["5h", w.label || "5-hour limit"];
  if (w.id === "seven_day") return ["week", w.label || "Weekly limit"];
  if (w.id === "month") return ["month", w.label || "Monthly limit"];
  if (w.label || !w.minutes) return [w.label || w.id, w.label || w.id];
  const m = w.minutes,
    [n, u, word] = m % 1440 === 0 ? [m / 1440, "d", "day"] : m % 60 === 0 ? [m / 60, "h", "hour"] : [m, "m", "minute"];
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

const PAGE: [string, string][] = [
  ["alt+N", "new session"],
  ["alt+[", "sidebar"],
  ["alt+shift+1–0", "pages"],
];
const KEYS: Record<string, [string, string][]> = {
  session: [
    ["↵", "send"],
    ["/", "commands"],
    ["alt+]", "side panel"],
    ["alt+[", "sidebar"],
  ],
  new: [
    ["↵", "start"],
    ["/", "commands"],
    ["alt+[", "sidebar"],
  ],
};

// barKeys is the keys the bar names for a view: the view's own, then the palette, each written the
// way the OS writes it (lib/keys.ts).
export const barKeys = (view: string, mac = MAC): [string, string][] =>
  [...(KEYS[view] ?? PAGE), ["mod+K", "commands"] as [string, string]].map(([k, l]) => [keys(k, mac), l]);
