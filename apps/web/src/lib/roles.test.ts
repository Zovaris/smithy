import { describe, expect, it } from "vitest";
import { addEntry, entryOf, chainOf, moveEntry, primary, providersOf, removeEntry, ROLES, validEntry } from "./roles";

describe("role chains", () => {
  it("reads and edits a chain: add, reorder, make primary, remove", () => {
    let c = chainOf("claude:opus, codex:gpt-5");
    expect(c).toEqual(["claude:opus", "codex:gpt-5"]);
    c = addEntry(c, " mygw:sonnet ");
    expect(c).toEqual(["claude:opus", "codex:gpt-5", "mygw:sonnet"]);
    expect(addEntry(c, "codex:gpt-5")).toBe(c);
    c = moveEntry(c, 2, -1);
    expect(c).toEqual(["claude:opus", "mygw:sonnet", "codex:gpt-5"]);
    expect(moveEntry(c, 0, -1)).toBe(c);
    c = primary(c, 2);
    expect(c).toEqual(["codex:gpt-5", "claude:opus", "mygw:sonnet"]);
    expect(removeEntry(c, 1)).toEqual(["codex:gpt-5", "mygw:sonnet"]);
  });
  it("checks an entry like the daemon does", () => {
    for (const ok of ["claude:opus", "pi", "session", "api:openai/gpt-5", "acp:opencode", "opencode:anthropic/x"]) expect(validEntry(ok)).toBe(true);
    for (const bad of ["", "Claude:x", "claude:-x", "a b", "session:x", "claude:"]) expect(validEntry(bad)).toBe(false);
  });
  it("builds an entry from a picked agent and model", () => {
    expect(entryOf("claude", "cli", "opus")).toBe("claude:opus");
    expect(entryOf("claude", "cli", "")).toBe("claude");
    expect(entryOf("api:openai", "api", "gpt-5")).toBe("api:openai/gpt-5");
    expect(entryOf("api:openai", "api", "")).toBe("");
    expect(entryOf("session", "cli", "x")).toBe("session");
  });
  it("names every role, decisions included", () => {
    expect(ROLES.map((r) => r.role)).toEqual(["main", "cheap", "strong", "decisions", "btw"]);
  });
  it("finds custom providers from their rows, never a key", () => {
    const rows = [{ key: "provider.mygw.url", value: "https://gw", src: "user", default: "", meaning: "", kind: "text" }, { key: "roles.main", value: "", src: "default", default: "", meaning: "", kind: "list" }];
    expect(providersOf(rows)).toEqual([{ name: "mygw", url: "https://gw", protocol: "", models: "" }]);
  });
  it("reads an API provider's protocol and models", () => {
    const row = (key: string, value: string) => ({ key, value, src: "user", default: "", meaning: "", kind: "text" });
    const rows = [row("provider.kodo.url", "https://kodo/v1"), row("provider.kodo.protocol", "openai"), row("provider.kodo.models", "k-1,k-2")];
    expect(providersOf(rows)).toEqual([{ name: "kodo", url: "https://kodo/v1", protocol: "openai", models: "k-1,k-2" }]);
  });
});
