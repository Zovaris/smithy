// The charts of Stats: plain HTML in the kit's style, one axis, read by pointing, tapping or with
// the arrow keys.
import { useEffect, useState } from "preact/hooks";
import { loadSettings } from "../lib/actions";
import { ceilTo } from "../lib/chart";
import { capOf, usd } from "../lib/stats";
import { Read } from "./read";
import "./charts.css";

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

export type Series = { name: string; cls: string; values: number[] };

/** Columns draws one column per label, its series stacked from the bottom. */
export function Columns({
  label,
  labels,
  ticks,
  series,
  fmt = String,
}: {
  label: string;
  labels: string[];
  // ticks is the words under the chart, one per column; "" leaves it bare.
  ticks: string[];
  series: Series[];
  fmt?: (n: number) => string;
}) {
  const [at, setAt] = useState(-1);
  const sum = labels.map((_, i) => series.reduce((a, s) => a + (s.values[i] ?? 0), 0));
  const top = ceilTo(Math.max(0, ...sum), sum.every(Number.isInteger));
  const say = (i: number) =>
    i < 0
      ? ""
      : `${labels[i]}: ${series.length > 1 ? series.map((s) => `${fmt(s.values[i] ?? 0)} ${s.name}`).join(", ") : fmt(sum[i])}`;
  return (
    <>
      {series.length > 1 && (
        <p class="legend charts-legend">
          {series.map((s) => (
            <span>
              <i class={s.cls} />
              {s.name}
            </span>
          ))}
        </p>
      )}
      <Read n={labels.length} at={at} set={setAt} text={say(at)} label={label} cls="chart charts-cols">
        <div class="y" aria-hidden="true">
          {[top, (top / 3) * 2, top / 3, 0].map((v) => (
            <span>{fmt(v)}</span>
          ))}
        </div>
        <div class="plot" aria-hidden="true">
          {labels.map((l, i) => (
            <div
              class={`cl ${at === i ? "on" : ""}`}
              onPointerEnter={(e) => e.pointerType === "mouse" && setAt(i)}
              onClick={() => setAt(i)}
            >
              <div>
                {[...series]
                  .reverse()
                  .map((s) =>
                    s.values[i] > 0 ? <u class={s.cls} style={{ height: (s.values[i] / top) * 100 + "%" }} /> : null,
                  )}
              </div>
              <small>{ticks[i]}</small>
              {at === i && (
                <div class={`tip ${i > labels.length / 2 ? "lft" : ""}`}>
                  <b>
                    {l}
                    {series.length === 1 && ": " + fmt(sum[i])}
                  </b>
                  {series.length > 1 &&
                    series.map((s) => (
                      <span>
                        <i class={s.cls} />
                        {s.name}
                        <em>{fmt(s.values[i] ?? 0)}</em>
                      </span>
                    ))}
                </div>
              )}
            </div>
          ))}
        </div>
      </Read>
    </>
  );
}

/** Shares is a short ranking: the name, its bar against the largest, its value. */
export function Shares({
  items,
  fmt,
  empty,
  href,
}: {
  items: { id: string; label: string; value: number }[];
  fmt: (n: number) => string;
  empty: string;
  href: (id: string) => string;
}) {
  const max = Math.max(0, ...items.map((i) => i.value));
  if (!items.length) return <p class="charts-none">{empty}</p>;
  return (
    <ul class="charts-shares">
      {items.map((i) => (
        <li key={i.id}>
          <a href={href(i.id)} class="cut" title={i.label}>
            {i.label}
          </a>
          <i aria-hidden="true">
            <u style={{ width: (max ? (i.value / max) * 100 : 0) + "%" }} />
          </i>
          <b>{fmt(i.value)}</b>
        </li>
      ))}
    </ul>
  );
}
