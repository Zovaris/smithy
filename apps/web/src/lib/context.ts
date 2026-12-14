// The context in use, one source for the composer, the sidebar and /context: the last measured
// turn (or a later estimate after a compaction) from the store, the window from the daemon.
import type { Cache } from "./store";

export type Ctx = { used: number; est?: boolean };
export type Item = { name: string; tokens: number };
export type Report = {
  model?: string;
  window?: number;
  used?: number;
  estimated?: boolean;
  breakdown?: boolean;
  parts?: Item[];
  system?: number;
  tools?: number;
  skills?: number;
  history?: number;
  tools_known?: boolean;
  skills_known?: boolean;
  reserved?: number;
  // limit_from is the context limit level (model, provider or global) that capped window.
  limit_from?: string;
};

export const kilo = (n: number) =>
  n >= 1e6 ? (n / 1e6).toFixed(1) + "M" : n >= 1e3 ? (n / 1e3).toFixed(1) + "k" : String(n);
export const pct = (used: number, window: number) => Math.round((used * 100) / window);

// hit is the turn's cache hit rate in percent; undefined when the agent reports no cache reads.
export function hit(c?: Cache): number | undefined {
  if (!c) return;
  const r = c.cache_read_tokens ?? 0,
    all = (c.input_tokens ?? 0) + r + (c.cache_write_tokens ?? 0);
  if (all <= 0 || c.cache_read_incomplete || (!c.cache_read_known && !r)) return;
  return Math.round((100 * r) / all);
}

// cacheRow is the side panel's Cache value: the hit rate, then how long the cache stays warm
// ("warm 4m 12s", "≥ 4m" for a provider's floor, "expired"); undefined without a hit rate.
export function cacheRow(c: Cache | undefined, now: number): string | undefined {
  const h = hit(c);
  if (h == null) return;
  const at = c?.cache_expires_at ? Date.parse(c.cache_expires_at) : NaN;
  if (Number.isNaN(at)) return `${h}%`;
  const left = Math.floor((at - now) / 1000);
  if (left <= 0) return `${h}% · expired`;
  if (c?.cache_expiry_minimum) return `${h}% · ≥ ${Math.floor(left / 60)}m`;
  const m = Math.floor(left / 60),
    sec = left % 60;
  return `${h}% · warm ${m ? `${m}m ${sec}s` : `${sec}s`}`;
}

// telemetry is the composer's "12% ctx · cache 85%"; unknown parts are left out, ~ marks an estimate.
export function telemetry(c: Ctx | undefined, window: number, cache?: Cache): string {
  const out: string[] = [];
  if (c?.used) out.push((c.est ? "~" : "") + (window ? pct(c.used, window) + "%" : kilo(c.used)) + " ctx");
  const h = hit(cache);
  if (h != null) out.push(`cache ${h}%`);
  return out.join(" · ");
}
