import { describe, expect, it } from "vitest";
import { FORGE_VERBS } from "./api.gen";
import { WEB_LOADERS, pickTurn } from "./loader";

describe("working loader", () => {
  it("rotates the six web loaders, never Anvil Strike or Ember Breath", () => {
    expect(WEB_LOADERS).toEqual([
      "Heat Shimmer",
      "Spark Trail",
      "Cylon Forge",
      "Ember Wave",
      "Star Bloom",
      "Braille Orbit",
    ]);
  });
  it("shares about thirty unique -ing forge verbs with the TUI", () => {
    expect(FORGE_VERBS.length).toBeGreaterThanOrEqual(28);
    expect(new Set(FORGE_VERBS).size).toBe(FORGE_VERBS.length);
    for (const v of FORGE_VERBS) expect(v).toMatch(/^[a-z]+ing$/);
  });
  it("keeps one pick for a turn and spreads picks across turns", () => {
    const a = pickTurn("s-1", "2026-12-09T10:00:00Z");
    expect(pickTurn("s-1", "2026-12-09T10:00:00Z")).toEqual(a);
    const loaders = new Set<string>(),
      verbs = new Set<string>();
    for (let i = 0; i < 400; i++) {
      const p = pickTurn("s-1", new Date(Date.UTC(2026, 11, 9, 10, 0, i)).toISOString());
      loaders.add(p.loader);
      verbs.add(p.verb);
    }
    expect(loaders.size).toBe(WEB_LOADERS.length);
    expect(verbs.size).toBeGreaterThan(FORGE_VERBS.length / 2);
  });
});
