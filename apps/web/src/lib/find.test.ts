import { describe, expect, it } from "vitest";
import { hits, transcript } from "./find";
import type { Item } from "./store";

const at = "2026-12-01T10:00:00Z";
const items: Item[] = [
  { kind: "you", text: "Add the Confetti", at },
  {
    kind: "agent",
    at,
    parts: [
      { kind: "text", text: "Done, it lasts 3 seconds." },
      { kind: "tools", tools: [{ id: "t", name: "Edit", args: { path: "src/confetti.js" }, output: "ok" }] as never },
    ],
  },
  { kind: "shell", at, x: { cmd: "bun test", lines: [{ text: "4 pass" }], code: 0 } },
  { kind: "note", at, text: "Codex continues from here" },
];

describe("find in a chat", () => {
  it("reads messages, answers, tool calls and shell output, whatever the case", () => {
    expect(hits(items, "confetti")).toEqual([0, 1]);
    expect(hits(items, "4 PASS")).toEqual([2]);
    expect(hits(items, "codex")).toEqual([3]);
  });
  it("finds nothing for a blank search", () => expect(hits(items, "  ")).toEqual([]));
});

describe("a chat as text", () => {
  it("says who said what and leaves the tools out", () => {
    expect(transcript(items, "Claude")).toBe(
      "You: Add the Confetti\n\nClaude: Done, it lasts 3 seconds.\n\n$ bun test\n\nCodex continues from here",
    );
  });
});
