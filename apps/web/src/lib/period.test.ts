import { describe, expect, it } from "vitest";
import { asPeriod, pairs, total, zoned } from "./period";

describe("the period of the counts", () => {
  it("is a day until another one was chosen", () => {
    expect([undefined, "", "1y", "toString", "7d", "30d"].map(asPeriod)).toEqual([
      "24h",
      "24h",
      "24h",
      "24h",
      "7d",
      "30d",
    ]);
  });
  it("sends the zone you are in", () => {
    const tz = encodeURIComponent(Intl.DateTimeFormat().resolvedOptions().timeZone);
    expect(zoned("/v1/usage")).toBe("/v1/usage?tz=" + tz);
    expect(zoned("/v1/stats?period=7d")).toBe("/v1/stats?period=7d&tz=" + tz);
  });
  it("joins slots by two and loses none", () => {
    const l = [1, 2, 3, 4, 5].map((n) => ({ at: String(n), n }));
    expect(pairs(l)).toEqual([
      { at: "1", n: 1 },
      { at: "2", n: 5 },
      { at: "4", n: 9 },
    ]);
    expect(total(pairs(l))).toBe(total(l));
    expect(pairs([])).toEqual([]);
  });
});
