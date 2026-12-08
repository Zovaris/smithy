import { describe, expect, it, vi } from "vitest";
import { errorToast, TOAST_MS, TOAST_OFFSET, TOAST_POSITION, toneOf, undoToast, why } from "./notify";

describe("island toast", () => {
  it("offers Undo, which rewrites the island", () => {
    const undo = vi.fn();
    const o = undoToast(undo);
    expect(o.duration).toBe(TOAST_MS);
    expect(o.action.label).toBe("Undo");
    expect(o.action.onClick()).toMatchObject({ title: "Undone", tone: "success" });
    expect(undo).toHaveBeenCalledOnce();
  });
  it("sits top-center, under the title strip", () => {
    expect(TOAST_POSITION).toBe("top-center");
    expect(TOAST_OFFSET).toBeGreaterThanOrEqual(48);
  });
  it("picks the icon from the message", () => {
    expect(toneOf("Copied.")).toBe("success");
    expect(toneOf("error: HTTP 500")).toBe("error");
    expect(toneOf("Could not copy.")).toBe("error");
    expect(toneOf("Warning: low disk")).toBe("warning");
    expect(toneOf("Syncing the board…")).toBe("loading");
  });
  it("carries an error's cause", () => {
    expect(errorToast("HTTP 500")).toEqual({ description: "HTTP 500" });
    expect(why(new Error("boom"))).toBe("boom");
  });
});
