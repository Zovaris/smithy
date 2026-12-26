import { describe, expect, it } from "vitest";
import { apart, deltas, headline, pair, taskName, type Compare, type Run } from "./bench";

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
  it("says how a run did against the other, by their names", () => {
    const names: [string, string] = ["codex", "claude"];
    expect(headline(c([], []), names)).toBe("Both runs pass the same tasks");
    expect(headline(c(["a"], []), names)).toBe("claude: 1 more task than codex");
    expect(headline(c([], ["a", "b"]), names)).toBe("claude: 2 fewer tasks than codex");
    expect(headline(c(["a"], ["b"]), names)).toBe("Both runs pass as many, not the same ones");
    expect(deltas(c([], []))).toBe("Pass rate +10 points, time -12s, tokens +40, cost -$0.50");
  });
  it("names two runs by the first thing that tells them apart", () => {
    const r = (o: Partial<Run>) => ({ agent: "claude", started: "2026-12-24 10:05", ...o }) as Run;
    expect(apart(r({}), r({ agent: "acp:codex", model: "x" }))).toEqual(["claude", "codex"]);
    expect(apart(r({ model: "opus" }), r({}))).toEqual(["opus", "default model"]);
    expect(apart(r({ skills: "0.33.0" }), r({}))).toEqual(["skills 0.33.0", "no skills"]);
    expect(apart(r({}), r({ started: "2026-12-23 09:00" }))).toEqual(["Dec 24 10:05", "Dec 23 09:00"]);
  });
  it("opens with the newest against the one before", () => {
    const r = (id: string) => ({ id }) as Run;
    expect(pair([r("2"), r("1")])).toEqual(["1", "2"]);
    expect(pair([r("1")])).toEqual(["1", "1"]);
    expect(pair([])).toEqual(["", ""]);
  });
});
