import { describe, expect, it } from "vitest";
import { cellsOf, toneClass } from "./forge";

describe("forge", () => {
  it("maps a row tone to the harness status colors", () => {
    expect(toneClass("ok")).toBe("tone-ok");
    expect(toneClass("err")).toBe("tone-err");
    expect(toneClass(undefined)).toBe("");
    expect(toneClass("nope")).toBe("");
  });
  it("keys a row's cells by column index", () => {
    expect(cellsOf({ cells: ["a", "b"] }, 3)).toEqual({ c0: "a", c1: "b", c2: "" });
  });
});
