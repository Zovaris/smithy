// Tokens and cost as GET /v1/usage tallies them, by agent and by model.
import { getJSON } from "./client";
import { zoned } from "./period";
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
/** HourUse is what one hour of today cost, by agent; at is when it starts. */
export type HourUse = { at: string; agents: Record<string, number> };
export type Tallies = { today: Tally; week: Tally; month: Tally; hours?: HourUse[] };

export const loadTallies = (all: boolean) => getJSON<Tallies>(zoned(scoped("/v1/usage", all)));

export const tokens = (u: Use) => u.input_tokens + u.output_tokens + u.cache_read_tokens + u.cache_write_tokens;

/** cached is the share of the input served from cache, null when the agent does not say. */
export function cached(u: Use): number | null {
  const input = u.input_tokens + u.cache_read_tokens + u.cache_write_tokens;
  if (!input || (u.cache_read_incomplete && !u.cache_read_tokens)) return null;
  return Math.round((u.cache_read_tokens / input) * 100);
}

/** ranked is the entries of a tally that used something, the most tokens first. */
export const ranked = (m: Record<string, Use> | null) =>
  Object.entries(m ?? {})
    .filter(([, u]) => tokens(u) || u.cost_usd)
    .sort((a, b) => tokens(b[1]) - tokens(a[1]));

// The agents with a colour of their own in the charts, in the order they stack. The rest share one.
const OWN = ["claude", "codex", "opencode", "agy"];

/** perAgent is the cost of each hour as one series for each agent that spent. */
export function perAgent(hours: HourUse[]): { agent: string; values: number[] }[] {
  const rest = (h: HourUse) =>
    Object.entries(h.agents).reduce((a, [name, cost]) => (OWN.includes(name) ? a : a + cost), 0);
  return [
    ...OWN.map((agent) => ({ agent, values: hours.map((h) => h.agents[agent] ?? 0) })),
    { agent: "", values: hours.map(rest) },
  ].filter((s) => s.values.some((v) => v > 0));
}

/** money is an amount of at most top: in cents while top is under a dollar. */
export const money = (n: number, top: number) =>
  !n ? "0" : top < 1 ? Number((n * 100).toFixed(1)) + "¢" : "$" + n.toFixed(2);
