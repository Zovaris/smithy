import { expect, it } from "vitest";
import type { Item, Tool } from "./store";
import { doing, toolArg, toolName } from "./toolname";

const turn = (...tools: Tool[]): Item[] => [{ kind: "agent", parts: [{ kind: "tools", tools }], at: "" }];

it("names the tool of any MCP server without the machine's spelling", () => {
  expect(toolName("mcp__smithy__bot")).toBe("smithy: bot");
  expect(toolName("mcp__claude_ai_Gmail__search_threads")).toBe("claude ai Gmail: search threads");
  expect(toolName("Read")).toBe("Read");
  expect(toolArg({ name: "ToolSearch", args: { query: "select:mcp__smithy__bot,mcp__x__y" } })).toBe(
    "smithy: bot, x: y",
  );
  expect(toolArg({ name: "Bash", args: { command: "echo a,b" } })).toBe("echo a,b");
});

it("says which call runs now, and nothing when none does", () => {
  const now = (name: string, args: unknown): Tool => ({ name, args, running: true });
  const ls = { name: "Bash", args: { command: "ls" } };
  expect(doing(turn(ls, now("Read", { file_path: "/w/README.md" })))).toBe("Reading README.md");
  expect(doing(turn(ls))).toBe("");
  expect(doing(turn(now("Read", { path: "a.ts" }), now("Read", { path: "b.ts" })))).toBe("Reading b.ts and 1 more");
  expect(doing(turn(now("edit", { path: "a/b.ts" })))).toBe("Editing b.ts");
  expect(doing(turn(now("Bash", { command: "go test ./...\necho" })))).toBe("Running go test ./...");
  expect(doing(turn(now("Bash", { command: "x".repeat(90) })))).toHaveLength("Running ".length + 60);
  expect(doing(turn(now("mcp__linear__get_issue", { id: "A-1" })))).toBe("Using linear: get issue");
  expect(doing([{ kind: "you", text: "go", at: "" }])).toBe("");
  expect(doing(undefined)).toBe("");
});
