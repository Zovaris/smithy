import { describe, expect, it } from "vitest";
import { hasMark } from "./marks";

describe("agent marks", () => {
  it("has a mark for each named harness and none for the rest", () => {
    for (const a of ["claude", "codex", "opencode", "agy", "copilot", "grok", "cursor"]) expect(hasMark(a)).toBe(true);
    for (const a of ["pi", "dsh", "nope"]) expect(hasMark(a)).toBe(false);
  });
});
