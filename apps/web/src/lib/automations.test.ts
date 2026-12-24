import { describe, expect, it } from "vitest";
import { abroad, clock, moment, routines, today } from "./automations";
import type { RunRecord, TaskInfo } from "./workflows";

const entry = (name: string, over: Partial<TaskInfo> = {}): TaskInfo => ({
  name,
  workflow: name,
  file: "",
  enabled: true,
  every: "daily at 09:00",
  ...over,
});
const run = (started: string, status = "ok"): RunRecord => ({ workflow: "w", started, status, steps: [] });
const now = new Date(2026, 11, 24, 12, 0);
const at = (d: number, h: number) => new Date(2026, 11, d, h).toISOString();

describe("today", () => {
  it("holds today's runs and the next one still to come, in order", () => {
    const m = today(
      [entry("b", { next: at(24, 18) }), entry("a", { next: at(25, 9) })],
      { a: [run(at(24, 9), "failed"), run(at(23, 9))] },
      now,
    );
    expect(m.map((x) => [x.name, x.past, x.bad])).toEqual([
      ["a", true, true],
      ["b", false, false],
    ]);
  });
  it("leaves a paused entry's next run out", () => {
    expect(today([entry("a", { enabled: false, next: at(24, 18) })], {}, now)).toEqual([]);
  });
});

describe("routines", () => {
  const l = [
    entry("zeta", { next: at(24, 13) }),
    entry("alpha", { enabled: false, next: at(25, 1), last: run(at(1, 1), "failed") }),
  ];
  it("sorts by name and by next run", () => {
    expect(routines(l, "", "all", "name").map((t) => t.name)).toEqual(["alpha", "zeta"]);
    expect(routines(l, "", "all", "next").map((t) => t.name)).toEqual(["zeta", "alpha"]);
  });
  it("filters by words and state", () => {
    expect(routines(l, "ZET", "all", "name").map((t) => t.name)).toEqual(["zeta"]);
    expect(routines(l, "", "failed", "name").map((t) => t.name)).toEqual(["alpha"]);
    expect(routines(l, "", "paused", "name").map((t) => t.name)).toEqual(["alpha"]);
  });
});

describe("moment", () => {
  it("names the days next to today", () => {
    expect(moment(at(24, 9), now)).toMatch(/^today /);
    expect(moment(at(25, 9), now)).toMatch(/^tomorrow /);
    expect(moment(at(23, 9), now)).toMatch(/^yesterday /);
  });
});

describe("clock", () => {
  it("writes the 24 hours a schedule uses", () => {
    expect(clock(new Date(2026, 11, 24, 17, 5))).toBe("17:05");
    expect(clock(new Date(2026, 11, 24, 0, 5))).toBe("00:05");
  });
  it("tells a zone that has another time from yours", () => {
    const here = Intl.DateTimeFormat().resolvedOptions().timeZone;
    expect(abroad(here, at(24, 9))).toBe(false);
    expect(abroad(undefined, at(24, 9))).toBe(false);
    expect(abroad("Pacific/Kiritimati", at(24, 9)) || abroad("Pacific/Niue", at(24, 9))).toBe(true);
  });
});
