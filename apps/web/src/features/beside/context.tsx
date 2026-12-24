import { useEffect, useState } from "preact/hooks";
import { Grp, Row } from "../../kit/kit";
import { cacheRow } from "../../lib/context";
import { usd } from "../../lib/stats";
import type { Sess, Store } from "../../lib/store";
import { dur, run } from "../../lib/timeline";
import { speed } from "../../lib/turnmeta";
import { useReport, Window } from "../chat/window";

export function Context({ store, s }: { store: Store; s: Sess }) {
  const report = useReport(s, store.ctx?.[s.id]?.used);
  const cache = store.cache?.[s.id];
  const [now, setNow] = useState(Date.now);
  const until = cache?.cache_expires_at ? Date.parse(cache.cache_expires_at) : 0;
  useEffect(() => {
    setNow(Date.now());
    if (until <= Date.now()) return;
    const t = setInterval(() => (setNow(Date.now()), Date.now() >= until && clearInterval(t)), 1000);
    return () => clearInterval(t);
  }, [until]);
  const r = run(store, s);
  const cost = s.usage?.cost_usd;
  const l: [string, string | undefined][] = [
    ["Spent", cost != null ? usd(cost) : undefined],
    ["Worked", r.count ? `${dur(r.end - r.start)} in ${r.count} ${r.count === 1 ? "step" : "steps"}` : undefined],
    ["Speed", speed(store.convo[s.id], s.updated, s.status === "working") || undefined],
    ["Read from cache", cacheRow(cache, now)],
  ];
  const has = l.filter((x) => x[1]);
  return (
    <>
      <Grp t="What fills the window">
        <Window store={store} s={s} r={report} />
      </Grp>
      {!!has.length && (
        <Grp t="This session">
          {has.map(([k, v]) => (
            <Row key={k} t={k} right={<span class="bs-v">{v}</span>} />
          ))}
        </Grp>
      )}
    </>
  );
}
