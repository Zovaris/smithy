// The Stats Overview out of the daemon's label and value rows.
import type { StatsRow, StatsView } from "./api.gen";
import { sections, type Section } from "./forge";

export function overview(view: StatsView) {
  const all = sections(view.rows);
  const take = (title: RegExp) => all.find((s) => title.test(s.title))?.rows ?? [];
  const workers = take(/^workers/i);
  const row = (label: string) => workers.find((r) => r.cells[0] === label);
  const n = (label: string) => Number((row(label)?.cells[1] ?? "0").replace(/,/g, "")) || 0;
  const named = /^(watcher|workers|ci|lead time)\b/i;
  // Workers rows the tiles and the chart do not show stay under their own heading.
  const shown = /^(working|stuck|ready|CI running|launched, .*|done, .*)$/;
  const rest: Section[] = [
    { title: "Workers", rows: workers.filter((r) => !shown.test(r.cells[0]) && r.cells[1] !== "0") },
    // What waits for you is the second tile.
    ...all.filter((s) => !named.test(s.title) && !/^needs you/i.test(s.title)),
  ].filter((s) => s.rows.length);
  return {
    watcher: take(/^watcher/i),
    lead: [...take(/^lead time/i), ...take(/^ci\b/i)] as StatsRow[],
    done: workers.find((r) => r.cells[0].startsWith("done, ")),
    launched: workers.find((r) => r.cells[0].startsWith("launched, ")),
    n: { working: n("working"), stuck: n("stuck"), ready: n("ready"), ci: n("CI running") },
    rest,
  };
}

/** wallUnit is how many sessions a square of the wall stands for, so the fullest column fits in 9. */
export const wallUnit = (c: number[]) => Math.max(1, Math.ceil(Math.max(0, ...c) / 9));
