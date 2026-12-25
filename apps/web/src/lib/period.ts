// The period Stats and Usage count, one choice for both, kept on this device. The daemon counts it
// (?period=, ?tz=), its days those of the zone you are in.
import type { Slot } from "./api.gen";
import { clock } from "./automations";
import { pref, setPref } from "./prefs";

export type Period = "24h" | "7d" | "30d";
export const PERIODS: Record<Period, string> = { "24h": "24 hours", "7d": "7 days", "30d": "30 days" };

export const asPeriod = (s?: string): Period => (s === "7d" || s === "30d" ? s : "24h");
export const period = () => asPeriod(pref("period", ""));
export const setPeriod = (p: Period) => setPref("period", p);

/** before names the stretch a count is compared with. */
export const before = (p: Period) => (p === "24h" ? "the day before" : `the ${PERIODS[p]} before`);

/** zoned adds this browser's time zone to a read whose days are counted. */
export const zoned = (path: string) =>
  path +
  (path.includes("?") ? "&" : "?") +
  "tz=" +
  encodeURIComponent(Intl.DateTimeFormat().resolvedOptions().timeZone || "");

const said = (iso: string, o: Intl.DateTimeFormatOptions) => new Date(iso).toLocaleDateString("en-GB", o);

/** from says when a slot of the period begins: its hour, the hour of its day, or its day and hour. */
export function from(at: string, p: Period): string {
  if (p === "24h") return clock(at);
  const day = said(at, p === "7d" ? { weekday: "short", day: "numeric" } : { day: "numeric", month: "short" });
  return `${day}, ${clock(at)}`;
}

/** mark is the same, short enough for an axis. */
export const mark = (at: string, p: Period) =>
  p === "24h"
    ? clock(at)
    : said(at, p === "7d" ? { weekday: "short", day: "numeric" } : { day: "numeric", month: "short" });

/** pairs joins the slots two by two, the newest pair whole, for a screen with half the room. */
export function pairs(l: Slot[]): Slot[] {
  const out: Slot[] = [];
  for (let i = l.length; i > 0; i -= 2)
    out.unshift({ at: l[Math.max(0, i - 2)].at, n: l[i - 1].n + (l[i - 2]?.n ?? 0) });
  return out;
}

export const total = (l: Slot[]) => l.reduce((a, s) => a + s.n, 0);
