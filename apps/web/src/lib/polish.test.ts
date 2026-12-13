import { describe, expect, it } from "vitest";
import { filterSessions, isSample, place, type Dec, type Sess } from "./store";
import { modelShown, type ModelList } from "./setup";
import { benchEstimate, capOf } from "./stats";

const sess = (id: string, title: string, dir = "/w/" + id, agent = "claude"): Sess => ({
  id,
  title,
  dir,
  agent,
  status: "done",
  created: "",
  updated: "",
});

describe("session filter", () => {
  const list = [
    sess("a", "Add retry", "/w/api"),
    sess("b", "hola", "/w/web", "codex"),
    sess("c", "Fix login", "/w/api"),
  ];
  it("matches the title, the project folder or the agent, ignoring case", () => {
    expect(filterSessions(list, "RETRY").map((s) => s.id)).toEqual(["a"]);
    expect(filterSessions(list, "web").map((s) => s.id)).toEqual(["b"]);
    expect(filterSessions(list, "codex").map((s) => s.id)).toEqual(["b"]);
  });
  it("keeps every session for an empty or blank filter", () => {
    expect(filterSessions(list, "  ")).toHaveLength(3);
  });
  it("place is the project folder's last name", () => {
    expect(place(sess("a", "x", "/Users/me/Codes/smithy/"))).toBe("smithy");
    expect(place(sess("a", "x", ""))).toBe("");
  });
});

describe("sample decisions", () => {
  const d = (id: string): Dec => ({ id, session: "", question: "q", options: [], asked: "" });
  it("the /ask sample and the demo questions are samples; real asks are not", () => {
    expect(isSample(d("ask:web-lx3k"))).toBe(true);
    expect(isSample(d("ask:demod3b0cbc8"))).toBe(true);
    expect(isSample(d("ask:mcp-1a2b3c4d"))).toBe(false);
    expect(isSample(d("guard-1"))).toBe(false);
  });
});

describe("model field", () => {
  const l: ModelList = {
    agent: "claude",
    source: "cli",
    fetched: "",
    models: [{ id: "claude-haiku-4-5", name: "Claude Haiku 4.5" }, { id: "opus" }],
  };
  it("shows the display name with the id when the agent reports one", () => {
    expect(modelShown(l, "claude-haiku-4-5", "cli")).toBe("Claude Haiku 4.5 · claude-haiku-4-5");
    expect(modelShown(l, "opus", "cli")).toBe("opus");
    expect(modelShown(l, "typed-one", "cli")).toBe("typed-one");
  });
  it("empty is the agent default for a CLI, nothing for an API agent", () => {
    expect(modelShown(l, "", "cli")).toBe("agent default");
    expect(modelShown(null, "", "api")).toBe("");
  });
});

describe("bench estimate", () => {
  const run = (agent: string, seconds: number, cost?: number) => ({
    agent,
    seconds,
    usage: cost == null ? {} : { cost_usd: cost },
  });
  it("averages the agent's past runs", () => {
    expect(benchEstimate([run("claude", 100, 1), run("claude", 300, 3), run("codex", 9, 9)], "claude")).toEqual({
      runs: 2,
      seconds: 200,
      cost: 2,
    });
  });
  it("leaves the cost out when no past run reported one, and is empty with no runs", () => {
    expect(benchEstimate([run("codex", 60)], "codex")).toEqual({ runs: 1, seconds: 60, cost: null });
    expect(benchEstimate([], "claude")).toEqual({ runs: 0, seconds: 0, cost: null });
  });
});

describe("daily cap", () => {
  const row = (value: string) => ({ key: "auto.max_cost_per_day", value, src: "", default: "", meaning: "", kind: "" });
  it("reads auto.max_cost_per_day; empty or bad means no cap", () => {
    expect(capOf([row("120")])).toBe(120);
    expect(capOf([row("")])).toBeNull();
    expect(capOf([row("lots")])).toBeNull();
    expect(capOf([])).toBeNull();
  });
});
