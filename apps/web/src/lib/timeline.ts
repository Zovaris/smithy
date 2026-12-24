// A session's run as steps on one clock: each tool call (from its finish time and how long it took)
// and each sub-session, its own calls nested under it. Only what the daemon records: a call the
// runner sent no duration for is a point at its finish time.
import { resultLine } from "./agenttree";
import type { Item, Sess, Store } from "./store";
import { toolArg } from "./toolname";

export type Step = {
  id: string;
  name: string;
  arg: string;
  start: number;
  end: number;
  status: "ok" | "err" | "run";
  sub?: Step[];
  result?: string;
};
export type Run = { start: number; end: number; steps: Step[]; count: number };

// secs reads a runner's took ("1.2s", "850ms", "2m3s") as milliseconds; 0 when it is not one.
export function secs(t?: string): number {
  if (!t) return 0;
  let ms = 0;
  for (const [, n, u] of t.matchAll(/([\d.]+)\s*(ms|h|m|s)/g))
    ms += +n * ({ ms: 1, s: 1e3, m: 6e4, h: 36e5 } as Record<string, number>)[u];
  return Number.isFinite(ms) ? ms : 0;
}

function calls(items: Item[]): Step[] {
  const out: Step[] = [];
  for (const it of items) {
    if (it.kind === "shell") {
      const end = Date.parse(it.at);
      if (end)
        out.push({
          id: "sh" + out.length,
          name: "shell",
          arg: it.x.cmd,
          start: end - (it.x.took_ms ?? 0),
          end,
          status: it.x.code || it.x.error ? "err" : "ok",
        });
    }
    if (it.kind !== "agent") continue;
    for (const p of it.parts) {
      if (p.kind !== "tools") continue;
      for (const t of p.tools) {
        const end = Date.parse(t.at ?? it.at);
        if (!end) continue;
        out.push({
          id: t.id || "t" + out.length,
          name: t.name,
          arg: toolArg(t),
          start: end - secs(t.took),
          end,
          status: t.is_error ? "err" : "ok",
        });
      }
    }
  }
  return out;
}

const live = (s: Sess) => s.status === "working" || s.status === "needs_you";

// run is the session's timeline: its calls and sub-sessions in start order, and the span they cover.
export function run(st: Store, s: Sess, now = Date.now()): Run {
  const steps = calls(st.convo[s.id] ?? []);
  let count = steps.length;
  for (const k of Object.values(st.sessions)) {
    if (k.parent !== s.id) continue;
    const sub = calls(st.convo[k.id] ?? []);
    count += 1 + sub.length;
    const start = Date.parse(k.created),
      end = live(k) ? now : Date.parse(k.updated) || start;
    steps.push({
      id: k.id,
      name: "subagent",
      arg: k.title,
      start,
      end,
      status: live(k) ? "run" : k.status === "failed" ? "err" : "ok",
      sub,
      result: live(k) ? "" : resultLine(st, k.id),
    });
  }
  steps.sort((a, b) => a.start - b.start);
  const all = steps.flatMap((x) => [x, ...(x.sub ?? [])]);
  const start = Math.min(Date.parse(s.created) || Infinity, ...all.map((x) => x.start));
  const end = live(s) ? now : Math.max(Date.parse(s.updated) || 0, ...all.map((x) => x.end));
  return { start: Number.isFinite(start) ? start : end, end, steps, count };
}

// dur is a span as the TUI says it: 850ms, 4.2s, 3m 05s, 1h 12m.
export function dur(ms: number): string {
  if (ms < 1000) return Math.max(0, Math.round(ms)) + "ms";
  if (ms < 60_000) return (ms / 1000).toFixed(1) + "s";
  const m = Math.floor(ms / 60_000);
  if (m < 60) return m + "m " + String(Math.floor((ms % 60_000) / 1000)).padStart(2, "0") + "s";
  return Math.floor(m / 60) + "h " + (m % 60) + "m";
}
