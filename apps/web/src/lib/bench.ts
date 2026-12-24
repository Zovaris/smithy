// What the Bench page says about saved `smithy bench run` results.
import { getJSON, postJSON } from "./client";

export type Run = {
  id: string;
  agent: string;
  model?: string;
  skills?: string;
  started: string;
  seconds: number;
  passed: number;
  total: number;
  usage: { cost_usd?: number };
};
export type Result = { pass: boolean; seconds: number; error?: string } | null;
export type Compare = {
  pass_rate_delta: number;
  seconds_delta: number;
  tokens_delta: number;
  cost_delta: number | null;
  regressed: string[];
  fixed: string[];
  rows: { id: string; kind: string; a: Result; b: Result }[];
};
export type Status = { running: boolean; agent?: string; model?: string; error?: string; log?: string };

export const loadRuns = () => getJSON<Run[]>("/v1/bench");
export const loadCompare = (a: string, b: string) =>
  getJSON<Compare>(`/v1/bench/compare?a=${encodeURIComponent(a)}&b=${encodeURIComponent(b)}`);
export const loadStatus = () => getJSON<Status>("/v1/bench/status");
export const startBench = (agent: string) => postJSON("/v1/bench/run", { agent });

/** taskName is a task's id in words: "bug-leap-year" is "Leap year". */
export function taskName(id: string): string {
  const w = id.split("-").slice(1).join(" ") || id;
  return w.charAt(0).toUpperCase() + w.slice(1);
}

export const cost = (u: Run["usage"]) => (u.cost_usd == null ? "cost unknown" : "$" + u.cost_usd.toFixed(2));
export const took = (seconds: number) =>
  seconds < 90 ? Math.round(seconds) + " seconds" : Math.round(seconds / 60) + " minutes";

/** headline says how run b did against run a. */
export function headline(c: Compare): string {
  const n = c.fixed.length - c.regressed.length;
  if (!c.fixed.length && !c.regressed.length) return "Both runs pass the same tasks";
  if (!n) return "Both runs pass as many, not the same ones";
  const k = Math.abs(n);
  return `The second run passes ${k} ${n > 0 ? "more" : "fewer"} ${k === 1 ? "task" : "tasks"}`;
}

const sign = (n: number, d = 0) => (n >= 0 ? "+" : "") + n.toFixed(d);
/** deltas is run b less run a, in words. */
export const deltas = (c: Compare) =>
  [
    `Pass rate ${sign(c.pass_rate_delta * 100)} points`,
    `time ${sign(c.seconds_delta)}s`,
    `tokens ${sign(c.tokens_delta)}`,
    c.cost_delta == null ? "cost unknown" : `cost ${c.cost_delta < 0 ? "-" : "+"}$${Math.abs(c.cost_delta).toFixed(2)}`,
  ].join(", ");

/** pair is the two runs a page opens with: the newest against the one before it. */
export const pair = (runs: Run[]): [string, string] => [runs[1]?.id ?? runs[0]?.id ?? "", runs[0]?.id ?? ""];
