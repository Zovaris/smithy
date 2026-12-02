import { describe, expect, it } from "vitest";
import { clock, controlOf, effortMax, effortOptions, effortSuggest, setEffortRules, groupSettings, headerLine, intent, modelEditable, withImages } from "./parity";

describe("effort, the same rules as the TUI", () => {
  it("completes /effort with the agent's levels, default first, like the TUI", () => {
    const l = effortSuggest("/effort ", "claude");
    expect(l.map((c) => c.fill)).toEqual(["/effort default", "/effort low", "/effort medium"]);
    expect(l[0].hint).toBe("off: back to the agent.effort setting");
    expect(l[2].hint).toBe("the top level smithy allows");
    expect(effortSuggest("/effort l", "").map((c) => c.name)).toEqual(["effort low"]);
    expect(effortSuggest("/effort low", "claude")).toEqual([]);
    expect(effortSuggest("/effort low x", "claude")).toEqual([]);
    expect(effortSuggest("/effort ", "opencode")).toEqual([]);
    expect(effortSuggest("/effor", "claude")).toEqual([]);
    expect(effortMax()).toBe("medium");
  });
  it("offers default, low and medium only to agents with an effort flag", () => {
    expect(effortOptions("claude")).toEqual(["", "low", "medium"]);
    expect(effortOptions("codex")).toEqual(["", "low", "medium"]);
    expect(effortOptions("acp:claude")).toEqual(["", "low", "medium"]);
    expect(effortOptions("opencode")).toEqual([]);
    expect(effortOptions("api:anthropic/claude-x")).toEqual([]);
  });
  it("reads the effort rules from the daemon, with the fallback for older daemons", () => {
    setEffortRules({ agents: ["gemini"], levels: ["low", "medium", "high"], max: "high" });
    expect(effortOptions("gemini")).toEqual(["", "low", "medium", "high"]);
    expect(effortOptions("claude")).toEqual([]);
    setEffortRules(undefined);
    expect(effortOptions("claude")).toEqual(["", "low", "medium"]);
    expect(effortOptions("gemini")).toEqual([]);
  });
  it("keeps an API session's model fixed: it is part of its agent", () => {
    expect(modelEditable("claude")).toBe(true);
    expect(modelEditable("api:openai/gpt")).toBe(false);
  });
});

describe("intent", () => {
  it("runs !cmd in the shell, never sends it", () => {
    expect(intent("!git status")).toEqual({ kind: "shell", cmd: "git status", bg: false });
    expect(intent("!& make build")).toEqual({ kind: "shell", cmd: "make build", bg: true });
    expect(intent("!&")).toEqual({ kind: "send", text: "!&" });
    expect(intent("!  ")).toEqual({ kind: "send", text: "!" });
  });
  it("runs a smithy command with its argument here", () => {
    expect(intent("/effort low")).toEqual({ kind: "action", name: "effort", arg: "low" });
    expect(intent(" /stop ")).toEqual({ kind: "action", name: "stop", arg: "" });
    expect(intent("/set warden.max 3")).toEqual({ kind: "action", name: "set", arg: "warden.max 3" });
  });
  it("sends skills and prose to the agent", () => {
    expect(intent("/smelt fix ci")).toEqual({ kind: "send", text: "/smelt fix ci" });
    expect(intent("hello")).toEqual({ kind: "send", text: "hello" });
  });
});

describe("withImages", () => {
  it("lists attached images the way the TUI does", () => {
    expect(withImages("look", [])).toBe("look");
    expect(withImages("look", ["/t/a.png", "/t/b.png"])).toBe("look\n\nAttached images:\n/t/a.png\n/t/b.png");
  });
});

describe("settings", () => {
  const row = (key: string, kind: string, extra = {}) => ({ key, value: "", src: "default", default: "", meaning: "", kind, ...extra });
  it("picks a typed control per kind", () => {
    expect(controlOf(row("guard.enabled", "bool"))).toBe("toggle");
    expect(controlOf(row("warden.merge", "enum", { options: ["auto", "manual"] }))).toBe("select");
    expect(controlOf(row("warden.max", "number"))).toBe("number");
    expect(controlOf(row("guard.block", "list"))).toBe("list");
    expect(controlOf(row("linear.team", "text"))).toBe("text");
    expect(controlOf(row("notify.telegram.token", "text", { secret: true }))).toBe("secret");
  });
  it("groups keys by their first word, in first-seen order", () => {
    const g = groupSettings([row("warden.max", "number"), row("agent.effort", "enum"), row("warden.mode", "text")]);
    expect(g.map((x) => [x.group, x.rows.map((r) => r.key)])).toEqual([
      ["warden", ["warden.max", "warden.mode"]],
      ["agent", ["agent.effort"]],
    ]);
  });
  it("lists btw.model with the session settings", () => {
    const g = groupSettings([row("session.model", "text"), row("shell.background_after", "text"), row("btw.model", "text")]);
    expect(g.map((x) => [x.group, x.rows.map((r) => r.key)])).toEqual([
      ["session", ["session.model", "btw.model"]],
      ["shell", ["shell.background_after"]],
    ]);
  });
});

describe("header", () => {
  it("reads like the TUI's: ◆ smithy version · project", () => {
    expect(headerLine("0.25.0", "/home/me/code/skills")).toBe("◆ smithy v0.25.0 · skills");
    expect(headerLine("", "")).toBe("◆ smithy");
    expect(headerLine("v0.25.0", "")).toBe("◆ smithy v0.25.0");
    expect(headerLine("dev", "")).toBe("◆ smithy dev");
  });
  it("shows the clock as HH:MM", () => {
    expect(clock(new Date(2026, 0, 2, 9, 5))).toBe("09:05");
  });
});
