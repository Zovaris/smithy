// The lifetime half of usage: GET /v1/usage/life laid out as tiles, a day heatmap and the last
// 7 days. Heatmap levels come from the daemon (quarters of active days), not from a max.
import { api } from "../../lib/auth";

export type Day = { day: string; runs?: number; sessions?: number; input?: number; cache_read?: number; cache_write?: number; output?: number; cost?: number; level?: number };
export type Life = {
  tokens: number; runs: number; cost: number; estimated?: boolean; days_used: number; first?: string;
  peak_day?: string; peak_tokens?: number; streak: number; longest: number; series: Day[]; week: Day[];
};

export async function loadLife(): Promise<Life> {
  const r = await api("/v1/usage/life");
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || `HTTP ${r.status}`);
  return j;
}

export const kilo = (n: number) => (n >= 1e6 ? (n / 1e6).toFixed(1) + "M" : n >= 1e3 ? (n / 1e3).toFixed(1) + "k" : String(n));
export const total = (d: Day) => (d.input ?? 0) + (d.output ?? 0) + (d.cache_read ?? 0) + (d.cache_write ?? 0);
const usd = (n: number) => "$" + n.toFixed(2);

export type Tile = { label: string; value: string; hint?: string };

export const tiles = (l: Life): Tile[] => [
  { label: "Tokens", value: kilo(l.tokens), hint: `${l.runs} messages` },
  { label: l.estimated ? "Spent, est." : "Spent", value: usd(l.cost), hint: l.estimated ? "unrecorded runs priced from the model feed" : undefined },
  { label: "Peak day", value: l.peak_day ?? "—", hint: l.peak_tokens ? kilo(l.peak_tokens) + " tokens" : undefined },
  { label: "Days used", value: String(l.days_used) },
  { label: "Streak", value: `${l.streak} day${l.streak === 1 ? "" : "s"}`, hint: `longest ${l.longest}` },
  { label: "First used", value: l.first ?? "—" },
];

// weeksFor is how many week columns fit a box width pixels wide: 13 px a column after its
// padding and the weekday labels.
export const weeksFor = (width: number) => Math.max(8, Math.min(53, Math.floor((width - 72) / 13)));

export const columns = [
  { key: "messages", label: "Messages", numeric: true },
  { key: "input", label: "Input", numeric: true },
  { key: "cache", label: "Cache read", numeric: true },
  { key: "output", label: "Output", numeric: true },
  { key: "total", label: "Total", numeric: true },
] as const;

const cells = (d: Day) => ({ messages: String(d.runs ?? 0), input: kilo(d.input ?? 0), cache: kilo(d.cache_read ?? 0), output: kilo(d.output ?? 0), total: kilo(total(d)) });

const weekday = (iso: string) => new Date(iso + "T12:00:00").toLocaleDateString("en", { weekday: "short", month: "short", day: "numeric" });

export function weekRows(week: Day[]) {
  const sum: Day = { day: "", runs: 0, input: 0, cache_read: 0, cache_write: 0, output: 0 };
  for (const d of week) for (const k of ["runs", "input", "cache_read", "cache_write", "output"] as const) sum[k] = (sum[k] ?? 0) + (d[k] ?? 0);
  return [
    ...week.map((d) => ({ id: d.day, label: weekday(d.day), cells: cells(d) })),
    { id: "total", label: "Total", cells: cells(sum) },
  ];
}

const long = (iso: string) => new Date(iso + "T12:00:00").toLocaleDateString("en", { weekday: "short", year: "numeric", month: "short", day: "numeric" });

// dayLine is a day's numbers in one line, for the cell's name and the detail under the grid.
export function dayLine(d: Day) {
  if (!total(d)) return `${long(d.day)}: no activity`;
  const s = d.sessions ?? 0;
  return `${long(d.day)}: ${kilo(total(d))} tokens · ${s} session${s === 1 ? "" : "s"} · ${d.runs ?? 0} messages · ${usd(d.cost ?? 0)}`;
}

// months labels the first week column of each month but the first (often partial).
export function months(days: Day[]) {
  const out: { label: string; col: number }[] = [];
  let last = -1;
  for (let i = 0; i < days.length; i += 7) {
    const m = new Date(days[i].day + "T12:00:00").getMonth();
    if (last >= 0 && m !== last) out.push({ label: new Date(2000, m, 1).toLocaleDateString("en", { month: "short" }), col: i / 7 });
    last = m;
  }
  return out;
}
