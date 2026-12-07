import { describe, expect, it } from "vitest";
import { barKeys, barLimits, dots, meter, short } from "./shellbar";
import type { Sess } from "./store";

const sess = (id: string, updated: string, active?: string) => ({ id, updated, active }) as Sess;

describe("barLimits", () => {
  const now = 1_000_000;
  it("is empty without a report: the bar shows no meter, never a made-up number", () => {
    expect(barLimits(undefined, {}, now)).toEqual({});
    expect(barLimits({}, {}, now)).toEqual({});
  });
  it("takes each window from the session that reported last", () => {
    const got = barLimits(
      { a: { five_hour: { utilization: 0.2 }, seven_day: { utilization: 0.1 } }, b: { five_hour: { utilization: 0.62 } } },
      { a: sess("a", "2026-01-01T10:00:00Z"), b: sess("b", "2026-01-01T09:00:00Z", "2026-01-01T11:00:00Z") }, now);
    expect(got.five_hour).toEqual({ utilization: 0.62, from: "b" });
    expect(got.seven_day).toEqual({ utilization: 0.1, from: "a" });
  });
  it("drops a window whose reset time has passed: the number is no longer true", () => {
    const got = barLimits({ a: { five_hour: { utilization: 0.9, resets_at: now - 1 }, seven_day: { utilization: 0.3, resets_at: now + 60 } } }, { a: sess("a", "2026-01-01T10:00:00Z") }, now);
    expect(got.five_hour).toBeUndefined();
    expect(got.seven_day?.utilization).toBe(0.3);
  });
  it("skips a report whose session is gone", () => {
    expect(barLimits({ gone: { five_hour: { utilization: 0.5 } } }, {}, now)).toEqual({});
  });
});

describe("meter", () => {
  it("is the share as a whole percent and a tone that warns near the limit", () => {
    expect(meter(0.62)).toEqual({ pct: 62, tone: "" });
    expect(meter(0.75)).toEqual({ pct: 75, tone: "wait" });
    expect(meter(0.955)).toEqual({ pct: 96, tone: "fail" });
    expect(meter(1.4)).toEqual({ pct: 100, tone: "fail" });
    expect(meter(-1)).toEqual({ pct: 0, tone: "" });
  });
});

describe("dots", () => {
  it("fills whole dots only, and one dot for any use at all", () => {
    expect(dots(0, 12)).toBe(0);
    expect(dots(0.01, 12)).toBe(1);
    expect(dots(0.62, 12)).toBe(7);
    expect(dots(0.31, 12)).toBe(3);
    expect(dots(1, 12)).toBe(12);
    expect(dots(3, 12)).toBe(12);
  });
});

describe("barKeys", () => {
  it("names the keys of the view, the palette always last", () => {
    for (const v of ["session", "new", "sessions", "stats", "setup"]) {
      const ks = barKeys(v, true);
      expect(ks[ks.length - 1]).toEqual(["⌘K", "commands"]);
      expect(barKeys(v, false).pop()).toEqual(["Ctrl+K", "commands"]);
      expect(ks.length).toBeGreaterThan(1);
      expect(ks.length).toBeLessThanOrEqual(5);
    }
    expect(barKeys("session", false).map((k) => k[0])).toEqual(["↵", "/", "Alt+]", "Alt+[", "Ctrl+K"]);
    expect(barKeys("stats", true).map((k) => k[0])).toEqual(["⌥N", "⌥[", "⌥⇧1–0", "⌘K"]);
    expect(barKeys("session").map((k) => k[1])).toContain("side panel");
    expect(barKeys("stats").map((k) => k[1])).not.toContain("side panel");
  });
});

describe("short", () => {
  it("writes a row's age in the sidebar's width", () => {
    expect(short("now")).toBe("now");
    expect(short("4 min ago")).toBe("4m");
    expect(short("2 h ago")).toBe("2h");
    expect(short("1 d ago")).toBe("1d");
    expect(short("")).toBe("");
  });
});
