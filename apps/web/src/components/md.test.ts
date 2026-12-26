import { describe, expect, it } from "vitest";
import type { VNode } from "preact";
import { blocks, inline, linked, safeHref } from "./md";

type N = VNode<Record<string, unknown> & { children?: unknown }>;
const tags = (xs: unknown[]) => xs.map((x) => (typeof x === "string" ? x : (x as N).type));

describe("md blocks", () => {
  it("reads headings, quotes, rules and tables as their own blocks", () => {
    const b = blocks(
      "# Title\nIntro line\n## Why\n> quoted\n> more\n---\n| a | b |\n|:--|--:|\n| 1 | 2 |\n| x \\| y | 3 |\nafter",
    );
    expect(b.map((x) => x.t)).toEqual(["h", "p", "h", "quote", "hr", "table", "p"]);
    expect(b[0]).toMatchObject({ level: 1, lines: ["Title"] });
    expect(b[2]).toMatchObject({ level: 2, lines: ["Why"] });
    expect(b[3].lines).toEqual(["quoted", "more"]);
    expect(b[5]).toMatchObject({
      align: ["left", "right"],
      rows: [
        ["a", "b"],
        ["1", "2"],
        ["x | y", "3"],
      ],
    });
  });
  it("keeps a pipe line without a separator row a paragraph", () => {
    expect(blocks("a | b\nc | d").map((x) => x.t)).toEqual(["p"]);
  });
  it("reads - [ ] and - [x] items as unchecked and checked", () => {
    const b = blocks("- [ ] todo\n- [x] done\n- plain");
    expect(b).toHaveLength(1);
    expect(b[0].lines).toEqual(["[ ] todo", "[x] done", "plain"]);
  });
  it("keeps what is indented under its item, and a list goes on at its own number", () => {
    const b = blocks(
      "1. a\n   - x\n   - y\n     - z\n\n   more\n\n   ```sh\n   ls\n\n   ```\n2. b\n```\nc\n```\n3. d\n4. e",
    );
    expect(b.map((x) => [x.t, x.lines, x.start])).toEqual([
      ["ol", ["a", "b"], undefined],
      ["pre", ["c"], undefined],
      ["ol", ["d", "e"], 3],
    ]);
    const under = blocks(b[0].under![0].join("\n"));
    expect(under.map((x) => [x.t, x.lines])).toEqual([
      ["ul", ["x", "y"]],
      ["p", ["more"]],
      ["pre", ["ls", ""]],
    ]);
    expect(blocks(under[0].under![1].join("\n"))[0].lines).toEqual(["z"]);
  });
  it("still splits paragraphs, lists and fences", () => {
    expect(
      blocks("Done.\n\n- one\n- two\n1. a\n```\n# not a heading\n```\nend").map((b) => [b.t, b.lines.length]),
    ).toEqual([
      ["p", 1],
      ["ul", 2],
      ["ol", 1],
      ["pre", 1],
      ["p", 1],
    ]);
  });
});

describe("md inline", () => {
  it("renders code, bold, italics and links", () => {
    const out = inline("a `c` **b** *i* _j_ [site](https://x.dev/a?b=1) end") as unknown[];
    expect(tags(out)).toEqual(["a ", "code", " ", "strong", " ", "em", " ", "em", " ", "a", " end"]);
    const a = out[9] as N;
    expect(a.props).toMatchObject({ href: "https://x.dev/a?b=1", target: "_blank", rel: "noopener noreferrer" });
  });
  it("leaves snake_case words and lone stars alone", () => {
    expect(inline("a snake_case_name and 2 * 3 * 4")).toEqual(["a snake_case_name and 2 * 3 * 4"]);
  });
  it("shows an unsafe link as its text only", () => {
    for (const u of [
      "javascript:alert(1)",
      "JavaScript:alert(1)",
      " javascript:alert(1)",
      "java\tscript:alert(1)",
      "data:text/html,x",
      "vbscript:x",
      "./spec.md",
      "//evil.example",
    ]) {
      const out = inline(`[click](${u})`) as unknown[];
      expect(tags(out), u).not.toContain("a");
      expect(
        out.some((x) => typeof x !== "string" && (x as N).props.href),
        u,
      ).toBe(false);
    }
  });
  it("allows http, https and mailto links only", () => {
    expect(safeHref("https://github.com/o/r/pull/1")).toBe("https://github.com/o/r/pull/1");
    expect(safeHref("http://localhost:7477/x")).toBe("http://localhost:7477/x");
    expect(safeHref("mailto:a@b.c")).toBe("mailto:a@b.c");
    expect(safeHref("javascript:alert(1)")).toBe("");
    expect(safeHref("nope")).toBe("");
  });
  it("links a bare <https://…> autolink", () => {
    const out = inline("see <https://x.dev>") as unknown[];
    expect(tags(out)).toEqual(["see ", "a"]);
  });
});

describe("plain path:line links", () => {
  const known = (p: string) => p === "apps/cli/internal/x.go";
  it("links only a path the session knows, keeping the text around it", () => {
    const out = linked("see apps/cli/internal/x.go:12 and other/y.go:3 now", known);
    const spans = out.filter((x) => typeof x !== "string") as N[];
    expect(spans).toHaveLength(1);
    expect(spans[0].props).toMatchObject({
      "data-path": "apps/cli/internal/x.go",
      "data-line": 12,
      children: "apps/cli/internal/x.go:12",
    });
    expect(out.filter((x) => typeof x === "string").join("")).toBe("see  and other/y.go:3 now");
  });
  it("stays plain text without a session or a mention", () => {
    expect(linked("apps/cli/internal/x.go:12", null)).toEqual(["apps/cli/internal/x.go:12"]);
    expect(inline("no paths here")).toEqual(["no paths here"]);
    expect(typeof inline("at apps/cli/internal/x.go:4")[0]).not.toBe("string");
  });
});
