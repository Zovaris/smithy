import { describe, expect, it } from "vitest";
import { CHUNK, diffClass, isMd, mark, missing, rows, split } from "./files";

describe("files", () => {
  it("opens markdown files rendered", () => {
    expect(["README.md", "a/b.MARKDOWN", "x.go", "md", "notes.mdx"].map(isMd)).toEqual([
      true,
      true,
      false,
      false,
      false,
    ]);
  });
  it("flattens only open folders", () => {
    const kids = {
      "": [{ name: "a", dir: true }, { name: "b.go" }],
      a: [{ name: "c", dir: true }],
      "a/c": [{ name: "d.go" }],
    };
    expect(rows(kids, new Set()).map((r) => r.path)).toEqual(["a", "b.go"]);
    expect(rows(kids, new Set(["a", "a/c"])).map((r) => r.path + ":" + r.depth)).toEqual([
      "a:0",
      "a/c:1",
      "a/c/d.go:2",
      "b.go:0",
    ]);
  });
  it("marks files and the folders above them", () => {
    const m = { "a/c/d.go": "M" };
    expect(mark({ path: "a/c/d.go", name: "d.go", depth: 2, dir: false }, m)).toBe("M");
    expect(mark({ path: "a", name: "a", depth: 0, dir: true }, m)).toBe("•");
    expect(mark({ path: "ab", name: "ab", depth: 0, dir: true }, m)).toBe("");
  });
  it("asks only for chunks it lacks", () => {
    expect(missing(0, 10, new Set())).toEqual([0]);
    expect(missing(CHUNK - 5, CHUNK + 5, new Set([0]))).toEqual([1]);
    expect(missing(390_000, 390_050, new Set())).toEqual([Math.floor(390_000 / CHUNK)]);
  });
  it("pairs removed and added lines side by side", () => {
    expect(split(["@@ -1,2 +1,2 @@", "-a", "-b", "+c", " d"])).toEqual([
      ["@@ -1,2 +1,2 @@", "@@ -1,2 +1,2 @@"],
      ["-a", "+c"],
      ["-b", ""],
      [" d", " d"],
    ]);
  });
  it("classes diff lines", () => {
    expect(["+++ b/x", "+a", "-b", "@@ -1 +1 @@", " c"].map(diffClass)).toEqual(["meta", "add", "del", "hunk", ""]);
  });
});
