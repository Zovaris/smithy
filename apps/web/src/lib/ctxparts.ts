// The /context split, loaded with the view: the report's categories balanced to the measured
// prompt (apps/cli/internal/agent/usage.Balance), then the autocompact buffer and free space.
import { type Item, type Report } from "./context";

export function balance(parts: Item[], used: number): Item[] {
  const out = parts.filter((p) => p.tokens > 0).map((p) => ({ ...p }));
  const est = out.reduce((n, p) => n + p.tokens, 0);
  if (used <= 0 || est === used) return out;
  if (!est) return [{ name: "Other", tokens: used }];
  const r = used - est;
  if (r > 0 && r * 10 <= used) return [...out, { name: "Other", tokens: r }];
  let total = 0,
    big = 0;
  out.forEach((p, i) => {
    p.tokens = Math.floor((p.tokens * used) / est);
    total += p.tokens;
    if (p.tokens > out[big].tokens) big = i;
  });
  out[big].tokens += used - total;
  return out.filter((p) => p.tokens > 0);
}

const categories = (r: Report): Item[] =>
  r.parts?.length
    ? r.parts
    : [
        { name: "System prompt", tokens: r.system ?? 0 },
        ...(r.tools_known ? [{ name: "Built-in tools", tokens: r.tools ?? 0 }] : []),
        ...(r.skills_known ? [{ name: "Skills", tokens: r.skills ?? 0 }] : []),
        { name: "Messages", tokens: r.history ?? 0 },
      ];

export type Row = Item & { pct: string; big?: boolean; kind?: "reserved" | "free" };

// rows is one legend row per non-empty category, the largest marked big, then the buffer and
// free space; empty when the daemon sent no split. With no known window it is the categories alone.
export function rows(r: Report, used: number, window: number, est = false): Row[] {
  if (!r.breakdown) return [];
  const p = (n: number) => (window ? ((n * 100) / window).toFixed(1) + "%" : "");
  const parts = balance(categories(r), est ? 0 : used);
  const big = parts.reduce((b, x, i) => (x.tokens > parts[b].tokens ? i : b), 0);
  const out: Row[] = parts.map((x, i) => ({ ...x, pct: p(x.tokens), big: i === big }));
  if (!window) return out;
  const reserved = r.reserved ?? 0;
  if (reserved > 0)
    out.push({ name: "Autocompact buffer", tokens: reserved, pct: p(reserved), big: false, kind: "reserved" });
  const free = window - used - reserved;
  if (free > 0) out.push({ name: "Free space", tokens: free, pct: p(free), big: false, kind: "free" });
  return out;
}
