import { describe, expect, it } from "vitest";
import type { PRView } from "./api.gen";
import { body, fileAt, needsPick, next, pages, prQuery, rows, text } from "./pr";
import { mention, prSession } from "./jump";

const A =
  "diff --git a/a.go b/a.go\nindex 1..2 100644\n--- a/a.go\n+++ b/a.go\n@@ -1,3 +1,3 @@\n package a\n \n-func A() {}\n+func A() { B() }\n";
const v: PRView = {
  branch: "feat",
  head: "h",
  base: "origin/main",
  base_sha: "b",
  ahead: 1,
  behind: 0,
  checked: "",
  commits: [],
  files: [
    { path: "a.go", status: "M", added: 1, removed: 1 },
    { path: "b.txt", status: "A", added: 1, removed: 0 },
  ],
  pr: {
    number: 1,
    title: "t",
    url: "u",
    state: "OPEN",
    base: "main",
    head: "feat",
    checks: [],
    threads: [
      { path: "a.go", line: 3, side: "RIGHT", comments: [{ author: "rev", body: "why B?" }] },
      { path: "a.go", line: 3, side: "LEFT", resolved: true, comments: [{ author: "rev", body: "old line" }] },
      { path: "a.go", line: 90, side: "RIGHT", outdated: true, comments: [] },
    ],
  },
};

describe("pr rows", () => {
  it("keeps every changed line, also one that looks like a header", () => {
    const d =
      "diff --git a/q.sql b/q.sql\nnew file mode 100644\nindex 1..2\n--- a/q.sql\n+++ b/q.sql\n@@ -1 +1 @@\n--- old note\n+++ i;\n";
    expect(body(d)).toEqual(["@@ -1 +1 @@", "--- old note", "+++ i;"]);
    expect(body("diff --git a/x b/x\nnew file mode 100644\nindex 0..0\n")).toEqual([]);
  });
  it("lays files out with threads under their lines and unloaded files as notes", () => {
    const r = rows(v, { 0: { path: "a.go", diff: A } }, false);
    const kinds = r.map(
      (x) => x.k + (x.k === "line" ? ":" + x.text : x.k === "thread" ? ":" + x.t.side + x.t.line : ""),
    );
    expect(kinds).toEqual([
      "file",
      "hunk",
      "line: package a",
      "line: ",
      "line:-func A() {}",
      "thread:LEFT3",
      "line:+func A() { B() }",
      "thread:RIGHT3",
      "thread:RIGHT90",
      "file",
      "note",
    ]);
    const plus = r.find((x) => x.k === "line" && x.text.startsWith("+"));
    expect(plus && plus.k === "line" && plus.new).toBe(3);
  });
  it("pairs lines side by side and keeps both numbers", () => {
    const r = rows(v, { 0: { path: "a.go", diff: A } }, true);
    const pair = r.find((x) => x.k === "pair" && x.a.startsWith("-"));
    expect(pair).toMatchObject({ a: "-func A() {}", b: "+func A() { B() }", old: 3, new: 3 });
    expect(r.filter((x) => x.k === "thread").length).toBe(3);
  });
  it("navigates, searches and pages", () => {
    const r = rows(v, {}, false);
    expect(next(r, 0, 1, (x) => x.k === "file")).toBe(5);
    expect(fileAt(r, 6)).toBe(1);
    expect(fileAt(r, 4)).toBe(0);
    expect(text(r[0], v)).toBe("a.go");
    expect(pages(r, 0, r.length, new Set())).toEqual([0]);
    expect(pages(r, 0, r.length, new Set([0]))).toEqual([]);
  });
});

describe("jump", () => {
  it("finds path:line mentions", () => {
    expect(mention("see `apps/cli/internal/x.go:12` now")).toEqual({ path: "apps/cli/internal/x.go", line: 12 });
    expect(mention("v1.2:3 or http://h:80")).toBeNull();
  });
  it("finds the session working on a PR", () => {
    expect(
      prSession({ s1: { added: 0, removed: 0, files: 0, gh: true, pr: { number: 1, title: "", url: "u" } } }, "u"),
    ).toBe("s1");
    expect(prSession({}, "u")).toBeUndefined();
  });
});

describe("PR picker", () => {
  it("asks for a PR by number only when one is picked", () => {
    expect(prQuery("", false, 0)).toBe("commit=&refresh=");
    expect(prQuery("c1", true, 12)).toBe("commit=c1&refresh=1&number=12");
  });
  it("opens on a branch with no PR when GitHub answered", () => {
    expect(needsPick({ ...v, pr: undefined }, 0)).toBe(true);
    expect(needsPick({ ...v, pr: undefined, github: "GitHub: no token" }, 0)).toBe(false);
    expect(needsPick({ ...v, pr: undefined }, 7)).toBe(false);
  });
});
