// How fast the sessions write, from the live store, and the small formats the pages share. What
// they did in a period the daemon counts (GET /v1/stats).
import { inside } from "./scope";
import type { Item, Sess, Store } from "./store";
import { sessionRate } from "./turnmeta";
import { sessions } from "./store";

// rate is a session's output tokens per second: over its turns' streaming time (sessionRate, the
// figure the session's status line shows) when its conversation is loaded, else over wall time.
export function rate(s: Sess, items?: Item[]): number | null {
  if (items?.length) return sessionRate(items, s.updated, s.status === "working")?.rate ?? null;
  const out = s.usage?.output_tokens ?? 0;
  const secs = (Date.parse(s.updated) - Date.parse(s.created)) / 1000;
  return out > 0 && secs >= 1 ? out / secs : null;
}

// speeds is the rate of each session of dir ("" for every folder) that started since from, oldest
// first, those that wrote too little left out.
export const speeds = (st: Store, from: number, dir = ""): number[] =>
  sessions(st)
    .filter((s) => Date.parse(s.created) >= from && (!dir || inside(s.dir, dir)))
    .sort((a, b) => Date.parse(a.created) - Date.parse(b.created))
    .map((s) => rate(s, st.convo[s.id]))
    .filter((r): r is number => r != null);

export const usd = (n?: number | null) => (n == null ? "?" : "$" + n.toFixed(2));
export function count(n: number): string {
  if (n >= 1e6) return (n / 1e6).toFixed(1) + "M";
  if (n >= 1e3) return (n / 1e3).toFixed(1) + "k";
  return String(Math.round(n));
}

// benchEstimate is what a bench run on agent took before: the average time and reported cost.
export function benchEstimate(runs: { agent: string; seconds: number; usage: { cost_usd?: number } }[], agent: string) {
  const mine = runs.filter((r) => r.agent === agent);
  const costs = mine.map((r) => r.usage.cost_usd).filter((c): c is number => c != null);
  const avg = (xs: number[]) => xs.reduce((a, b) => a + b, 0) / xs.length;
  return {
    runs: mine.length,
    seconds: mine.length ? avg(mine.map((r) => r.seconds)) : 0,
    cost: costs.length ? avg(costs) : null,
  };
}

// capOf is auto.max_cost_per_day in USD, or null when unset or not a number.
export function capOf(rows: { key: string; value: string }[]): number | null {
  const v = rows.find((r) => r.key === "auto.max_cost_per_day")?.value.trim() ?? "";
  const n = Number(v);
  return v && Number.isFinite(n) && n >= 0 ? n : null;
}
