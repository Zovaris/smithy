import { describe, expect, it } from "vitest";
import { deltas, headline, pair, taskName, type Compare, type Run } from "./bench";

const c = (fixed: string[], regressed: string[]): Compare => ({
  pass_rate_delta: 0.1,
  seconds_delta: -12,
  tokens_delta: 40,
  cost_delta: -0.5,
  fixed,
  regressed,
  rows: [],
});

describe("bench", () => {
  it("names a task", () => expect(taskName("bug-leap-year")).toBe("Leap year"));
  it("says how the second run did", () => {
    expect(headline(c([], []))).toBe("Both runs pass the same tasks");
    expect(headline(c(["a"], []))).toBe("The second run passes 1 more task");
    expect(headline(c([], ["a", "b"]))).toBe("The second run passes 2 fewer tasks");
    expect(headline(c(["a"], ["b"]))).toBe("Both runs pass as many, not the same ones");
    expect(deltas(c([], []))).toBe("Pass rate +10 points, time -12s, tokens +40, cost -$0.50");
  });
  it("opens with the newest against the one before", () => {
    const r = (id: string) => ({ id }) as Run;
    expect(pair([r("2"), r("1")])).toEqual(["1", "2"]);
    expect(pair([r("1")])).toEqual(["1", "1"]);
    expect(pair([])).toEqual(["", ""]);
  });
});
