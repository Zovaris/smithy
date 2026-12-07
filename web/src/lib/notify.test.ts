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
  it("sits bottom-left of the main column", () => {
    expect(TOAST_OFFSET.left).toBe(16);
    expect(TOAST_OFFSET.bottom).toBeGreaterThanOrEqual(56);
  });
  it("counts a repeat on the toast already showing", () => {
    expect(counted("Copied.", 0)).toEqual({ id: "Copied.", text: "Copied." });
    expect(counted("Copied.", 1000)).toEqual({ id: "Copied.", text: "Copied. ×2" });
    expect(counted("Copied.", 1000 + TOAST_MS)).toEqual({ id: "Copied.", text: "Copied." });
  });
});
