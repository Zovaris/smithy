import { Fragment } from "preact";
import { useState } from "preact/hooks";
import { dur, run, type Step } from "../lib/timeline";
import type { Sess, Store } from "../lib/store";
import "./timeline.css";

const MARK = { ok: "✓", err: "✕", run: "…" };
const FIRST = 12;

// Timeline is the session's run as a step tree on one clock: each tool call and sub-session a bar
// where it ran, its duration and status on the right; a sub-session's calls sit under it.
export function Timeline({ store, s }: { store: Store; s: Sess }) {
  const [all, setAll] = useState(false);
  const r = run(store, s);
  if (!r.count) return null;
  const span = Math.max(1, r.end - r.start);
  const bar = (x: Step) => {
    const l = ((x.start - r.start) / span) * 100,
      w = ((x.end - x.start) / span) * 100;
    return (
      <span class="tl-track" aria-hidden="true">
        <span
          class={"tl-bar " + x.status}
          style={`left:${Math.min(l, 99.5).toFixed(2)}%;width:max(2px,${w.toFixed(2)}%)`}
        />
      </span>
    );
  };
  const row = (x: Step, deep: boolean) => (
    <Fragment key={x.id}>
      <li class={"tl-r" + (deep ? " deep" : "") + " " + x.status}>
        <span class="tl-n" title={x.arg ? x.name + " " + x.arg : x.name}>
          <b>{x.name}</b>
          {x.arg && <span> {x.arg}</span>}
        </span>
        {bar(x)}
        <span class="tl-d">{x.status === "run" ? "running" : dur(x.end - x.start)}</span>
        <span class="tl-s" aria-label={x.status === "err" ? "failed" : x.status === "run" ? "running" : "ok"}>
          {MARK[x.status]}
        </span>
      </li>
      {x.result && (
        <li class={"tl-sum" + (deep ? " deep" : "")} title={x.result}>
          {x.result}
        </li>
      )}
    </Fragment>
  );
  const flat = r.steps.flatMap((x) => [[x, false] as const, ...(x.sub ?? []).map((y) => [y, true] as const)]);
  const shown = all ? flat : flat.slice(0, FIRST);
  return (
    <section aria-label="Run timeline" class="tl">
      <h3 class="tl-h">
        Session · {r.count} step{r.count === 1 ? "" : "s"} · {dur(r.end - r.start)}
      </h3>
      <ol class="tl-l">{shown.map(([x, deep]) => row(x, deep))}</ol>
      {flat.length > FIRST && (
        <button type="button" class="tl-more" onClick={() => setAll(!all)}>
          {all ? "Show the first " + FIRST : "Show all " + flat.length}
        </button>
      )}
    </section>
  );
}
