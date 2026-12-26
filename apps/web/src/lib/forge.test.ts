import { describe, expect, it } from "vitest";
import { cellsOf, change, sections, tidyForge, toneClass, usedCols } from "./forge";
import type { StatsReport } from "./api.gen";

describe("forge", () => {
  it("maps a row tone to the harness status colors", () => {
    expect(toneClass("ok")).toBe("tone-ok");
    expect(toneClass("err")).toBe("tone-err");
    expect(toneClass(undefined)).toBe("");
    expect(toneClass("nope")).toBe("");
  });
  it("keys a row's cells by column index", () => {
    expect(cellsOf({ cells: ["a", "b"] }, 3)).toEqual({ c0: "a", c1: "b", c2: "" });
  });
  it("reads null lists from the daemon as empty ones", () => {
    const r = tidyForge({
      views: [{ name: "Incoming", meaning: "", cols: null, rows: null }],
    } as unknown as StatsReport);
    expect(r.views[0].rows).toEqual([]);
    expect(r.views[0].cols).toEqual([]);
    expect(tidyForge({ views: null } as unknown as StatsReport).views).toEqual([]);
    expect(
      tidyForge({ views: [{ name: "x", meaning: "", cols: ["a"], rows: [{ cells: null }] }] } as unknown as StatsReport)
        .views[0].rows[0].cells,
    ).toEqual([]);
  });
  it("splits rows into sections at heading rows", () => {
    const s = sections([
      { cells: ["a"] },
      { cells: ["Skipped", ""], head: true },
      { cells: ["b"] },
      { cells: ["Empty"], head: true },
    ]);
    expect(s).toEqual([
      { title: "", rows: [{ cells: ["a"] }] },
      { title: "Skipped", rows: [{ cells: ["b"] }] },
    ]);
  });
  it("drops columns that hold only blanks and dashes", () => {
    expect(
      usedCols(["issue", "model", "", "speed"], [{ cells: ["1", "-", "", ""] }, { cells: ["2", "", "", " - "] }]),
    ).toEqual([0, 2]);
  });
  it("says a count's change against the period before", () => {
    const day = "the day before";
    expect(change(112, 100, day)).toBe("↑ 12% vs the day before");
    expect(change(3, 5, day)).toBe("↓ 40% vs the day before");
    expect(change(4, 4, day)).toBe("same as the day before");
    expect(change(1001, 1000, day)).toBe("about the same as the day before");
    expect(change(2, 0, "the 7 days before")).toBe("none the 7 days before");
    expect(change(NaN, 1, day)).toBe("");
    expect(change(0, 0, day)).toBe("");
  });
});
