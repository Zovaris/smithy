import { describe, expect, it } from "vitest";
import { ceilTo } from "./chart";

describe("ceilTo", () => {
  it("ends an axis on three round steps", () => {
    expect([0, 1, 3, 4, 14, 100].map((v) => ceilTo(v, true))).toEqual([3, 3, 3, 6, 15, 150]);
    expect(ceilTo(0.14)).toBeCloseTo(0.15);
  });
});
