// The forge's views from GET /v1/stats (Overview, Agents, Incoming, Decisions…): the tables
// /stats shows in the TUI, shaped by the daemon so both render the same rows.
import { getJSON } from "./client";
import type { StatsReport, StatsRow } from "./api.gen";
import { scoped } from "./scope";

export const loadForge = (all?: boolean) => getJSON<StatsReport>(scoped("/v1/stats", all)).then(tidyForge);

// tidyForge turns the lists an older daemon sends as null (views, cols, rows, cells) into empty ones.
export function tidyForge(r: StatsReport): StatsReport {
  const views = (r?.views ?? []).map((v) => ({
    ...v,
    cols: v.cols ?? [],
    rows: (v.rows ?? []).map((x) => ({ ...x, cells: x.cells ?? [] })),
  }));
  return { ...r, views };
}

export type Section = { title: string; rows: StatsRow[] };

// sections splits a view's rows at its heading rows: each heading starts a titled section; the
// rows before the first heading form an untitled one. Empty sections are dropped.
export function sections(rows: StatsRow[]): Section[] {
  const out: Section[] = [{ title: "", rows: [] }];
  for (const r of rows) {
    if (r.head) out.push({ title: r.cells.filter(Boolean).join(" "), rows: [] });
    else out[out.length - 1].rows.push(r);
  }
  return out.filter((x) => x.rows.length);
}

// usedCols are the indexes of the columns that hold a value in at least one row: a column of
// only blanks and dashes says nothing, so the table leaves it out. Unnamed columns always stay.
export function usedCols(cols: string[], rows: StatsRow[]): number[] {
  const said = (v = "") => v.trim() !== "" && v.trim() !== "-";
  return cols.map((_, i) => i).filter((i) => cols[i] === "" || rows.some((r) => said(r.cells[i])));
}

const TONES = new Set(["ok", "warn", "err", "accent", "muted"]);

// toneClass is the class that colors a row's status cell: tone-ok, tone-warn, tone-err…
export const toneClass = (t?: string) => (t && TONES.has(t) ? "tone-" + t : "");

// cellsOf keys a row's cells c0…cN for the table, padding missing ones.
export function cellsOf(r: Pick<StatsRow, "cells">, n: number): Record<string, string> {
  const out: Record<string, string> = {};
  for (let i = 0; i < n; i++) out["c" + i] = r.cells[i] ?? "";
  return out;
}

// change is a count against the period before: "↑ 12% vs prev", "↓ 40% vs prev", "same as prev",
// or "new vs 0 prev" when there was nothing before.
export function change(now: number, prev: number): string {
  if (!Number.isFinite(now) || !Number.isFinite(prev)) return "";
  if (now === prev) return "same as prev";
  if (prev === 0) return "new vs 0 prev";
  const p = Math.round(((now - prev) / prev) * 100);
  return (p > 0 ? "↑ " : "↓ ") + Math.abs(p) + "% vs prev";
}
