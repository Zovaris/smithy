// The numbers behind the flat "ledger" pages: dot meters read from the daemon's "x / y" and
// "n% of …" cells, the mark a Stats count wears, sessions launched per slot from the event log,
// and a project's sessions by state and by day.
import type { StatsRow } from "./api.gen";
import type { Sess } from "./store";

// filled is how many of a meter's n dots a share v (0 to 1) lights: never more than n, and a
// share above nothing lights at least one dot, so a small value never reads as zero.
export function filled(v: number, n: number): number {
  if (!(v > 0) || n <= 0) return 0;
  return Math.min(n, Math.max(1, Math.floor(v * n)));
}

const num = (s: string) => Number(s.replace(/[$,\s]/g, ""));

// share reads a cell that is a part of a whole: "54 / 80" and "$60.65 / $120.00" (the text
// becomes "54 of 80"), or "80% of the last 20 runs" (the text stays). Anything else is null.
export function share(cell: string): { v: number; text: string } | null {
  const s = cell.trim();
  let m = /^(\$?[\d,.]+)\s*\/\s*(\$?[\d,.]+)$/.exec(s);
  if (m) {
    const a = num(m[1]),
      b = num(m[2]);
    if (!Number.isFinite(a) || !Number.isFinite(b) || b <= 0) return null;
    return { v: Math.min(1, a / b), text: `${m[1]} of ${m[2]}` };
  }
  m = /^(\d+(?:\.\d+)?)%\s/.exec(s);
  if (m) return { v: Math.min(1, Number(m[1]) / 100), text: s };
  return null;
}

// MARKS is the square mark a Stats count gets by its label; the rest have none.
const MARKS: [RegExp, string][] = [
  [/^working\b/i, "run"],
  [/^waiting\b/i, "need"],
  [/^stuck\b/i, "fail"],
  [/^ready\b/i, "done"],
];
export const markOf = (label: string) => MARKS.find(([r]) => r.test(label.trim()))?.[1] ?? "";

// sentence gives a label its first capital: the daemon's rows are lower case, the page's are not.
export const sentence = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

// stamp reads the event log's local "2026-12-07 11:07:48" (or an ISO time) as epoch ms.
export function stamp(s: string): number {
  const t = Date.parse(s.includes("T") ? s : s.replace(" ", "T"));
  return Number.isFinite(t) ? t : NaN;
}

// launches counts the Activity view's "launched" events per slot of `minutes`, the last `slots`
// slots up to now, oldest first. It reads each row's time from its detail.
export function launches(rows: StatsRow[], now: number, slots = 96, minutes = 15): number[] {
  const out = Array.from({ length: slots }, () => 0);
  const span = minutes * 60000,
    start = now - slots * span;
  for (const r of rows) {
    if (r.head || r.cells[1] !== "launched") continue;
    const at = stamp(String((r.detail ?? []).find((d) => d[0] === "time")?.[1] ?? ""));
    if (!(at > start && at <= now)) continue;
    out[Math.min(slots - 1, Math.floor((at - start) / span))]++;
  }
  return out;
}

// inDir is whether a session runs in dir or a folder under it.
const inDir = (s: Sess, dir: string) => s.dir === dir || s.dir.startsWith(dir.replace(/\/$/, "") + "/");

// byState is a project's live sessions by state, in the order the page lists them; states with
// none are left out.
export function byState(ss: Sess[], dir: string): { cls: string; n: number; word: string }[] {
  const rows = [
    { s: "working", cls: "run", word: "working" },
    { s: "needs_you", cls: "need", word: "waiting" },
    { s: "done", cls: "done", word: "done" },
    { s: "failed", cls: "fail", word: "failed" },
  ];
  const mine = ss.filter((s) => inDir(s, dir));
  return rows
    .map((r) => ({ cls: r.cls, word: r.word, n: mine.filter((s) => s.status === r.s).length }))
    .filter((r) => r.n > 0);
}

// perDay is how many of a project's sessions started on each of the last `days` days, oldest
// first, the last one today (local days).
export function perDay(ss: Sess[], dir: string, now: number, days = 14): number[] {
  const out = Array.from({ length: days }, () => 0);
  const end = new Date(now);
  end.setHours(24, 0, 0, 0);
  for (const s of ss) {
    if (!inDir(s, dir)) continue;
    const ago = Math.floor((end.getTime() - Date.parse(s.created)) / 86400000);
    if (ago >= 0 && ago < days) out[days - 1 - ago]++;
  }
  return out;
}

// spent is what a project's sessions cost when they were last active in the last `days` days.
export function spent(ss: Sess[], dir: string, now: number, days = 7): number {
  return ss
    .filter((s) => inDir(s, dir) && now - Date.parse(s.updated) < days * 86400000)
    .reduce((a, s) => a + (s.usage?.cost_usd ?? 0), 0);
}

// branchOf is the branch a project's newest session last reported for its folder (session_changes),
// "" when none did.
export function branchOf(ss: Sess[], changes: Record<string, { branch?: string }> | undefined, dir: string): string {
  const s = ss
    .filter((x) => x.dir === dir && changes?.[x.id]?.branch)
    .sort((a, b) => Date.parse(b.updated) - Date.parse(a.updated))[0];
  return s ? (changes![s.id].branch ?? "") : "";
}
