import { describe, expect, it } from "vitest";
import { delta } from "./delta";
import { parse, totals } from "./diff";

const patches = [
  "",
  "+stray\n-before any file",
  "diff --git a/x b/x\nindex 1..2\n--- a/x\n+++ b/x\n@@ -1,2 +1,3 @@\n ctx\n-old\n+new\n+more",
  "diff --git a/a b/a\nnew file mode 100644\n--- /dev/null\n+++ b/a\n@@ -0,0 +1 @@\n+++x\n--y\ndiff --git a/b b/b\n--- a/b\n+++ /dev/null\n@@ -1 +0,0 @@\n-gone",
];

describe("delta", () => {
  it("matches totals(parse()) on every patch", () => {
    for (const p of patches) expect(delta(p)).toEqual(totals(parse(p)));
  });
});
