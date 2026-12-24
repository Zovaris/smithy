// Tokens and cost as GET /v1/usage tallies them, by agent and by model.
import { getJSON } from "./client";
import { scoped } from "./scope";

export type Use = {
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_write_tokens: number;
  cache_read_incomplete?: boolean;
  cost_usd?: number;
};
export type Tally = {
  total: Use;
  agents: Record<string, Use> | null;
  models: Record<string, Use> | null;
  runs: number;
};
export type Tallies = { today: Tally; week: Tally; month: Tally };

export const loadTallies = (all: boolean) => getJSON<Tallies>(scoped("/v1/usage", all));

export const tokens = (u: Use) => u.input_tokens + u.output_tokens + u.cache_read_tokens + u.cache_write_tokens;

/** cached is the share of the input served from cache, null when the agent does not say. */
export function cached(u: Use): number | null {
  const input = u.input_tokens + u.cache_read_tokens + u.cache_write_tokens;
  if (!input || (u.cache_read_incomplete && !u.cache_read_tokens)) return null;
  return Math.round((u.cache_read_tokens / input) * 100);
}

/** ranked is the entries of a tally, the most tokens first. */
export const ranked = (m: Record<string, Use> | null) =>
  Object.entries(m ?? {}).sort((a, b) => tokens(b[1]) - tokens(a[1]));
