import { describe, expect, it } from "vitest";
import {
  addModel,
  addRole,
  checkRoster,
  moveModel,
  providersOf,
  removeModel,
  removeRole,
  setLimit,
  setModel,
  setRole,
  tierLabel,
  TIERS,
  toggle,
  validId,
  type Roster,
} from "./roles";

const base = (): Roster => ({
  limits: { max_depth: 3, max_running: 20 },
  models: [{ id: "claude:anthropic/opus", tier: "strong", roles: ["review"] }],
  roles: { build: { spawn: ["explore"] }, explore: { spawn: [] }, review: { spawn: ["explore"] } },
});
const BUILT = ["build", "explore", "review"];

describe("roster form", () => {
  it("checks a model id like smithy does", () => {
    for (const ok of ["claude:anthropic/opus", "opencode:deepseek/deepseek-chat#high", "codex:openai/gpt-5"])
      expect(validId(ok)).toBe(true);
    for (const bad of ["", "claude:opus", "Claude:a/b", "claude:a/b#", "claude:a/-b", "a b:c/d"])
      expect(validId(bad)).toBe(false);
  });
  it("adds, edits, reorders and removes models; a removed model leaves every fallback", () => {
    let r = addModel(base(), " opencode:deepseek/chat ", "cheap");
    expect(r.models.map((m) => [m.id, m.tier])).toEqual([
      ["claude:anthropic/opus", "strong"],
      ["opencode:deepseek/chat", "cheap"],
    ]);
    expect(addModel(r, "opencode:deepseek/chat", "mid")).toBe(r);
    expect(addModel(r, "bad", "mid")).toBe(r);
    r = setModel(r, "opencode:deepseek/chat", { roles: toggle([], "build"), fallback: ["claude:anthropic/opus"] });
    r = setModel(r, "claude:anthropic/opus", { tier: "mid" });
    expect(r.models[0].tier).toBe("mid");
    r = moveModel(r, 1, -1);
    expect(r.models[0].id).toBe("opencode:deepseek/chat");
    r = removeModel(r, "claude:anthropic/opus");
    expect(r.models).toEqual([{ id: "opencode:deepseek/chat", tier: "cheap", roles: ["build"], fallback: [] }]);
  });
  it("adds and edits roles; built-ins and roles still in use stay", () => {
    let r = addRole(base(), "fixer");
    expect(r.roles.fixer).toEqual({ spawn: [] });
    expect(addRole(r, "Bad Name")).toBe(r);
    r = setRole(r, "fixer", { spawn: ["explore"], about: "fixes" });
    r = setModel(r, "claude:anthropic/opus", { roles: ["review", "fixer"] });
    expect(removeRole(r, "fixer", BUILT)).toEqual({ roster: r, error: "claude:anthropic/opus still has role fixer" });
    expect(removeRole(r, "build", BUILT).error).toMatch(/built-in/);
    r = setModel(r, "claude:anthropic/opus", { roles: ["review"] });
    const out = removeRole(r, "fixer", BUILT);
    expect(out.error).toBe("");
    expect(out.roster.roles.fixer).toBeUndefined();
  });
  it("edits the limits and reports what smithy would refuse", () => {
    let r = setLimit(base(), "max_depth", 5);
    expect(r.limits.max_depth).toBe(5);
    expect(checkRoster(r)).toBe("");
    expect(checkRoster(setLimit(r, "max_depth", 6))).toMatch(/max_depth must be 1-5/);
    expect(checkRoster(setLimit(r, "max_depth", 0))).toMatch(/max_depth must be 1-5/);
    expect(checkRoster(setLimit(r, "max_depth", 1))).toBe("");
    expect(checkRoster(setLimit(r, "max_running", -1))).toMatch(/max_running/);
    r = setRole(r, "build", { spawn: ["ghost"] });
    expect(checkRoster(r)).toMatch(/unknown role "ghost"/);
  });
  it("finds custom providers from their rows, never a key", () => {
    const row = (key: string, value: string) => ({ key, value, src: "user", default: "", meaning: "", kind: "text" });
    const rows = [
      row("provider.kodo.url", "https://kodo/v1"),
      row("provider.kodo.protocol", "openai"),
      row("provider.kodo.models", "k-1,k-2"),
      row("provider.gw.url", "https://gw"),
    ];
    expect(providersOf(rows)).toEqual([
      { name: "kodo", url: "https://kodo/v1", protocol: "openai", models: "k-1,k-2" },
      { name: "gw", url: "https://gw", protocol: "", models: "" },
    ]);
  });
});

describe("tiers", () => {
  it("puts top above strong and labels it decide only", () => {
    expect(TIERS).toEqual(["cheap", "mid", "strong", "top"]);
    expect(tierLabel("top")).toBe("top · decide only");
    expect(tierLabel("mid")).toBe("mid");
  });
});
