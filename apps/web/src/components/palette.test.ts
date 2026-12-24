import { describe, expect, it } from "vitest";
import { find, items } from "./palette";

describe("palette split items", () => {
  const ids = (hash: string, wide: boolean) =>
    items(() => {}, "steel", hash, wide)
      .filter((i) => i.group === "Split")
      .map((i) => i.id);
  it("offers closing a pane only when two are open on a wide screen", () => {
    expect(ids("#/s/a%2Bb", true)).toEqual(["x:split"]);
    expect(ids("#/s/a%2Bb", false)).toEqual([]);
    expect(ids("#/s/a", true)).toEqual([]);
    expect(ids("#/board", true)).toEqual([]);
  });
});

describe("palette search", () => {
  const all = items(() => {}, "steel", "#/new", true, [{ name: "caramel", about: "Reviews every pull request" }]);
  it("finds by every word, in the name, the hint or the group", () => {
    expect(find(all, "pull caramel").map((x) => x.id)).toEqual(["b:caramel"]);
    expect(find(all, "no such thing")).toEqual([]);
  });
  it("puts the group with a name that starts with the words first", () => {
    expect(find(all, "stat")[0].id).toBe("p:stats");
  });
  it("keeps the commands out until something is written", () => {
    expect(find(all, "").some((x) => x.group === "Commands")).toBe(false);
    expect(find(all, "/stop").some((x) => x.id === "a:stop")).toBe(true);
  });
});
