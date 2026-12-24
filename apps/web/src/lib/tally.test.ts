import { describe, expect, it } from "vitest";
import { cached, ranked, type Use } from "./tally";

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
});
