import { describe, expect, it } from "vitest";
import { answers, isAsk, denyOnly, hasPreview, highlight, joinAnswers, option, pieces, step } from "./askview";
import type { Dec } from "./store";

const dec = (o: Partial<Dec>): Dec => ({
  id: "ask:a",
  session: "s-1",
  question: "Q?",
  options: ["a", "b"],
  asked: "",
  ...o,
});

describe("askview", () => {
  it("tells an ask from a decision", () => {
    expect(isAsk({ id: "ask:k1" })).toBe(true);
    expect(isAsk({ id: "decide:b/i/k" })).toBe(false);
    for (const id of ["mode:auto/k", "model:x/k", "pr:x/k", "routine:x/k"]) expect(isAsk({ id })).toBe(false);
    expect(isAsk({ id: "secret:0123456789abcdef" })).toBe(false);
  });
  it("splits an option into label, description and the recommended mark", () => {
    expect(option("/home — The new landing page (recommended)")).toEqual({
      label: "/home",
      desc: "The new landing page",
      recommended: true,
    });
    expect(option("/dashboard — The old default")).toEqual({
      label: "/dashboard",
      desc: "The old default",
      recommended: false,
    });
    expect(option("commit")).toEqual({ label: "commit", desc: "", recommended: false });
  });
  it("leaves only deny on a call with a stored key", () => {
    const o = ["approve", "deny"];
    expect(denyOnly(dec({ id: "secret:0123456789abcdef", options: o })).options).toEqual(["deny"]);
    expect(denyOnly(dec({ id: "guard:x", options: o })).options).toEqual(o);
  });
  it("knows when an ask carries previews", () => {
    expect(hasPreview(dec({}))).toBe(false);
    expect(hasPreview(dec({ previews: ["", "  "] }))).toBe(false);
    expect(hasPreview(dec({ previews: ["", "# x"] }))).toBe(true);
  });
  it("highlights code and diffs", () => {
    const [l] = highlight('return "x" // y', "go");
    expect(l.map((t) => t.k)).toEqual(["kw", undefined, "str", undefined, "com"]);
    expect(highlight("@@ -1 +1 @@\n-a\n+b\n c", "diff").map((l) => l[0].k)).toEqual(["hunk", "del", "add", undefined]);
  });
  it("splits a preview into markdown, code and images", () => {
    expect(pieces("# T\ntext\n```go\nx := 1\n```\n![shot](shots/a.png)\nafter")).toEqual([
      { t: "md", text: "# T\ntext" },
      { t: "code", lang: "go", code: "x := 1" },
      { t: "img", alt: "shot", src: "shots/a.png" },
      { t: "md", text: "after" },
    ]);
  });
  it("steps through a stepped ask and joins the answers like the daemon", () => {
    const d = dec({
      questions: [
        { question: "Which page?", options: ["/a", "/b"], topic: "Landing" },
        { question: "Flag it?", options: ["yes", "no"], other: true },
      ],
    });
    expect(step(d, 1)).toMatchObject({ question: "Flag it?", options: ["yes", "no"], other: true });
    expect(step(dec({}), 0).question).toBe("Q?");
    const answer = joinAnswers(d.questions!, ["/b", ""]);
    expect(answer).toBe("Which page? → /b\nFlag it? → skipped");
    // The daemon keeps an answer on one line.
    for (const a of [answer, answer.replace("\n", " ")])
      expect(answers({ ...d, answer: a })).toEqual([
        { q: "Which page?", a: "/b" },
        { q: "Flag it?", a: "skipped" },
      ]);
    expect(answers(dec({ answer: "mine" }))).toEqual([{ q: "Q?", a: "mine" }]);
    expect(step(dec({ questions: [{ question: "a" }, { question: "b" }] }), 1).free).toBe(true);
  });
});
