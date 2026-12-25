// A session's run as steps on one clock: each tool call (from its finish time and how long it took)
// and each sub-session, its own calls nested under it. Only what the daemon records: a call the
// runner sent no duration for is a point at its finish time. The clock runs only while someone works:
// the hours a chat waits for your next message are not in it.
import { resultLine } from "./agenttree";
import { type Item, type Sess, type Store, taken } from "./store";
import { toolArg } from "./toolname";

export type Step = {
  id: string;
  name: string;
  arg: string;
  start: number;
  end: number;
  // cut is a call whose turn was stopped before it ended.
  status: "ok" | "err" | "run" | "cut";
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

// until is now while the session works: a call that has not ended lasts until then.
function calls(items: Item[], until: number): Step[] {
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
          end: t.running && until ? until : end,
          status: t.running ? (until ? "run" : "cut") : t.is_error ? "err" : "ok",
        });
      }
    }
  }
  return out;
}

const live = (s: Sess) => s.status === "working" || s.status === "needs_you";

type Span = [from: number, to: number];

// turns is when the session worked: each turn from the message that asked for it to its last event.
function turns(all: Item[], until: number): Span[] {
  const items = all.slice(0, taken(all));
  return items.flatMap((it, i): Span[] => {
    const last = i === items.length - 1;
    if (it.kind === "you") return last && until ? [[Date.parse(it.at), until]] : [];
    if (it.kind !== "agent") return [];
    const you = items[i - 1]?.kind === "you" ? Date.parse(items[i - 1].at) : Infinity;
    const at = Date.parse(it.at);
    return [[Math.min(you, at), last && until ? until : Date.parse(it.end ?? it.at)]];
  });
}

// worked joins the spans and returns the clock that stands still between them.
function worked(spans: Span[]): (t: number) => number {
  const l: Span[] = [];
  for (const [a, b] of spans.filter(([a, b]) => b >= a).sort((x, y) => x[0] - y[0])) {
    const top = l.at(-1);
    if (top && a <= top[1]) top[1] = Math.max(top[1], b);
    else l.push([a, b]);
  }
  return (t) => l.reduce((n, [a, b]) => n + Math.max(0, Math.min(t, b) - a), 0);
}

// run is the session's timeline: its calls and sub-sessions in start order, on the clock of its work.
export function run(st: Store, s: Sess, now = Date.now()): Run {
  const steps = calls(st.convo[s.id] ?? [], live(s) ? now : 0);
  let count = steps.length;
  for (const k of Object.values(st.sessions)) {
    if (k.parent !== s.id) continue;
    const sub = calls(st.convo[k.id] ?? [], live(k) ? now : 0);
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
  const clock = worked([...turns(st.convo[s.id] ?? [], live(s) ? now : 0), ...all.map((x): Span => [x.start, x.end])]);
  for (const x of all) [x.start, x.end] = [clock(x.start), clock(x.end)];
  return { start: 0, end: clock(Infinity), steps, count };
}

// dur is a span as the TUI says it: 850ms, 4.2s, 3m 05s, 1h 12m.
export function dur(ms: number): string {
  if (ms < 1000) return Math.max(0, Math.round(ms)) + "ms";
  if (ms < 60_000) return (ms / 1000).toFixed(1) + "s";
  const m = Math.floor(ms / 60_000);
  if (m < 60) return m + "m " + String(Math.floor((ms % 60_000) / 1000)).padStart(2, "0") + "s";
  return Math.floor(m / 60) + "h " + (m % 60) + "m";
}
