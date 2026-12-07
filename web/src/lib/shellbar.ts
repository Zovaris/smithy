import { MAC, keys } from "./keys";
// What the bench says in little room: the status bar's limit windows as a row of dots and the keys
// of the view in front (components/shellbar.tsx), and a sidebar row's age. Only numbers the daemon
// reported are shown.
import type { Limits, Sess, Window } from "./store";

export type BarWindow = Window & { from: string };
export type BarLimits = { five_hour?: BarWindow; seven_day?: BarWindow };

// barLimits is the plan's 5-hour and weekly windows for the whole bar. The plan is the account's,
// not a session's, so each window comes from the session that was active last and reported one;
// a window whose reset time has passed is left out. Without a report there is no window.
export function barLimits(limits: Record<string, Limits> | undefined, sessions: Record<string, Sess>, now: number): BarLimits {
  const at = (id: string) => sessions[id].active || sessions[id].updated || "";
  const ids = Object.keys(limits ?? {}).filter((id) => sessions[id]).sort((a, b) => (at(a) < at(b) ? 1 : -1));
  const out: BarLimits = {};
  for (const k of ["five_hour", "seven_day"] as const)
    for (const id of ids) {
      const w = limits![id][k];
      if (!w || (w.resets_at && w.resets_at <= now)) continue;
      out[k] = { ...w, from: id };
      break;
    }
  return out;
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
