import { describe, expect, it } from "vitest";
import { headOf, modelLine, runsOn, setHead, setTold, skillsOf, toldOf } from "./botfile";
import type { Ready } from "./setup";

const file = "---\n# mine\nabout: Watches: fast\nskills: tdd, code-review,\n---\nWatch.\n---\nThen say.\n";
const row = (name: string, kind: "cli" | "api") => ({ name, kind, ready: true, detail: "" }) as Ready;

describe("a bot's file", () => {
  it("is read by its keys and what it is told", () => {
    expect(headOf(file, "about")).toBe("Watches: fast");
    expect(headOf(file, "face")).toBe("");
    expect(skillsOf(file)).toEqual(["tdd", "code-review"]);
    expect(toldOf(file)).toBe("Watch.\n---\nThen say.\n");
    expect(toldOf("Only say hi.\n")).toBe("Only say hi.\n");
    expect(headOf("---\r\nabout: x\r\n---\r\nHi.", "about")).toBe("x");
  });
  it("changes one key and leaves the rest as it was", () => {
    expect(setHead(file, "about", "Reads.")).toBe(file.replace("Watches: fast", "Reads."));
    expect(setHead(file, "model", "codex")).toContain("Watches: fast\nmodel: codex\nskills:");
    expect(setHead(file, "face", "wink")).toContain("code-review,\nface: wink\n---\nWatch.");
    expect(setHead(file, "skills", "")).toBe(file.replace("skills: tdd, code-review,\n", ""));
    expect(setHead("Hi.", "about", "x")).toBe("---\nabout: x\n---\nHi.");
    expect(setHead(setHead("Hi.", "about", "x"), "about", "")).toBe("Hi.");
  });
  it("keeps what is being typed, spaces and all", () => {
    expect(headOf(setHead("Hi.", "about", "Reads "), "about")).toBe("Reads ");
    expect(headOf(setHead("Hi.", "about", "two\nlines"), "about")).toBe("two lines");
    expect(toldOf(setTold(file, "New.\n\n"))).toBe("New.\n\n");
    expect(toldOf(setTold("", "---\nnot: a header"))).toBe("---\nnot: a header");
  });
  it("names what it runs on as the model picker does", () => {
    expect(runsOn("claude:opus")).toEqual({ agent: "claude", model: "opus" });
    expect(runsOn("opencode:zen/kimi:free")).toEqual({ agent: "opencode", model: "zen/kimi:free" });
    expect(runsOn("api:openrouter/deepseek/v4")).toEqual({ agent: "api:openrouter", model: "deepseek/v4" });
    expect(runsOn("")).toEqual({ agent: "", model: "" });
    expect(modelLine(row("claude", "cli"), "opus")).toBe("claude:opus");
    expect(modelLine(row("claude", "cli"), "")).toBe("claude");
    expect(modelLine(row("api:openrouter", "api"), "deepseek/v4")).toBe("api:openrouter/deepseek/v4");
    expect(modelLine(row("api:openrouter", "api"), "")).toBe("");
  });
});
