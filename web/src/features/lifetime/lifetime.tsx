// Lifetime: what you have done with smithy, from the events log. Loaded as its own chunk when the
// Agents page shows it, so the first load stays the same size.
import { MetricTable } from "@zovaris/sephiro/metric-table";
import { Stat } from "@zovaris/sephiro/stat";
import "@zovaris/sephiro/css/metric-table.css";
import "@zovaris/sephiro/css/stat.css";
import "./lifetime.css";
import { useEffect, useRef, useState } from "preact/hooks";
import { columns, type Day, dayLine, type Life, loadLife, months, tiles, weekRows, weeksFor } from "./model";

const wd = ["", "Mon", "", "Wed", "", "Fri", ""];

// Heat is one cell per day, weekdays down and weeks across, the newest week on the right. It is
// one tab stop: arrow keys walk the days, and hover or focus shows the day below the grid.
function Heat({ series, weeks }: { series: Day[]; weeks: number }) {
  const first = Math.max(0, Math.ceil(series.length / 7) - weeks) * 7;
  const shown = series.slice(first);
  const [sel, setSel] = useState(shown.length - 1);
  const grid = useRef<HTMLDivElement>(null);
  const at = Math.min(sel, shown.length - 1);
  const go = (i: number) => {
    const n = Math.max(0, Math.min(shown.length - 1, i));
    setSel(n);
    (grid.current?.children[n] as HTMLElement | undefined)?.focus();
  };
  const key = (e: KeyboardEvent) => {
    const step = { ArrowLeft: -7, ArrowRight: 7, ArrowUp: -1, ArrowDown: 1, Home: -at, End: shown.length } as Record<string, number>;
    if (!(e.key in step)) return;
    e.preventDefault();
    go(at + step[e.key]);
  };
  const cols = Math.ceil(shown.length / 7);
  return (
    <div class="heat" style={{ "--weeks": cols }}>
      <div class="heat-months" aria-hidden="true">
        {months(shown).map((m) => <span style={{ gridColumn: m.col + 1 }}>{m.label}</span>)}
      </div>
      <div class="heat-days" aria-hidden="true">{wd.map((d) => <span>{d}</span>)}</div>
      <div class="heat-grid" ref={grid} role="group" aria-label="Tokens per day, arrow keys move by day and week" onKeyDown={key}>
        {shown.map((d, i) => (
          <button
            type="button"
            class="heat-cell"
            data-level={d.level ?? 0}
            aria-selected={i === at}
            tabIndex={i === at ? 0 : -1}
            title={dayLine(d)}
            aria-label={dayLine(d)}
            onMouseEnter={() => setSel(i)}
            onFocus={() => setSel(i)}
            onClick={() => setSel(i)}
          />
        ))}
      </div>
      <p class="heat-detail" aria-live="polite">{shown[at] && dayLine(shown[at])}</p>
      <div class="heat-legend" aria-hidden="true">
        <span class="t3">Fewer tokens</span>
        {[0, 1, 2, 3, 4].map((l) => <span class="heat-cell" data-level={l} />)}
        <span class="t3">More</span>
      </div>
    </div>
  );
}

export default function Lifetime() {
  const [life, setLife] = useState<Life | null>(null);
  const [err, setErr] = useState("");
  const [weeks, setWeeks] = useState(53);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    loadLife().then(setLife, (e: Error) => setErr(e.message));
  }, []);
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const ro = new ResizeObserver(([e]) => setWeeks(weeksFor(e.contentRect.width)));
    setWeeks(weeksFor(el.clientWidth));
    ro.observe(el);
    return () => ro.disconnect();
  }, [life]);
  if (err) return <p class="hint">Lifetime usage could not load: {err}</p>;
  if (!life) return <p class="hint" aria-busy="true">Reading the events log…</p>;
  return (
    <div class="lifetime">
      <div class="life-stats">
        {tiles(life).map((t) => <Stat className="card" label={t.label} value={t.value} hint={t.hint} />)}
      </div>
      <div>
      <div class="lbl">Activity<span class="sp" /><span class="t3">{life.days_used} active days since {life.first ?? "today"}</span></div>
      <div class="card life-heat" ref={box}>
        <Heat series={life.series} weeks={weeks} />
        <p class="t3 small">Each level is a quarter of your active days, by tokens.</p>
      </div>
      </div>
      <div>
      <div class="lbl">Last 7 days</div>
      <MetricTable className="life-week" label="Last 7 days" columns={weeks < 30 ? columns.filter((c) => c.key !== "input" && c.key !== "cache") : columns} rows={weekRows(life.week)} labels={{ name: "Day" }} />
      </div>
    </div>
  );
}
