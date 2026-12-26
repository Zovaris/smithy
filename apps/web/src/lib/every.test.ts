import { afterEach, expect, it, vi } from "vitest";
import { every } from "./every";

afterEach(() => (vi.useRealTimers(), vi.unstubAllGlobals()));

it("asks while the page is seen, once when it is seen again, and never after its stop", () => {
  vi.useFakeTimers();
  let seen = () => {};
  const doc = {
    hidden: false,
    addEventListener: (_: string, f: () => void) => (seen = f),
    removeEventListener: () => (seen = () => {}),
  };
  vi.stubGlobal("document", doc);
  const f = vi.fn(),
    stop = every(1000, f);
  vi.advanceTimersByTime(2000);
  expect(f).toHaveBeenCalledTimes(2);
  doc.hidden = true;
  vi.advanceTimersByTime(60_000);
  expect(f).toHaveBeenCalledTimes(2);
  doc.hidden = false;
  seen();
  seen();
  expect(f).toHaveBeenCalledTimes(3);
  stop();
  vi.advanceTimersByTime(5000);
  expect(f).toHaveBeenCalledTimes(3);
});
