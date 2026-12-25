// The lifetime half of usage: GET /v1/usage/life laid out as tiles, a day heatmap and the last
// 7 days (the Usage page). Heatmap levels come from the daemon (quarters of active days), not from a max.
import { getJSON } from "../../lib/client";
import { zoned } from "../../lib/period";

export type Day = {
  day: string;
  runs?: number;
  sessions?: number;
  input?: number;
  cache_read?: number;
  cache_write?: number;
  output?: number;
  cost?: number;
  level?: number;
};
export type Life = {
  tokens: number;
  runs: number;
  cost: number;
  estimated?: boolean;
  days_used: number;
  first?: string;
  peak_day?: string;
  peak_tokens?: number;
  streak: number;
  longest: number;
  series: Day[];
  week: Day[];
};

export async function loadLife(): Promise<Life> {
  return getJSON<Life>(zoned("/v1/usage/life"));
}

export const kilo = (n: number) =>
  n >= 1e6 ? (n / 1e6).toFixed(1) + "M" : n >= 1e3 ? (n / 1e3).toFixed(1) + "k" : String(n);
export const total = (d: Day) => (d.input ?? 0) + (d.output ?? 0) + (d.cache_read ?? 0) + (d.cache_write ?? 0);
const usd = (n: number) => "$" + n.toFixed(2);
export const date = (iso: string) =>
  new Date(iso + "T12:00:00").toLocaleDateString("en", { day: "numeric", month: "short", year: "numeric" });

export type Tile = { label: string; value: string; hint?: string };

export const tiles = (l: Life): Tile[] => [
  { label: "Tokens", value: kilo(l.tokens), hint: `${l.runs} messages` },
  {
    label: l.estimated ? "Spent, est." : "Spent",
    value: usd(l.cost),
    hint: l.estimated ? "unrecorded runs priced from the model feed" : undefined,
  },
  {
    label: "Peak day",
    value: l.peak_day ? date(l.peak_day) : "None yet",
    hint: l.peak_tokens ? kilo(l.peak_tokens) + " tokens" : undefined,
  },
  { label: "Days used", value: String(l.days_used) },
  { label: "Streak", value: `${l.streak} day${l.streak === 1 ? "" : "s"}`, hint: `longest ${l.longest}` },
  { label: "First used", value: l.first ? date(l.first) : "Today" },
];

export const columns = [
  { key: "messages", label: "Messages", numeric: true },
  { key: "input", label: "Input", numeric: true },
  { key: "cache", label: "Cache read", numeric: true },
  { key: "output", label: "Output", numeric: true },
  { key: "total", label: "Total", numeric: true },
] as const;

const cells = (d: Day) => ({
  messages: String(d.runs ?? 0),
  input: kilo(d.input ?? 0),
  cache: kilo(d.cache_read ?? 0),
  output: kilo(d.output ?? 0),
  total: kilo(total(d)),
});

const weekday = (iso: string) =>
  new Date(iso + "T12:00:00").toLocaleDateString("en", { weekday: "short", month: "short", day: "numeric" });

/** weekRows is a row per day that had messages, and their total. */
export function weekRows(week: Day[]) {
  const sum: Day = { day: "", runs: 0, input: 0, cache_read: 0, cache_write: 0, output: 0 };
  for (const d of week)
    for (const k of ["runs", "input", "cache_read", "cache_write", "output"] as const)
      sum[k] = (sum[k] ?? 0) + (d[k] ?? 0);
  return [
    ...week.filter((d) => d.runs).map((d) => ({ id: d.day, label: weekday(d.day), cells: cells(d) })),
    { id: "total", label: "Total", cells: cells(sum) },
  ];
}
