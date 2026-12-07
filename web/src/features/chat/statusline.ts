// The status bar above a session's composer, as Claude Code's: context fill, prompt cache warmth and the
// plan's 5-hour and weekly windows with their pace. Each part shows only when the daemon has its number.
import type { Limits, Window } from "../../lib/store";
import { rateLabel } from "../../lib/turnmeta";

export type Pace = "ahead" | "on pace" | "under";
export type Tone = "accent" | "warning" | "danger";
export type Part = { label: string; text: string; value?: number; tone?: Tone; pace?: Pace; title: string };
export type Input = { used?: number; window?: number; working: boolean; active?: string; hit?: number; limits?: Limits; tps?: { rate: number; real: boolean } | null };

// CACHE is the prompt cache's lifetime after the last request (Anthropic's default 5 minutes).
const CACHE = 300;
const H5 = 5 * 3600;
const WEEK = 7 * 86400;

const tone = (share: number): Tone => (share >= 0.9 ? "danger" : share >= 0.75 ? "warning" : "accent");

// pace compares the share used with the share of the window already gone; undefined without a reset time.
export function pace(w: Window, len: number, now: number): Pace | undefined {
  if (!w.resets_at) return;
  const gone = Math.min(1, Math.max(0, 1 - (w.resets_at - now) / len));
  const d = w.utilization - gone;
  return d > 0.1 ? "ahead" : d < -0.1 ? "under" : "on pace";
}

// cacheLeft is the whole minutes left before the prompt cache expires, 0 once cold.
export function cacheLeft(active: string | undefined, now: number): number {
  const at = active ? Date.parse(active) / 1000 : NaN;
  return at > 0 ? Math.max(0, Math.ceil((CACHE - (now - at)) / 60)) : 0;
}

const resets = (w: Window) => (w.resets_at ? ", resets " + new Date(w.resets_at * 1000).toLocaleString([], { weekday: "short", hour: "numeric", minute: "2-digit" }) : "");

function windowPart(label: string, name: string, w: Window | undefined, len: number, now: number): Part[] {
  if (!w) return [];
  const p = pace(w, len, now);
  const pct = Math.round(w.utilization * 100);
  return [{ label, text: pct + "%", value: pct, tone: tone(w.utilization), pace: p, title: `${name}: ${pct}% used${p ? " (" + p + ")" : ""}${resets(w)}` }];
}

export function parts(i: Input, now = Date.now() / 1000): Part[] {
  const out: Part[] = [];
  if (i.used && i.window) {
    const pct = Math.round((i.used * 100) / i.window);
    out.push({ label: "context", text: pct + "%", value: pct, tone: tone(i.used / i.window), title: `context: ${i.used.toLocaleString()} of ${i.window.toLocaleString()} tokens` });
  }
  if (i.hit != null) {
    const left = cacheLeft(i.active, now);
    const text = i.working ? "warm" : left ? `warm ${left}m` : "cold";
    out.push({ label: "cache", text, title: `prompt cache: ${i.hit}% of the last turn read from it; ${i.working ? "in use" : left ? `about ${left} min before it expires` : "expired, the next turn writes it again"}` });
  }
  if (i.tps) out.push({ label: "speed", text: rateLabel(i.tps), title: `output speed: ${i.tps.real ? "" : "about "}${Math.round(i.tps.rate)} tokens a second, averaged over this session's turns` });
  out.push(...windowPart("5h", "5-hour limit", i.limits?.five_hour, H5, now), ...windowPart("week", "weekly limit", i.limits?.seven_day, WEEK, now));
  return out;
}
