// `smithy stats` for the web, drawn as dot charts and ledger rows.
import "./charts.css";
import { Dots, Meter } from "./ledger";
import { useEffect, useState } from "preact/hooks";
import { loadSettings } from "../lib/actions";
import { capOf, count, type Stats, usd } from "../lib/stats";

// useCap is auto.max_cost_per_day, the daily spend cap `smithy auto serve` keeps; null when unset.
export function useCap(): number | null {
  const [cap, set] = useState<number | null>(null);
  useEffect(
    () =>
      void loadSettings().then(
        (s) => set(capOf(s.settings)),
        () => {},
      ),
    [],
  );
  return cap;
}

export const capText = (cap: number | null) => (cap == null ? "" : " · auto cap " + usd(cap) + "/day");

// Share is a top-N list as ledger rows: the label, a dot meter against the largest, the value.
function Share({
  title,
  items,
  fmt,
  empty,
}: {
  title: string;
  items: { id: string; label: string; value: number }[];
  fmt: (n: number) => string;
  empty: string;
}) {
  const max = Math.max(0, ...items.map((i) => i.value));
  return (
    <section class="lg-sec" aria-label={title}>
      <h3 class="lg-h">{title}</h3>
      {items.length ? (
        items.map((i) => (
          <div class="lg-kv" key={i.id}>
            <span class="gc-l">{i.label}</span>
            <span>
              <Meter v={max ? i.value / max : 0} n={24} />
              <span class="lg-mono">{fmt(i.value)}</span>
            </span>
          </div>
        ))
      ) : (
        <p class="gc-empty">{empty}</p>
      )}
    </section>
  );
}

// StatsCharts is runs per hour and tok/s by run as dot charts (failed runs in red), then cost and
// tokens by session as ledger rows with dot meters.
export function StatsCharts({ s }: { s: Stats }) {
  const cap = useCap();
  const runs = s.hourly.reduce((a, b) => a + b, 0);
  return (
    <div class="lg-cols charts">
      <section class="lg-sec" aria-label="Runs per hour">
        <h3 class="lg-h">
          Runs per hour
          <span class="sp" />
          <span class="n">
            {runs} in 24 h{s.failed.some((f) => f > 0) ? ` · ${s.failed.reduce((a, b) => a + b, 0)} failed` : ""}
          </span>
        </h3>
        {runs ? (
          <div class="gc-dots">
            <Dots values={s.hourly} bad={s.failed} rows={6} label={`Runs per hour: ${runs} in 24 hours`} />
            <div class="lg-axis">
              <span>24 h ago</span>
              <span>12 h</span>
              <span>now</span>
            </div>
          </div>
        ) : (
          <p class="gc-empty">No runs yet.</p>
        )}
      </section>
      <section class="lg-sec" aria-label="tok/s by run">
        <h3 class="lg-h">
          tok/s by run
          <span class="sp" />
          <span class="n">{s.tps == null ? "" : s.tps.toFixed(0) + " avg"}</span>
        </h3>
        {s.tpsSeries.length ? (
          <div class="gc-dots">
            <Dots values={s.tpsSeries} rows={6} label={`tok/s of the last ${s.tpsSeries.length} runs`} />
          </div>
        ) : (
          <p class="gc-empty">No finished runs yet.</p>
        )}
      </section>
      <Share title={`Cost · ${usd(s.cost)}${capText(cap)}`} items={s.costBy} fmt={usd} empty="No cost reported yet." />
      <Share
        title={`Tokens · ${count(s.input)} in · ${count(s.output)} out`}
        items={s.tokensBy}
        fmt={count}
        empty="No tokens yet."
      />
    </div>
  );
}
