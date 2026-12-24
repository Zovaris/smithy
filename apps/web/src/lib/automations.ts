// What the Automations page says about an entry and its runs.
import type { RunRecord, TaskInfo } from "./workflows";

/** went is a run in three words: it went well, it failed, or it is running. */
export const went = (r: Pick<RunRecord, "status">): "ok" | "bad" | "run" =>
  r.status === "ok" ? "ok" : r.status === "running" ? "run" : "bad";

export const clock = (t: Date | string) => new Date(t).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });

/** moment is a time near now: today and tomorrow by name, the rest by its date. */
export function moment(t: string, now = new Date()): string {
  const at = new Date(t);
  const day = (d: number) => new Date(now.getFullYear(), now.getMonth(), now.getDate() + d).toDateString();
  const name =
    at.toDateString() === day(0)
      ? "today"
      : at.toDateString() === day(1)
        ? "tomorrow"
        : at.toDateString() === day(-1)
          ? "yesterday"
          : at.toLocaleDateString([], { weekday: "short", day: "numeric", month: "short" });
  return name + " " + clock(at);
}

export type Mark = { name: string; at: Date; past: boolean; bad: boolean };

/** today is every run of today, done or still to come, in the order of the day. The daemon gives
    the next run of each entry only, so an entry that runs often shows that one. */
export function today(list: TaskInfo[], history: Record<string, RunRecord[]>, now = new Date()): Mark[] {
  const day = now.toDateString();
  const out: Mark[] = [];
  for (const t of list) {
    for (const r of history[t.name] ?? []) {
      const at = new Date(r.started);
      if (at.toDateString() === day) out.push({ name: t.name, at, past: true, bad: went(r) === "bad" });
    }
    const next = t.enabled && t.next ? new Date(t.next) : null;
    if (next && next.toDateString() === day && next > now)
      out.push({ name: t.name, at: next, past: false, bad: false });
  }
  return out.sort((a, b) => a.at.getTime() - b.at.getTime());
}

export type State = "all" | "on" | "paused" | "failed";
export type Sort = "name" | "next" | "last";

const failed = (t: TaskInfo) => !!t.error || (!!t.last && went(t.last) === "bad");

/** routines is the list as the page shows it: filtered by words and state, then sorted. */
export function routines(list: TaskInfo[], q: string, state: State, sort: Sort): TaskInfo[] {
  const s = q.trim().toLowerCase();
  return list
    .filter(
      (t) => !s || [t.name, t.task?.prompt ?? t.workflow, t.every, t.task?.bot].join(" ").toLowerCase().includes(s),
    )
    .filter(
      (t) =>
        state === "all" ||
        (state === "on" && t.enabled) ||
        (state === "paused" && !t.enabled) ||
        (state === "failed" && failed(t)),
    )
    .sort((a, b) =>
      sort === "next"
        ? (a.next ?? "~").localeCompare(b.next ?? "~")
        : sort === "last"
          ? (b.last?.started ?? "").localeCompare(a.last?.started ?? "")
          : a.name.localeCompare(b.name),
    );
}
