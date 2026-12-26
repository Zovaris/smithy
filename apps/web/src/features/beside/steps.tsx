// Everything the agent did, on one clock: each call a bar where it ran, with those of an agent it
// called under it, and what was asked on the way.
import { useState } from "preact/hooks";
import { label, split } from "../../components/ui";
import { Btn, Empty, Grp, Row } from "../../kit/kit";
import type { Sess, Store } from "../../lib/store";
import { dur, run, type Step } from "../../lib/timeline";
import { toolName } from "../../lib/toolname";
import { Pic } from "./about";

const FIRST = 24;
const WORD = { ok: "", err: "failed", run: "running", cut: "stopped" };
export function Steps({ store, s }: { store: Store; s: Sess }) {
  const [all, setAll] = useState(false);
  const r = run(store, s);
  const asked = store.decisions.filter((d) => d.session === s.id);
  const span = Math.max(1, r.end - r.start);
  const flat = r.steps.flatMap((x) => [[x, false] as const, ...(x.sub ?? []).map((y) => [y, true] as const)]);
  // The last ones are what you look for while it works.
  const shown = all ? flat : flat.slice(-FIRST);
  const tools = flat.reduce((n, [x]) => n + (x.sub ? 0 : x.end - x.start), 0);
  const row = (x: Step, deep: boolean) => {
    const w = Math.min(100, ((x.end - x.start) / span) * 100);
    const l = Math.min(((x.start - r.start) / span) * 100, 100 - Math.max(w, 1));
    return (
      <div class={`tl ${x.status}${deep ? " sub1" : ""}`} key={x.id}>
        <span title={x.arg ? `${x.name} ${x.arg}` : x.name}>
          <b>{x.sub ? "Agent" : toolName(x.name)}</b>
          <code class="cut">{x.arg}</code>
          <span class="sp" />
          <span class="t3">
            {[WORD[x.status], x.status === "run" || x.status === "cut" ? "" : dur(x.end - x.start)]
              .filter(Boolean)
              .join(", ")}
          </span>
        </span>
        <i>
          <u style={{ marginLeft: Math.max(0, l) + "%", width: w + "%" }} />
        </i>
        {x.result && <p class="cut t3">{x.result}</p>}
      </div>
    );
  };
  if (!r.count && !asked.length)
    return <Empty i="list" t="No steps yet" d="Everything the agent does shows here as it happens." />;
  return (
    <>
      <div class="nums">
        <span>
          <b>{r.count}</b>
          {r.count === 1 ? "step" : "steps"}
        </span>
        <span>
          <b>{dur(tools)}</b>in tools
        </span>
        <span>
          <b>{dur(r.end - r.start)}</b>in all
        </span>
      </div>
      {!!shown.length && (
        <Grp
          t="One after another"
          r={
            flat.length > FIRST && (
              <Btn s k="g" on={() => setAll(!all)}>
                {all ? `The last ${FIRST}` : `Show all ${flat.length}`}
              </Btn>
            )
          }
        >
          {shown.map(([x, deep]) => row(x, deep))}
        </Grp>
      )}
      {!!asked.length && (
        <Grp t="Asked here">
          {asked.map((d) => (
            <Row
              key={d.id}
              lead={<Pic n={d.answer == null ? "chat" : "check"} />}
              t={split(d.question).code || split(d.question).title}
              d={d.answer == null ? "Waits for you" : label(d.answer)}
            />
          ))}
        </Grp>
      )}
    </>
  );
}
