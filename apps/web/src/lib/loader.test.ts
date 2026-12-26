import { describe, expect, it } from "vitest";
import { FORGE_VERBS } from "./api.gen";
import { verbOf } from "./loader";

describe("what a turn is said to be doing", () => {
  it("shares about thirty unique -ing forge verbs with the TUI", () => {
    expect(FORGE_VERBS.length).toBeGreaterThanOrEqual(28);
    expect(new Set(FORGE_VERBS).size).toBe(FORGE_VERBS.length);
    for (const v of FORGE_VERBS) expect(v).toMatch(/^[a-z]+ing$/);
  });
  it("keeps one word for a turn and changes it across turns", () => {
    expect(verbOf("s-1", "2026-12-09T10:00:00Z")).toBe(verbOf("s-1", "2026-12-09T10:00:00Z"));
    const seen = new Set<string>();
    for (let i = 0; i < 400; i++) seen.add(verbOf("s-1", new Date(Date.UTC(2026, 11, 9, 10, 0, i)).toISOString()));
    expect(seen.size).toBeGreaterThan(FORGE_VERBS.length / 2);
  });
});
