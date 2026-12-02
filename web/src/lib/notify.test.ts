import { describe, expect, it, vi } from "vitest";
import { TOAST_MS, TOAST_OFFSET, undoToast } from "./notify";

describe("undo toast", () => {
  it("lasts five seconds and offers Undo", () => {
    const undo = vi.fn();
    const o = undoToast(undo);
    expect(o.duration).toBe(TOAST_MS);
    expect(TOAST_MS).toBe(5000);
    expect(o.action.label).toBe("Undo");
    o.action.onClick();
    expect(undo).toHaveBeenCalledOnce();
  });
  it("sits bottom-right, above the composer and its send button", () => {
    expect(TOAST_OFFSET.right).toBe(16);
    expect(TOAST_OFFSET.bottom).toBeGreaterThanOrEqual(104);
  });
});
