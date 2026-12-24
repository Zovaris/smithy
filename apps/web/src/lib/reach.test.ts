import { describe, expect, it } from "vitest";
import type { SkillInfo, ToolServer, Use } from "./reach";
import {
  bare,
  first,
  groups,
  health,
  idle,
  nameOf,
  named,
  ranked,
  shaky,
  skillGroup,
  skillLine,
  sortSkills,
  used,
  whoUses,
  words,
} from "./reach";

const use = (o: Partial<Use> = {}): Use => ({ calls7: 0, failed7: 0, calls30: 0, failed30: 0, total: 0, ...o });
const now = Date.parse("2026-01-10T12:00:00Z");

describe("words", () => {
  it.each([
    ["npx -y some-server", ["npx", "-y", "some-server"]],
    [`  run "a b" 'c "d"' e\\ f  `, ["run", "a b", 'c "d"', "e f"]],
    [`x ""`, ["x", ""]],
    ["", []],
  ])("%s", (line, want) => expect(words(line)).toEqual(want));
});

describe("nameOf", () => {
  it.each([
    ["https://mcp.linear.app/mcp", "linear"],
    ["npx -y @playwright/mcp@latest", "playwright"],
    ["npx -y some-server", "some"],
    ["/usr/local/bin/docs-mcp --port 1", "docs"],
    ["bunx @zovaris/code-mode-mcp", "code-mode"],
    ["", ""],
  ])("%s is %s", (where, want) => expect(nameOf(where)).toBe(want));
});

describe("used", () => {
  it("counts the days asked for, else says when it was last", () => {
    const u = use({ calls7: 1, calls30: 4, last: "2026-01-10T10:00:00Z" });
    expect(used(u, 7, now)).toBe("1 time");
    expect(used(u, 30, now)).toBe("4 times");
    expect(used(use({ last: "2025-11-10T10:00:00Z", total: 2 }), 30, now)).toMatch(/^last .+ ago$/);
    expect(used(use(), 7, now)).toBe("never");
  });
});

const server = (name: string, kind: string, tools: [string, number, number][], enabled = true): ToolServer => ({
  name,
  kind,
  enabled,
  switch: true,
  agents: [],
  use: use({ calls30: tools.reduce((n, t) => n + t[1], 0) }),
  tools: tools.map(([n, c, f]) => ({
    name: n,
    enabled: true,
    switch: true,
    use: use({ calls30: c, failed30: f }),
  })),
});

describe("tools", () => {
  const l = [
    server("smithy", "smithy", [
      ["ask", 5, 0],
      ["time", 0, 0],
    ]),
    server("docs", "external", [["find", 10, 4]]),
    server("old", "external", []),
    server("off", "external", [], false),
  ];
  it("ranks what was used and points at what fails", () => {
    expect(ranked(l, 30).map((t) => t.name)).toEqual(["find", "ask"]);
    expect(shaky(ranked(l, 30)).map((t) => t.name)).toEqual(["find"]);
    expect(shaky([{ server: "a", name: "b", n: 2, bad: 2 }])).toEqual([]);
  });
  it("finds the servers nobody uses", () => expect(idle(l).map((s) => s.name)).toEqual(["old"]));
  it("says nothing of one just added", () => expect(idle(l, new Set(["old"]))).toEqual([]));
});

describe("health", () => {
  const u = (calls30: number, failed30 = 0) => ({ calls7: 0, failed7: 0, calls30, failed30, total: calls30 }) as Use;
  const t = (name: string, use: Use, enabled = true) => ({ name, enabled, switch: true, use });
  const s = (enabled: boolean, tools: ReturnType<typeof t>[]) =>
    ({ name: "x", enabled, tools }) as unknown as ToolServer;
  it("counts only what is on, in the days asked for", () => {
    const l = [s(true, [t("a", u(9, 1)), t("b", u(0)), t("c", u(4), false)]), s(false, [t("d", u(7))])];
    expect(health(l, 30)).toEqual({ calls: 9, failed: 1, tools: 2, unused: 1 });
    expect(health(l, 7)).toEqual({ calls: 0, failed: 0, tools: 2, unused: 2 });
  });
});

describe("skillLine", () => {
  it("has a line for a person for each skill of smithy, else the first sentence of its own", () => {
    for (const name of ["use-smithy", "smelt", "warden", "ledger", "scout", "tend", "hush", "simple", "refine"])
      expect(skillLine({ name, from: "smithy", about: "Use when" }), name).not.toBe("Use when");
    expect(skillLine({ name: "hush", from: "user", about: "Mine. More." })).toBe("Mine");
    expect(skillLine({ name: "x", from: "user" })).toBe("It does not say what it does");
  });
});

describe("skills", () => {
  const s = (name: string, from: string, projects?: string[]) => ({ name, from, projects }) as SkillInfo;
  it("sorts and groups them by where they come from", () => {
    const l = sortSkills([s("z", "project", ["/w/shop"]), s("b", "user"), s("a", "user"), s("x", "smithy")]);
    expect(groups(l, skillGroup).map(([g, x]) => [g, x.map((y) => y.name)])).toEqual([
      ["From smithy", ["x"]],
      ["Yours", ["a", "b"]],
      ["In shop", ["z"]],
    ]);
  });
  it("shows the text without its frontmatter", () => {
    expect(bare("---\nname: a\n---\n\n# A\n")).toBe("# A");
    expect(bare("# A\n---\nb\n---\n")).toBe("# A\n---\nb\n---");
  });
  it("joins wrapped lines and leaves code, tables and lists alone", () => {
    expect(bare("One\ntwo.\n\n- a\n  b\n- c\n1. d\n```\nx\ny\n```\nz\n| a |\n| b |")).toBe(
      "One two.\n\n- a b\n- c\n1. d\n```\nx\ny\n```\nz\n| a |\n| b |",
    );
  });
});

describe("words for people", () => {
  it("takes the first sentence", () => {
    expect(first("Save one fact. Never secrets.")).toBe("Save one fact");
    expect(first("Runs v1.2 of it")).toBe("Runs v1.2 of it");
    expect(first()).toBe("");
  });
  it("names agents and who uses an app", () => {
    expect(named(["claude", "codex", "acp"])).toBe("Claude Code, Codex and ACP agents");
    expect(whoUses({ all_bots: false, bots: [], sessions: false, ask: true })).toBe("");
    expect(whoUses({ all_bots: false, bots: ["ada"], sessions: true, ask: true })).toBe("ada and coding sessions");
    expect(whoUses({ all_bots: true, bots: ["ada"], sessions: false, ask: true })).toBe("every bot");
  });
});
