import { describe, expect, it } from "vitest";
import { branchOf, byState, filled, launches, markOf, perDay, sentence, share, spent } from "./ledger";
import type { Sess } from "./store";

const sess = (id: string, dir: string, status: Sess["status"], created: string, cost = 0): Sess => ({
  id,
  agent: "claude",
  dir,
  title: id,
  status,
  created,
  updated: created,
  usage: { cost_usd: cost },
});

describe("ledger numbers", () => {
  it("lights at least one dot for any share above nothing, never more than the meter holds", () => {
    expect(filled(0, 20)).toBe(0);
    expect(filled(0.001, 20)).toBe(1);
    expect(filled(0.5, 20)).toBe(10);
    expect(filled(3, 20)).toBe(20);
    expect(filled(NaN, 20)).toBe(0);
  });
  it("reads a part of a whole from the daemon's cells and nothing else", () => {
    expect(share("54 / 80")).toEqual({ v: 0.675, text: "54 of 80" });
    expect(share("$60.65 / $120.00")?.text).toBe("$60.65 of $120.00");
    expect(share("$60.65 / $120.00")?.v).toBeCloseTo(0.505, 3);
    expect(share("80% of the last 20 runs")).toEqual({ v: 0.8, text: "80% of the last 20 runs" });
    expect(share("3 / 0")).toBeNull();
    expect(share("github, linear")).toBeNull();
    expect(share("median 9m, p90 14m")).toBeNull();
  });
  it("gives the worker counts their square mark and capitalises labels", () => {
    expect(["working", "waiting", "stuck", "ready", "CI running"].map(markOf)).toEqual([
      "run",
      "need",
      "fail",
      "done",
      "",
    ]);
    expect(sentence("last poll")).toBe("Last poll");
  });
  it("counts launches per 15 minutes from the event log's times", () => {
    const now = Date.parse("2026-12-07T12:00:00Z");
    const row = (kind: string, time: string) => ({ cells: ["", kind, "", ""], detail: [["time", time]] });
    const c = launches(
      [
        row("launched", "2026-12-07T11:50:00Z"),
        row("launched", "2026-12-07T05:55:00-06:00"),
        row("launched", "2026-12-07T08:01:00Z"),
        row("poll", "2026-12-07T11:59:00Z"),
        row("launched", "2026-12-05T11:00:00Z"),
      ],
      now,
    );
    expect(c.length).toBe(96);
    expect(c[95]).toBe(2);
    expect(c[80]).toBe(1);
    expect(c.reduce((a, b) => a + b)).toBe(3);
  });
  it("splits a project's sessions by state, by day and by spend, folders under it included", () => {
    const now = new Date(2026, 11, 7, 12).getTime();
    const day = (d: number) => new Date(2026, 11, d, 9).toISOString();
    const ss = [
      sess("a", "/r", "working", day(7), 1),
      sess("b", "/r/sub", "needs_you", day(6), 0.5),
      sess("c", "/r", "done", day(1), 2),
      sess("d", "/rx", "working", day(7), 9),
    ];
    expect(byState(ss, "/r")).toEqual([
      { cls: "run", n: 1, word: "working" },
      { cls: "need", n: 1, word: "waiting" },
      { cls: "done", n: 1, word: "done" },
    ]);
    const p = perDay(ss, "/r", now);
    expect(p.length).toBe(14);
    expect([p[13], p[12], p[7]]).toEqual([1, 1, 1]);
    expect(spent(ss, "/r", now)).toBe(3.5);
  });
  it("names the branch the project's newest session reported for the project folder itself", () => {
    const a = { ...sess("a", "/r", "done", "2026-12-01T09:00:00Z"), updated: "2026-12-01T09:00:00Z" };
    const b = { ...sess("b", "/r", "done", "2026-12-02T09:00:00Z"), updated: "2026-12-02T09:00:00Z" };
    const c = { ...sess("c", "/r/sub", "done", "2026-12-03T09:00:00Z"), updated: "2026-12-03T09:00:00Z" };
    expect(branchOf([a, b, c], { a: { branch: "main" }, b: { branch: "feat/x" }, c: { branch: "other" } }, "/r")).toBe(
      "feat/x",
    );
    expect(branchOf([a], {}, "/r")).toBe("");
  });
});
