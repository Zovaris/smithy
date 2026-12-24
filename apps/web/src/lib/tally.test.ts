import { describe, expect, it } from "vitest";
import { cached, money, perAgent, ranked, type Use } from "./tally";

const u = (over: Partial<Use>): Use => ({
  input_tokens: 0,
  output_tokens: 0,
  cache_read_tokens: 0,
  cache_write_tokens: 0,
  ...over,
});

describe("tally", () => {
  it("says the share served from cache only when it is known", () => {
    expect(cached(u({ input_tokens: 20, cache_read_tokens: 80 }))).toBe(80);
    expect(cached(u({ input_tokens: 20 }))).toBe(0);
    expect(cached(u({ input_tokens: 20, cache_read_incomplete: true }))).toBeNull();
    expect(cached(u({}))).toBeNull();
  });
  it("puts the most tokens first", () => {
    expect(ranked({ a: u({ input_tokens: 1 }), b: u({ output_tokens: 5 }) }).map(([k]) => k)).toEqual(["b", "a"]);
    expect(ranked(null)).toEqual([]);
  });
  it("leaves out what used nothing", () => {
    expect(ranked({ a: u({}), b: u({ cost_usd: 0.1 }) }).map(([k]) => k)).toEqual(["b"]);
  });
  it("splits each hour by agent, those without a colour of their own together", () => {
    const at = "2026-12-24T09:00:00Z";
    const l = perAgent([
      { at, agents: { codex: 0.1, claude: 0.2 } },
      { at, agents: { grok: 0.1, unknown: 0.3 } },
    ]);
    expect(l.map((s) => s.agent)).toEqual(["claude", "codex", ""]);
    expect(l[0].values).toEqual([0.2, 0]);
    expect(l[2].values[1]).toBeCloseTo(0.4);
    expect(perAgent([{ at, agents: {} }])).toEqual([]);
  });
  it("writes a small amount in cents", () => {
    expect([money(0, 0.2), money(0.05, 0.2), money(0.004, 0.2), money(0.5, 3)]).toEqual(["0", "5¢", "0.4¢", "$0.50"]);
  });
});
