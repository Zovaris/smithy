import { describe, expect, it } from "vitest";
import { calmAt, COVER, toneOf } from "./homepaint";

const W = 160,
  H = 100;
const grid = (f: (x: number, y: number) => number) =>
  Float32Array.from({ length: W * H }, (_, i) => f(i % W, Math.floor(i / W)));
const mean = (a: Float32Array) => a.reduce((s, v) => s + v, 0) / a.length;

describe("toneOf", () => {
  // A dark night scene with one lit shape, and a bright busy one: the kinds that turned to a grey wall.
  const night = grid((x, y) => (Math.hypot(x - 120, y - 30) < 12 ? 0.95 : 0.08 + 0.04 * Math.sin(x / 7)));
  const busy = grid((x, y) => 0.55 + 0.4 * Math.sin(x / 3) * Math.cos(y / 4));
  it("brings every painting near its mode's cover", () => {
    for (const g of [night, busy]) {
      expect(Math.abs(mean(toneOf(g, W, H, true)) - COVER.dark)).toBeLessThan(0.05);
      expect(Math.abs(mean(toneOf(g, W, H, false)) - COVER.light)).toBeLessThan(0.05);
    }
  });
  it("never inks a dark mass solid on a light sheet", () => {
    const t = toneOf(night, W, H, false);
    expect(t.filter((v) => v > 0.6).length / t.length).toBeLessThan(0.1);
  });
});

describe("calmAt", () => {
  it("thins the painting under the panel and keeps the edges", () => {
    expect(calmAt(0.5, 0.5, 1.6)).toBeCloseTo(0.35);
    expect(calmAt(0.02, 0.05, 1.6)).toBe(1);
  });
});
