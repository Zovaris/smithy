// The code sessions: those that need you or work first, then by project. In the bar's popover, or
// pinned at the left.
import type { ComponentChildren } from "preact";
import { useLayoutEffect, useRef, useState } from "preact/hooks";
import { Harness, I, Row, Search } from "../kit/kit";
import { enter } from "../kit/move";
import { keys } from "../lib/keys";
import { useLive } from "../lib/live";
import { ago, background, filterSessions, place, type Sess, sessions, type Store } from "../lib/store";

/** codes is every session that is yours to look at: not a bot's, not a child, not a background run, not archived. The ones that need you first, then who works. */
export function codes(st: Store): Sess[] {
  const rank = (s: Sess) => (s.status === "needs_you" ? 0 : s.status === "working" ? 1 : 2);
  return sessions(st)
    .filter((s) => !s.bot && !s.parent && !background(s) && !s.archived && !s.cut_to)
    .sort((a, b) => rank(a) - rank(b) || (b.active || b.updated).localeCompare(a.active || a.updated));
}
/** look is a session's state as its picture shows it. */
export const look = (s: Sess) =>
  s.status === "working" ? "work" : s.status === "needs_you" ? "ask" : s.status === "failed" ? "fail" : "";

export function List({ cur, head }: { cur: string; head?: ComponentChildren }) {
  const { store } = useLive();
  const [q, set] = useState("");
  const l = filterSessions(codes(store), q);
  const run = l.filter((s) => s.status === "working" || s.status === "needs_you");
  const rest = l.filter((s) => !run.includes(s)).slice(0, 80);
  const group = (t: string, x: Sess[]) =>
    x.length > 0 && (
      <>
        <h3>{t}</h3>
        {x.map((s) => (
          <Row
            key={s.id}
            lead={<Harness a={s.agent} z={34} state={look(s)} />}
            t={s.title || "New session"}
            d={s.status === "needs_you" ? "Needs you" : s.detail || s.model || ""}
            href={"#/s/" + encodeURIComponent(s.id)}
            right={<span class="t3">{ago(s.active || s.updated)}</span>}
            cls={cur === s.id ? "cur" : ""}
          />
        ))}
      </>
    );
  return (
    <>
      <div class="ph">
        <b>Code sessions</b>
        <span class="sp" />
        {head}
      </div>
      <Search v={q} set={set} />
      <div class="ls">
        {group("Now", run)}
        {[...new Set(rest.map(place))].map((p) =>
          group(
            p || "No folder",
            rest.filter((s) => place(s) === p),
          ),
        )}
        {!l.length && <p class="nil">{q ? "No session matches." : "No sessions yet."}</p>}
      </div>
    </>
  );
}

export function SideList({ cur, unpin }: { cur: string; unpin: () => void }) {
  const r = useRef<HTMLElement>(null);
  useLayoutEffect(() => enter(r.current, -18, 0, 0, 260), []);
  return (
    <aside class="float left" ref={r} aria-label="Code sessions">
      <List
        cur={cur}
        head={
          <button type="button" class="ib" aria-label="Close" title={keys("alt+[")} onClick={unpin}>
            <I n="x" />
          </button>
        }
      />
    </aside>
  );
}
