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

it("says what the last call does, and nothing before the first", () => {
  expect(
    doing(turn({ name: "Bash", args: { command: "ls" } }, { name: "Read", args: { file_path: "/w/README.md" } })),
  ).toBe("Reading README.md");
  expect(doing(turn({ name: "edit", args: { path: "a/b.ts" } }))).toBe("Editing b.ts");
  expect(doing(turn({ name: "Bash", args: { command: "go test ./...\necho" } }))).toBe("Running go test ./...");
  expect(doing(turn({ name: "Bash", args: { command: "x".repeat(90) } }))).toHaveLength("Running ".length + 60);
  expect(doing(turn({ name: "mcp__linear__get_issue", args: { id: "A-1" } }))).toBe("Using linear: get issue");
  expect(doing([{ kind: "you", text: "go", at: "" }])).toBe("");
  expect(doing(undefined)).toBe("");
});
