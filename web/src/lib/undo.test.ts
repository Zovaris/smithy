import { describe, expect, it, vi } from "vitest";
import { UNDO_MS, undoable } from "./undo";

describe("undoable", () => {
  it("shows a value for about five seconds, a new one restarts the clock", () => {
    vi.useFakeTimers();
    let cur: string | null = null;
    const u = undoable<string>((v) => (cur = v));
    u.show("a");
    vi.advanceTimersByTime(UNDO_MS - 100);
    expect(cur).toBe("a");
    u.show("b");
    vi.advanceTimersByTime(UNDO_MS - 100);
    expect(cur).toBe("b");
    vi.advanceTimersByTime(200);
    expect(cur).toBe(null);
    vi.useRealTimers();
  });
  it("clears at once", () => {
    let cur: string | null = "x";
    const u = undoable<string>((v) => (cur = v));
    u.show("a");
    u.clear();
    expect(cur).toBe(null);
  });
});
