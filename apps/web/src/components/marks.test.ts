import { describe, expect, it } from "vitest";
import { markOf } from "./marks";

describe("markOf", () => {
  it("knows every agent smithy drives, however a session names it", () => {
    for (const a of ["claude", "codex", "opencode", "agy", "copilot", "grok", "cursor", "pi", "dsh", "qwen"]) {
      expect(markOf(a), a).toBeTruthy();
      expect(markOf("acp:" + a), a).toBe(markOf(a));
    }
  });
  it("knows the service an API agent runs on, whatever its model", () => {
    for (const a of ["anthropic", "openai", "gemini", "openrouter", "deepseek", "ollama"])
      expect(markOf(`api:${a}/some/model`), a).toBeTruthy();
    expect(markOf("api:openrouter/anthropic/claude")).toBe(markOf("api:openrouter"));
  });
  it("leaves the letters to the ones without a mark", () => {
    expect(markOf("freehand")).toBeUndefined();
    expect(markOf("api:my-own")).toBeUndefined();
  });
});
