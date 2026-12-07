import { describe, expect, it, vi } from "vitest";
import { counted, TOAST_MS, TOAST_OFFSET, undoToast } from "./notify";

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
  it("sits top-right, under the 56px header", () => {
    expect(TOAST_OFFSET.right).toBe(16);
    expect(TOAST_OFFSET.top).toBeGreaterThanOrEqual(56);
  });
  it("counts a repeat on the toast already showing", () => {
    expect(counted("Copied.", 0)).toEqual({ id: "Copied.", text: "Copied." });
    expect(counted("Copied.", 1000)).toEqual({ id: "Copied.", text: "Copied. ×2" });
    expect(counted("Copied.", 1000 + TOAST_MS)).toEqual({ id: "Copied.", text: "Copied." });
  });
});
