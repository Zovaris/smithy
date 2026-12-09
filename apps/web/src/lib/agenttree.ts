// The agents tree the Agents panel and a session's family show: every depth indented, siblings of
// one role and model folded into a group row with progress, each child's result line, and the
// breadcrumb from a child up to its root. Plain functions over the folded store.
import type { Sess, Store } from "./store";

export type Row =
  | { kind: "agent"; s: Sess; depth: number }
  | { kind: "group"; key: string; role: string; model: string; depth: number; members: Sess[]; done: number; open: boolean };

const live = (s: Sess) => s.status === "working" || s.status === "needs_you";

// running is how many of the sessions work or wait on you, the N of N/max.
export const running = (l: Sess[]): number => l.filter(live).length;

// maxOf is session.max from the settings rows: 20 to 100, 20 when unset or not a number.
export function maxOf(rows: { key: string; value: string }[]): number {
  const n = Number(rows.find((r) => r.key === "session.max")?.value.trim());
  return Number.isInteger(n) && n >= 20 && n <= 100 ? n : 20;
}

// withKids is the live sessions of all plus every descendant of theirs, finished or not, in order:
// a working parent keeps the children that already reported.
export function withKids(all: Sess[], liveOnes: Sess[]): Sess[] {
  const keep = new Set(liveOnes.map((s) => s.id));
  for (let grew = true; grew; ) {
    grew = false;
    for (const s of all) if (!keep.has(s.id) && s.parent && keep.has(s.parent)) {
        keep.add(s.id);
        grew = true;
      }
  }
  return all.filter((s) => keep.has(s.id));
}

// agentRows is the tree of l as rows. Siblings (same parent) with one role and model, two or more,
// become a group row, its members one level deeper; a key in collapsed hides a group's members.
export function agentRows(l: Sess[], collapsed: Set<string>): Row[] {
  const ids = new Set(l.map((s) => s.id));
  const kids = new Map<string, Sess[]>();
  const tops: Sess[] = [];
  for (const s of l) {
    if (s.parent && s.parent !== s.id && ids.has(s.parent)) kids.set(s.parent, [...(kids.get(s.parent) ?? []), s]);
    else tops.push(s);
  }
  const out: Row[] = [];
  const seen = new Set<string>();
  const kind = (s: Sess) => (s.role && s.model ? s.role + "\u0000" + s.model : "");
  const one = (s: Sess, depth: number) => {
    if (seen.has(s.id)) return;
    seen.add(s.id);
    out.push({ kind: "agent", s, depth });
    walk(kids.get(s.id) ?? [], depth + 1, s.id);
  };
  const hide = (s: Sess) => {
    seen.add(s.id);
    for (const k of kids.get(s.id) ?? []) hide(k);
  };
  const walk = (list: Sess[], depth: number, up: string) => {
    const by = new Map<string, Sess[]>();
    for (const s of list) if (kind(s)) by.set(kind(s), [...(by.get(kind(s)) ?? []), s]);
    const grouped = new Set<string>();
    for (const s of list) {
      if (seen.has(s.id) || grouped.has(s.id)) continue;
      const g = kind(s) ? by.get(kind(s))! : [];
      if (g.length < 2) {
        one(s, depth);
        continue;
      }
      const key = up + "|" + s.role + "|" + s.model, open = !collapsed.has(key);
      out.push({ kind: "group", key, role: s.role!, model: s.model!, depth, members: g, done: g.filter((m) => !live(m)).length, open });
      for (const m of g) {
        grouped.add(m.id);
        if (open) one(m, depth + 1);
        else hide(m);
      }
    }
  };
  walk(tops, 0, "");
  for (const s of l) if (!seen.has(s.id)) walk([s], 0, "");
  return out;
}

// crumbs is the ancestors of id that exist, the root first; it stops on a cycle.
export function crumbs(st: Store, id: string): Sess[] {
  const up: Sess[] = [];
  const seen = new Set([id]);
  for (let p = st.sessions[id]?.parent; p && !seen.has(p) && st.sessions[p]; p = st.sessions[p].parent) {
    seen.add(p);
    up.unshift(st.sessions[p]);
  }
  return up;
}

const MOST = 120;

// resultLine is the one line a child hands its parent: the first `summary:` of its standard
// result, else its `done:` state with the verdict, else the last line of its last answer; "" before
// it has said anything.
export function resultLine(st: Store, id: string): string {
  const cv = st.convo[id] ?? [];
  let text = "";
  for (let i = cv.length - 1; i >= 0 && !text; i--) {
    const it = cv[i];
    if (it.kind === "agent") text = it.parts.flatMap((p) => (p.kind === "text" ? [p.text] : [])).join("\n").trim();
  }
  if (!text) return "";
  const lines = text.split("\n").map((l) => l.trim()).filter(Boolean);
  const val = (k: string) => lines.find((l) => l.toLowerCase().startsWith(k + ":"))?.slice(k.length + 1).trim();
  const done = val("done");
  const line = val("summary") ?? (done ? [done, val("verdict")].filter(Boolean).join(": ") : lines[lines.length - 1]);
  return line.length > MOST ? line.slice(0, MOST - 1) + "…" : line;
}
