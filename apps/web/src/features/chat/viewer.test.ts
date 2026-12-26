import { describe, expect, it } from "vitest";
import { mentioned } from "./composer";
import { step } from "./viewer";

describe("the image viewer's keys", () => {
  it("steps with the arrows and wraps around", () => {
    expect(step(0, 3, "ArrowRight")).toBe(1);
    expect(step(2, 3, "ArrowRight")).toBe(0);
    expect(step(0, 3, "ArrowLeft")).toBe(2);
    expect(step(1, 3, "Enter")).toBe(1);
  });
});

describe("naming a file with @", () => {
  it("is the word at the caret, not one before it nor an address", () => {
    expect(mentioned("look at @src/ma", 15)).toBe("src/ma");
    expect(mentioned("@", 1)).toBe("");
    expect(mentioned("@a and more", 11)).toBeUndefined();
    expect(mentioned("@a and more", 2)).toBe("a");
    expect(mentioned("me@home.dev", 11)).toBeUndefined();
  });
});
