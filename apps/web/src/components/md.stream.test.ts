import { describe, expect, it } from "vitest";
import { advance, block, blocks, type Block, type Stream } from "./md";

// html writes a rendered tree as markup, so two renders compare by their output.
function html(n: unknown): string {
  if (n == null || typeof n === "boolean") return "";
  if (Array.isArray(n)) return n.map(html).join("");
  if (typeof n !== "object") return String(n).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  const v = n as { type: unknown; props: Record<string, unknown> };
  const name = typeof v.type === "string" ? v.type : typeof v.type === "function" ? `#${v.type.name}` : "#";
  const { children, ...attrs } = v.props ?? {};
  const a = Object.keys(attrs)
    .sort()
    .map((k) => ` ${k}=${JSON.stringify(attrs[k])}`)
    .join("");
  return `<${name}${a}>${html(children)}</${name}>`;
}

const fullHtml = (text: string) => html(blocks(text).map((b) => block(b)));
const streamHtml = (s: Stream) => html([...s.done, ...s.open].map((b) => block(b)));

// stream feeds prefixes in order, and at each one checks the stream against a full parse: the blocks,
// the rendered markup, and that finished blocks are the same objects as before.
function stream(prefixes: string[]) {
  let s: Stream | undefined;
  for (const p of prefixes) {
    const before = s;
    s = advance(s, p);
    expect(s.done.concat(s.open), JSON.stringify(p)).toEqual(blocks(p));
    expect(streamHtml(s), JSON.stringify(p)).toBe(fullHtml(p));
    if (before && p.startsWith(before.head)) {
      expect(s.done.slice(0, before.done.length).every((b, i) => b === before.done[i])).toBe(true);
    }
  }
}

const chars = (text: string) => Array.from({ length: text.length }, (_, i) => text.slice(0, i + 1));

// tokens feeds text in chunks of random size from a seeded generator, as a stream does.
function tokens(text: string, seed: number, max = 10) {
  let x = seed;
  const rnd = () => (x = (x * 1664525 + 1013904223) >>> 0) / 2 ** 32;
  const out: string[] = [];
  for (let i = 0; i < text.length;) {
    i += 1 + Math.floor(rnd() * max);
    out.push(text.slice(0, i));
  }
  return out;
}

const replies = {
  headings: "# Title\n\n## Sub ##\nbody line\n### Third\n#### Four\n\n\n##### Five\n",
  lists: "Intro:\n\n- one\n- two\n\n- three after a blank\n\nAfter list\n\n1. first\n2. second\n\n3) third\n\n- last\n",
  nested: "- top\n  - nested one\n  - nested two\n- top two\n\n  - indented after blank\n\n1. outer\n   1. inner\n",
  tasks: "- [ ] todo `x`\n- [x] done **b**\n\n- [X] upper\n- plain\n",
  fences: "Run:\n\n```bash run\necho hi\n\necho there\n```\n\nafter\n\n```\nunclosed fence\n\n# not heading\n",
  fenceAfterList: "- a\n- b\n```\ncode\n\n- not a list\n```\nend\n",
  fencePipes: "```\na | b\n--|--\n```\n\n```ts\n| c | d |\n|---|---|\n```\n",
  quotes: "> quote one\n> line two\n\n> separate quote\nlazy line\n> > nested\n>\n> after empty\n",
  tables: "| a | b |\n|:--|--:|\n| 1 | 2 |\n| x \\| y | 3 |\n\nafter table\n\na | b\nc | d\n",
  tableAfterList: "- a\n\n| x | y |\n|---|---|\n| 1 | 2 |\n",
  tableBlankRow: "| h |\n\n|---|\n| 9 |\n\n| k |\n|:-:|\n| v |\n",
  rules: "text\n---\n***\n___\n- - -\n\nend\n",
  links:
    "see [site](https://x.dev/a?b=1) and <https://y.dev> and ![pic](https://img/x.png) and [bad](javascript:alert(1))\n\n[ref][1]\n\n[1]: https://z.dev\n",
  footnote: "Claim[^1].\n\n[^1]: source\n",
  html: "<div>raw</div>\n\n<details>\n<summary>x</summary>\n</details>\n",
  unicode: "héllo wörld 👋🏽 漢字 — “quotes”\n\n- ünïcode item 🚀\n- 中文\n\n1. ẞ\n",
  paths: "see src/app.ts:12 and `x.go:3`\n\n- src/lib/store.ts:40\n",
  blanks: "   \n\n   \ntext   \n\n\n\n",
  trailingList: "- a\n\n",
  listThenPara: "- a\n\nPara after\nsecond line\n\n- b\n\n",
  pipeNoSep: "a | b\nc | d\n\n| e |\n|-|\n",
  crlf: "# Title\r\n\r\n- one\r\n- two\r\n\r\n```\r\ncode\r\n```\r\n",
};

describe("md stream", () => {
  for (const [name, text] of Object.entries(replies)) {
    it(`matches a full parse at every character of the ${name} reply`, () => {
      stream(chars(text));
    });
  }

  it("matches a full parse at every token of a long mixed reply", () => {
    const pieces = Object.values(replies).map((r) => r.replace(/\r/g, ""));
    let x = 12345;
    const pick = () => ((x = (x * 1664525 + 1013904223) >>> 0), pieces[x % pieces.length]);
    let long = "";
    while (long.length < 4000) long += pick() + "\n";
    for (const seed of [1, 2, 3]) stream(tokens(long, seed));
  });

  it("matches a full parse at every token of random line mixes", () => {
    const lines = [
      "",
      "",
      "text",
      "- item",
      "* star",
      "1. one",
      "2) two",
      "- [ ] task",
      "> quote",
      ">",
      "```",
      "```ts run",
      "# head",
      "---",
      "| a | b |",
      "|---|---|",
      "| 1 | 2 |",
      "a | b",
      "  - nested",
      "\tTab",
      "é 👋 `c` **b** [l](https://a.b)",
    ];
    let x = 99;
    const pick = (n: number) => (x = (x * 1664525 + 1013904223) >>> 0) % n;
    for (let d = 0; d < 150; d++) {
      const doc =
        Array.from({ length: 1 + pick(14) }, () => lines[pick(lines.length)]).join(pick(4) ? "\n" : "\r\n") +
        (pick(2) ? "\n" : "");
      stream(tokens(doc, d + 1, 6));
    }
  });

  it("matches a full parse when a reply is replaced, not extended", () => {
    const a = replies.lists + "\n" + replies.fences;
    const b = replies.tables + replies.quotes;
    stream([...chars(a), ...chars(b), ...chars(b + replies.headings)]);
  });

  it("keeps finished blocks as they were while the open block grows", () => {
    const text = "one\n\ntwo\n\n- a\n- b\n";
    let s = advance(undefined, "one\n\ntwo\n\n- a\n");
    const first = s.done.slice();
    s = advance(s, text);
    expect(s.done.slice(0, first.length)).toEqual(first);
    expect(s.done[0]).toBe(first[0]);
    expect(s.open.map((b: Block) => b.t)).toEqual(["ul"]);
  });
});
