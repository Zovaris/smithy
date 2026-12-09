import { describe, expect, it } from "vitest";
import { step } from "./lightbox";

describe("lightbox keys", () => {
  it("steps with the arrows and wraps around", () => {
    expect(step(0, 3, "ArrowRight")).toBe(1);
    expect(step(2, 3, "ArrowRight")).toBe(0);
    expect(step(0, 3, "ArrowLeft")).toBe(2);
    expect(step(1, 3, "Enter")).toBe(1);
  });
});
