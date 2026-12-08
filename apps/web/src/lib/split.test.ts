import { describe, expect, it } from "vitest";
import { clampSize, current, dropped, join, other, pair, without } from "./split";
import { href, route } from "./router";

describe("split", () => {
  it("round-trips a pair through the route", () => {
    const h = href({ name: "session", id: join(["s-1", "s-2"]) });
    expect(h).toBe("#/s/s-1%2Bs-2");
    expect(current(h)).toEqual(["s-1", "s-2"]);
    expect(current("#/s/s-1+s-2")).toEqual(["s-1", "s-2"]);
    expect(pair((route("#/s/s-1") as { id: string }).id)).toEqual(["s-1"]);
    expect(current("#/board")).toEqual([]);
  });
  it("opens a session in the pane that is not focused", () => {
    expect(other(["a"], 0, "b")).toEqual(["a", "b"]);
    expect(other(["a"], 0, "a")).toEqual(["a"]);
    expect(other(["a", "b"], 0, "c")).toEqual(["a", "c"]);
    expect(other(["a", "b"], 1, "c")).toEqual(["c", "b"]);
    expect(other(["a", "b"], 1, "b")).toEqual(["b"]);
  });
  it("closes a pane", () => {
    expect(without(["a", "b"], 0)).toEqual(["b"]);
    expect(without(["a", "b"], 1)).toEqual(["a"]);
  });
  it("reads a dragged sidebar link", () => {
    expect(dropped("http://localhost:7000/#/s/s-9")).toBe("s-9");
    expect(dropped("http://localhost:7000/#/board")).toBe("");
    expect(dropped("http://x/")).toBe("");
  });
  it("keeps the divider between 20 and 80", () => {
    expect(clampSize("35")).toBe(35);
    expect(clampSize("5")).toBe(50);
    expect(clampSize("nope")).toBe(50);
  });
});
