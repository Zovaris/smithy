import { afterEach, describe, expect, it, vi } from "vitest";
import { later } from "./later";

describe("later", () => {
  afterEach(() => vi.useRealTimers());
  it("runs once after the wait, not before", () => {
    vi.useFakeTimers();
    const f = vi.fn();
    later(f, 1000);
    vi.advanceTimersByTime(999);
    expect(f).not.toHaveBeenCalled();
    vi.advanceTimersByTime(5000);
    expect(f).toHaveBeenCalledTimes(1);
  });
  it("never runs once undone", () => {
    vi.useFakeTimers();
    const f = vi.fn();
    later(f, 1000)();
    vi.advanceTimersByTime(5000);
    expect(f).not.toHaveBeenCalled();
  });
});
