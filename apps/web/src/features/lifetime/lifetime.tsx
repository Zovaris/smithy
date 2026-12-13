import "../../components/plain.css";
// Lifetime: what you have done with smithy, from the events log. Loaded as its own chunk when the
// Agents page shows it, so the first load stays the same size.
import { ActivityHeatmap } from "@zovaris/sephiro/activity-heatmap";
import { MetricTable } from "@zovaris/sephiro/metric-table";
import { Notice } from "@zovaris/sephiro/notice";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import { Loading } from "../../components/loading";
import "../../components/ledger.css";
import "@zovaris/sephiro/css/activity-heatmap.css";
import "@zovaris/sephiro/css/metric-table.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/section-header.css";
import "./lifetime.css";
import { useEffect, useRef, useState } from "preact/hooks";
import { columns, type Day, kilo, type Life, loadLife, tiles, total, weekRows, weeksFor } from "./model";

// Heat is the day heatmap. The daemon sets each day's level (a quarter of your active days, by
// tokens), so the level goes in as the count against a max of 4 and the tooltip carries the numbers.
function Heat({ series, weeks }: { series: Day[]; weeks: number }) {
  const by = new Map(series.map((d) => [d.day, d]));
  return (
    <ActivityHeatmap
      days={series.map((d) => ({ date: d.day, count: d.level ?? 0 }))}
      weeks={weeks}
      end={series[series.length - 1]?.day}
      max={4}
      label="Tokens per day"
      labels={{ events: (n) => (n ? `activity level ${n} of 4` : "no activity"), less: "Fewer tokens", more: "More" }}
      detail={(day) => {
        const d = by.get(day.date);
        if (!d || !total(d)) return undefined;
        return {
          rows: [
            { label: "tokens", value: kilo(total(d)), tone: "accent" },
            { label: "sessions", value: d.sessions ?? 0 },
            { label: "messages", value: d.runs ?? 0 },
            { label: "cost", value: "$" + (d.cost ?? 0).toFixed(2) },
          ],
        };
      }}
    />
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
    // The new column count resizes the box itself, so it applies on the next frame: set inside
    // the callback, WebKit reports a ResizeObserver loop.
    let f = 0;
    const ro = new ResizeObserver(([e]) => {
      cancelAnimationFrame(f);
      f = requestAnimationFrame(() => setWeeks(weeksFor(e.contentRect.width)));
    });
    setWeeks(weeksFor(el.clientWidth));
    ro.observe(el);
    return () => (cancelAnimationFrame(f), ro.disconnect());
  }, [life]);
  if (err) return <Notice variant="danger">Lifetime usage could not load: {err}</Notice>;
  if (!life) return <Loading page={false} label="Reading the events log" />;
  return (
    <div class="lifetime">
      <dl class="lg-kpis life-stats">
        {tiles(life).map((t) => (
          <div class="lg-kpi">
            <dt>{t.label}</dt>
            <dd class="v">{t.value}</dd>
            {t.hint && <dd class="d">{t.hint}</dd>}
          </div>
        ))}
      </dl>
      <div>
        <SectionHeader
          as="h3"
          title="Activity"
          actions={
            <span class="t3 small">
              {life.days_used} active days since {life.first ?? "today"}
            </span>
          }
        />
        <div class="life-heat" ref={box}>
          <Heat series={life.series} weeks={weeks} />
          <p class="t3 small">Each level is a quarter of your active days, by tokens.</p>
        </div>
      </div>
      <div>
        <SectionHeader as="h3" title="Last 7 days" />
        <MetricTable
          className="life-week"
          label="Last 7 days"
          columns={weeks < 30 ? columns.filter((c) => c.key !== "input" && c.key !== "cache") : columns}
          rows={weekRows(life.week)}
          labels={{ name: "Day" }}
        />
      </div>
    </div>
  );
}
