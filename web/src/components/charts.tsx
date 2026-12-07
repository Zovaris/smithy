// `smithy stats` for the web, drawn with Sephiro's text-glyph charts: the TUI's look.
import { GlyphBars, GlyphSparkline } from "@zovaris/sephiro/glyph-chart";
import "@zovaris/sephiro/css/glyph-chart.css";
import "./charts.css";
import { Area } from "./area";
import { useEffect, useState } from "preact/hooks";
import { loadSettings } from "../lib/actions";
import { capOf, count, type Stats, usd } from "../lib/stats";

// useCap is auto.max_cost_per_day, the daily spend cap `smithy auto serve` keeps; null when unset.
export function useCap(): number | null {
  const [cap, set] = useState<number | null>(null);
  useEffect(() => void loadSettings().then((s) => set(capOf(s.settings)), () => {}), []);
  return cap;
}

export const capText = (cap: number | null) => (cap == null ? "" : " · auto cap " + usd(cap) + "/day");

export { glyphSparkline as spark } from "@zovaris/sephiro/glyph-chart";

// StatsCharts is runs per hour (an area, failed runs in red), tok/s, cost and tokens.
export function StatsCharts({ s }: { s: Stats }) {
  const cap = useCap();
  return (
    <div class="charts">
      <div class="gc">
        <Area title={`Runs per hour · ${s.hourly.reduce((a, b) => a + b, 0)} in 24 h`} values={s.hourly} errors={s.failed} unit=" this hour" empty="No runs yet." />
      </div>
      <figure class="gc">
        <figcaption>tok/s by run</figcaption>
        <GlyphSparkline label="tok/s by run" values={s.tpsSeries} valueText={s.tps == null ? "?" : s.tps.toFixed(0) + " avg"} empty="No finished runs yet." />
      </figure>
      <figure class="gc">
        <figcaption>Cost · {usd(s.cost)}{capText(cap)}</figcaption>
        <GlyphBars label="Cost by session" items={s.costBy} width={16} formatValue={(n) => usd(n)} empty="No cost reported yet." />
      </figure>
      <figure class="gc">
        <figcaption>Tokens · {count(s.input)} in · {count(s.output)} out</figcaption>
        <GlyphBars label="Tokens by session" items={s.tokensBy} width={16} formatValue={count} empty="No tokens yet." />
      </figure>
    </div>
  );
}
