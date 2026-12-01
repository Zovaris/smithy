import { describe, expect, it } from "vitest";
import { type Life, dayLine, months, tiles, weekRows, weeksFor } from "./model";

const day = (d: string, n = 0) => ({ day: d, runs: n, sessions: n ? 1 : 0, input: n * 100, cache_read: n * 1000, output: n * 10, cost: n * 0.5, level: n ? 2 : 0 });
const life: Life = {
  tokens: 1_234_567, runs: 42, cost: 12.5, estimated: true, days_used: 9, first: "2025-10-02",
  peak_day: "2026-11-20", peak_tokens: 345_000, streak: 3, longest: 11,
  series: [day("2026-11-29", 1), day("2026-11-30")],
  week: [day("2026-11-24", 2), day("2026-11-25")],
};

describe("lifetime usage", () => {
  it("names each tile with its number and an estimated cost", () => {
    const t = tiles(life);
    expect(t.map((x) => x.label)).toEqual(["Tokens", "Spent, est.", "Peak day", "Days used", "Streak", "First used"]);
    expect(t[0].value).toBe("1.2M");
    expect(t[2].hint).toBe("345.0k tokens");
    expect(t[4].value).toBe("3 days");
    expect(t[4].hint).toBe("longest 11");
  });
  it("sums the week with a total row", () => {
    const r = weekRows(life.week);
    expect(r.at(-1)).toMatchObject({ id: "total", cells: { messages: "2", total: "2.2k" } });
  });
  it("fits fewer weeks on narrow screens", () => {
    expect(weeksFor(1200)).toBe(53);
    expect(weeksFor(334)).toBe(20);
    expect(weeksFor(100)).toBe(8);
  });
  it("says a day's numbers in one line", () => {
    expect(dayLine(life.series[0])).toBe("Sun, Nov 29, 2026: 1.1k tokens · 1 session · 1 messages · $0.50");
    expect(dayLine(life.series[1])).toBe("Mon, Nov 30, 2026: no activity");
  });
  it("labels the columns where a month starts", () => {
    const d = ["2026-10-18", "2026-10-25", "2026-11-01", "2026-11-08"].flatMap((w) => Array.from({ length: 7 }, (_, i) => ({ day: w.slice(0, 8) + String(+w.slice(8) + i).padStart(2, "0") })));
    expect(months(d)).toEqual([{ label: "Nov", col: 2 }]);
  });
});
