import { describe, expect, it } from "vitest";
import type { Mark } from "../lib/automations";
import { nameFrom, near } from "./day";

const at = (h: number, m = 0, past = false): Mark => ({
  name: `${h}:${m}`,
  at: new Date(2026, 0, 5, h, m),
  past,
  bad: false,
});
const names = (l: Mark[][]) => l.map((g) => g.map((m) => m.name));

describe("near", () => {
  it("puts runs at the same time in one group and leaves the far ones alone", () => {
    expect(names(near([at(9), at(9), at(9, 20), at(17)], 4))).toEqual([["9:0", "9:0", "9:20"], ["17:0"]]);
  });
  it("measures from the first of the group, so a busy morning is not one group", () => {
    expect(names(near([at(8), at(8, 40), at(9, 20)], 4))).toEqual([["8:0", "8:40"], ["9:20"]]);
  });
  it("never joins what ran with what will run", () => {
    expect(near([at(9, 0, true), at(9, 1)], 4)).toHaveLength(2);
  });
});

describe("nameFrom", () => {
  it("turns what is typed into a name the daemon takes", () => {
    expect(nameFrom("Morning PRs!")).toBe("morning-prs-");
    expect(nameFrom("--a__b  c")).toBe("a-b-c");
    expect(nameFrom("x".repeat(60))).toHaveLength(43);
  });
});
