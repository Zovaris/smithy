import { describe, expect, it } from "vitest";
import { clock, turnMeta, turnText } from "./turnmeta";
import type { Item } from "./store";

const agent = (text: string, at: string): Item => ({ kind: "agent", at, parts: [{ kind: "text", text }] as never });
const you = (at: string): Item => ({ kind: "you", text: "hi", at });

describe("turn meta", () => {
  it("measures a turn to the next item and rates its text at four characters a token", () => {
    const items = [you("2026-01-01T10:00:00Z"), agent("x".repeat(400), "2026-01-01T10:00:00Z"), you("2026-01-01T10:00:04Z")];
    expect(turnMeta(items, 1, "", false)).toEqual({ took: "4.0s", tps: "~25 tok/s" });
  });
  it("measures the last turn to the session's update, and says nothing while it runs", () => {
    const items = [agent("short", "2026-01-01T10:00:00Z")];
    expect(turnMeta(items, 0, "2026-01-01T10:01:30Z", false)).toEqual({ took: "1m 30s", tps: "" });
    expect(turnMeta(items, 0, "2026-01-01T10:01:30Z", true)).toEqual({ took: "", tps: "" });
  });
  it("joins a turn's prose and dates it", () => {
    expect(turnText(agent("a", "x"))).toBe("a");
    expect(clock(new Date(1000).toISOString(), 30_000)).toBe("Just now");
    expect(clock("nope")).toBe("");
  });
});
