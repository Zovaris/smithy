// The forge's views from GET /v1/stats (Overview, Agents, Incoming, Decisions…): the tables
// /stats shows in the TUI, shaped by the daemon so both render the same rows.
import { getJSON } from "./client";
import type { StatsReport, StatsRow } from "./api.gen";
import { scoped } from "./scope";

export const loadForge = (all?: boolean) => getJSON<StatsReport>(scoped("/v1/stats", all));

const TONES = new Set(["ok", "warn", "err", "accent", "muted"]);

// toneClass is the class that colors a row's status cell: tone-ok, tone-warn, tone-err…
export const toneClass = (t?: string) => (t && TONES.has(t) ? "tone-" + t : "");

// cellsOf keys a row's cells c0…cN for the table, padding missing ones.
export function cellsOf(r: Pick<StatsRow, "cells">, n: number): Record<string, string> {
  const out: Record<string, string> = {};
  for (let i = 0; i < n; i++) out["c" + i] = r.cells[i] ?? "";
  return out;
}
