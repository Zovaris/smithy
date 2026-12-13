import { describe, expect, it } from "vitest";
import tui from "../../../../cli/internal/surface/tui/chat/importpick.go?raw";
import type { ImportableSession } from "../../lib/api.gen";
import { groups, HARNESSES, targets } from "./importlist";

const s = (harness: string, id: string, updated: string): ImportableSession => ({
  harness,
  id,
  title: id,
  updated,
  resume: "",
});

describe("/import picker", () => {
  it("groups by harness in the TUI's order and names, newest first in each", () => {
    const tuiList = [...tui.matchAll(/\{"(\w+)", "([^"]+)"\}/g)].map((m) => [m[1], m[2]]);
    expect(tuiList.length).toBe(3);
    expect(HARNESSES).toEqual(tuiList);
    const g = groups([
      s("opencode", "o1", "2026-12-01T00:00:00Z"),
      s("claude", "c1", "2026-12-01T00:00:00Z"),
      s("claude", "c2", "2026-12-02T00:00:00Z"),
      s("codex", "x1", "2026-12-01T00:00:00Z"),
    ]);
    expect(g.map((x) => [x.name, x.rows.map((r) => r.id)])).toEqual([
      ["Claude Code", ["c2", "c1"]],
      ["Codex", ["x1"]],
      ["OpenCode", ["o1"]],
    ]);
  });
  it("drops empty groups and keeps an unknown harness last under its own name", () => {
    expect(groups([])).toEqual([]);
    expect(
      groups([s("zed", "z1", "2026-12-01T00:00:00Z"), s("codex", "x1", "2026-12-01T00:00:00Z")]).map((x) => x.name),
    ).toEqual(["Codex", "zed"]);
  });
  it("targets the usual agent first, then each ready one", () => {
    expect(
      targets([
        { name: "claude", kind: "cli", ready: true, detail: "" },
        { name: "gemini", kind: "cli", ready: false, detail: "" },
        { name: "api:openai", display: "OpenAI API", kind: "api", ready: true, detail: "" },
      ]),
    ).toEqual([
      { value: "", label: "The usual agent" },
      { value: "claude", label: "claude" },
      { value: "api:openai", label: "OpenAI API" },
    ]);
  });
});
