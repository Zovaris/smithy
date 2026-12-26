import { describe, expect, it } from "vitest";
import { nameOf } from "./modelname";

describe("nameOf", () => {
  const l = [{ id: "opus", name: "Opus 5.6", default: true }, { id: "opencode/deepseek-v4.1-flash-free" }];
  it("is the name the agent gives, else the id without its provider", () => {
    expect(nameOf(l, "opus")).toBe("Opus 5.6");
    expect(nameOf(l, "opencode/deepseek-v4.1-flash-free")).toBe("deepseek-v4.1-flash-free");
    expect(nameOf([], "openrouter/z-ai/glm-5")).toBe("glm-5");
  });
  it("is the agent's own default without an id, and nothing when it does not say", () => {
    expect(nameOf(l, "")).toBe("Opus 5.6");
    expect(nameOf([], "")).toBe("");
  });
});
