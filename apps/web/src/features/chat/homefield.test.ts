import { describe, expect, it } from "vitest";
import { fieldAt } from "./homefield";

describe("fieldAt", () => {
  it("keeps the density sparse and inside 0..1 across the view", () => {
    let sum = 0,
      n = 0;
    for (let v = 0; v <= 1; v += 0.02)
      for (let u = 0; u <= 1; u += 0.02) {
        const [p] = fieldAt(u, v, 1.6);
        expect(p).toBeGreaterThanOrEqual(0);
        expect(p).toBeLessThanOrEqual(0.42);
        sum += p;
        n++;
      }
    expect(sum / n).toBeLessThan(0.2);
  });
  it("leaves the middle, where the panel stands, empty", () => {
    expect(fieldAt(0.5, 0.5, 1.6)[0]).toBe(0);
    expect(fieldAt(0.55, 0.45, 0.5)).toEqual([0, expect.any(Boolean)]);
  });
});
