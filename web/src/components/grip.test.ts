import { describe, expect, it } from "vitest";
import { clamp, SIZES, width } from "./grip";

describe("panel widths", () => {
  it("keep the sidebar and side panel inside their limits", () => {
    expect(clamp("side", 100)).toBe(SIZES.side.min);
    expect(clamp("side", 900)).toBe(SIZES.side.max);
    expect(clamp("rail", 100)).toBe(280);
    expect(clamp("rail", 900)).toBe(520);
  });
  it("read a saved width, else the default", () => {
    expect(width("side", "300")).toBe(300);
    expect(width("side", "")).toBe(248);
    expect(width("rail", "junk")).toBe(348);
    expect(width("rail", "9999")).toBe(520);
  });
});
