import { describe, expect, it } from "vitest";
import { cacheLeft, pace, parts } from "./statusline";

const H5 = 5 * 3600;
const now = 1_000_000;

describe("pace", () => {
  it("is ahead when the share used runs past the share of the window gone", () => {
    expect(pace({ utilization: 0.7, resets_at: now + H5 / 2 }, H5, now)).toBe("ahead");
  });
  it("is under when well behind it, on pace near it", () => {
    expect(pace({ utilization: 0.1, resets_at: now + H5 / 2 }, H5, now)).toBe("under");
    expect(pace({ utilization: 0.5, resets_at: now + H5 / 2 }, H5, now)).toBe("on pace");
  });
  it("is unknown without a reset time", () => {
    expect(pace({ utilization: 0.5 }, H5, now)).toBeUndefined();
  });
});

describe("cacheLeft", () => {
  it("counts the minutes left of the 5-minute prompt cache from the last reply", () => {
    expect(cacheLeft(new Date((now - 60) * 1000).toISOString(), now)).toBe(4);
    expect(cacheLeft(new Date((now - 400) * 1000).toISOString(), now)).toBe(0);
    expect(cacheLeft(undefined, now)).toBe(0);
  });
});

describe("parts", () => {
  it("lists context, cache, 5h and week from real numbers", () => {
    const got = parts({
      used: 50_000, window: 200_000, working: false, active: new Date((now - 30) * 1000).toISOString(), hit: 90,
      limits: { five_hour: { utilization: 0.04, resets_at: now + H5 - 60 }, seven_day: { utilization: 0.94, resets_at: now + 3600 } },
    }, now);
    expect(got.map((p) => p.label + " " + p.text)).toEqual(["context 25%", "cache warm 5m", "5h 4%", "week 94%"]);
    expect(got[3].pace).toBe("on pace");
    expect(got[3].tone).toBe("danger");
  });
  it("says cold once the cache expired, warm while a turn runs", () => {
    const old = new Date((now - 900) * 1000).toISOString();
    expect(parts({ working: false, active: old, hit: 80 }, now)[0].text).toBe("cold");
    expect(parts({ working: true, active: old, hit: 80 }, now)[0].text).toBe("warm");
  });
  it("leaves out what is missing, so nothing shows with no data", () => {
    expect(parts({ working: false }, now)).toEqual([]);
    expect(parts({ used: 1000, working: false }, now)).toEqual([]);
  });
});
