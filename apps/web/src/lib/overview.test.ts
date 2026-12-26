import { describe, expect, it } from "vitest";
import { overview, wallUnit } from "./overview";

const view = {
  name: "Overview",
  meaning: "",
  cols: ["", ""],
  rows: [
    { cells: ["Watcher", ""], head: true },
    { cells: ["state", "watching"] },
    { cells: ["Workers", ""], head: true },
    { cells: ["working", "5"] },
    { cells: ["waiting", "2"] },
    { cells: ["done, last 7 days", "1,200"] },
    { cells: ["Disk", ""], head: true },
    { cells: ["free", "2G"] },
  ],
};

describe("overview", () => {
  it("reads the tiles and keeps what it has no place for", () => {
    const o = overview(view);
    expect(o.n.working).toBe(5);
    expect(o.watcher).toHaveLength(1);
    expect(o.done?.cells[1]).toBe("1,200");
    expect(o.rest.map((s) => [s.title, s.rows.length])).toEqual([
      ["Workers", 1],
      ["Disk", 1],
    ]);
  });
  it("scales the wall to nine squares", () => {
    expect([[0], [9], [10], [40]].map(wallUnit)).toEqual([1, 1, 2, 5]);
  });
});
