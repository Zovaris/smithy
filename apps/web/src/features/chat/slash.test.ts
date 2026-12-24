import { beforeEach, describe, expect, it, vi } from "vitest";

const calls: string[] = [];
vi.mock("../../lib/actions", () => ({
  setSetting: async (k: string, v: string) => void calls.push("set " + k + " " + v),
  unsetSetting: async (k: string) => void calls.push("unset " + k),
  setSessionModel: async (id: string, m: string, e: string) => void calls.push("session " + id + " " + m + " " + e),
  setSessionGoal: async (id: string, g: string) => void calls.push("goal " + id + " " + g),
}));
const tools: unknown[] = [];
vi.mock("../../lib/jump", async (real) => ({
  ...(await real<typeof import("../../lib/jump")>()),
  openFiles: (id: string, path?: string, line?: number) => void tools.push({ kind: "files", id, path, line }),
  openPR: (id: string) => void tools.push({ kind: "pr", id }),
  openCommits: (id: string) => void tools.push({ kind: "commits", id }),
}));
vi.mock("../../lib/router", () => ({ go: (r: { name: string }) => void calls.push("go " + r.name) }));

const { run } = await import("./slash");

function ctx(s?: { id: string; agent: string; model?: string }) {
  const out = { note: "", shimmer: 0, pick: false, context: false, files: false };
  const c = {
    s: s as never,
    pend: [],
    log: [],
    detail: "expandable" as const,
    setPick: (o: boolean) => (out.pick = o),
    setNote: (n: string) => (out.note = n),
    setDetail: () => {},
    setInfo: () => {},
    show: () => {},
    shimmer: () => out.shimmer++,
    openContext: () => void (out.context = true),
  };
  return { c, out };
}
const tick = () => new Promise((r) => setTimeout(r, 0));

describe("/effort", () => {
  beforeEach(() => void (calls.length = 0));
  it("sets agent.effort, the next session's default, when no session is open", async () => {
    const { c, out } = ctx();
    run("effort", "low", c);
    await tick();
    expect(calls).toEqual(["set agent.effort low"]);
    expect(out.note).toBe("saved agent.effort = low: the next session starts with it");
    expect(out.shimmer).toBe(0);
  });
  it("puts agent.effort back with off or default, and shimmers on the top level", async () => {
    const { c, out } = ctx();
    run("effort", "off", c);
    run("effort", "default", c);
    run("effort", "medium", c);
    await tick();
    expect(calls).toEqual(["unset agent.effort", "unset agent.effort", "set agent.effort medium"]);
    expect(out.shimmer).toBe(1);
  });
  it("refuses a level smithy does not allow", async () => {
    const { c, out } = ctx();
    run("effort", "high", c);
    await tick();
    expect(calls).toEqual([]);
    expect(out.note).toBe("effort must be off or one of low, medium (smithy caps effort at medium)");
  });
  it("sets the open session's effort from a typed level, and opens the picker without one", async () => {
    const { c, out } = ctx({ id: "s-1", agent: "claude", model: "opus" });
    run("effort", "medium", c);
    await tick();
    expect(calls).toEqual(["session s-1 opus medium"]);
    expect(out.shimmer).toBe(1);
    run("effort", "", c);
    expect(out.pick).toBe(true);
  });
  it("tells an agent without an effort flag that it keeps its own", () => {
    const { c, out } = ctx({ id: "s-2", agent: "opencode" });
    run("effort", "low", c);
    expect(out.note).toBe("opencode keeps its own effort; /effort works for claude and codex");
  });
});

describe("/goal", () => {
  beforeEach(() => void (calls.length = 0));
  it("pins a goal on the open session, shows it, and clears it", async () => {
    const { c, out } = ctx({ id: "s-1", agent: "claude" });
    run("goal", "make the tests pass", c);
    await tick();
    expect(calls).toEqual(["goal s-1 make the tests pass"]);
    expect(out.note).toBe("goal set: make the tests pass");
    const shown = ctx({ id: "s-1", agent: "claude", goal: "ship it", goal_state: "met" } as never);
    run("goal", "", shown.c);
    expect(shown.out.note).toBe("goal met: ship it");
    run("goal", "clear", c);
    await tick();
    expect(calls[1]).toBe("goal s-1 ");
    expect(out.note).toBe("goal cleared");
  });
  it("needs an open session", () => {
    const { c, out } = ctx();
    run("goal", "x", c);
    expect(calls).toEqual([]);
    expect(out.note).toContain("open a session");
  });
});

describe("the commands that show something else", () => {
  it("go to the page or the part of Settings that has it, all of them real", async () => {
    const { PLACE } = await import("./slash");
    const { route } = await vi.importActual<typeof import("../../lib/router")>("../../lib/router");
    vi.stubGlobal("location", { hash: "" });
    run("bots", "", ctx().c);
    expect(location.hash).toBe("#/bots");
    run("keys", "", ctx().c);
    expect(location.hash).toBe("#/settings/keys");
    run("import", "codex", ctx().c);
    expect(location.hash).toBe("#/import?to=codex");
    vi.unstubAllGlobals();
    // A name no page has would land on the home.
    for (const [a, p] of Object.entries(PLACE))
      if (a !== "new") expect([a, route("#/" + p).name]).not.toEqual([a, "new"]);
  });
  it("open the part of the side panel that has it, also while it is closed", () => {
    const tabs: (string | undefined)[] = [];
    const { c } = ctx({ id: "s-1", agent: "claude" });
    for (const a of ["tend", "tasks", "links", "sidebar"])
      run(a, "", { ...c, show: (t?: string) => void tabs.push(t) });
    expect(tabs).toEqual(["Team", "Team", "Links", undefined]);
  });
  it("/chill asks for the calm view, wherever you are", () => {
    const seen: string[] = [];
    vi.stubGlobal("dispatchEvent", (e: Event) => seen.push(e.type));
    run("chill", "", ctx().c);
    vi.unstubAllGlobals();
    expect(seen).toEqual(["smithy:calm"]);
  });
});

describe("/context", () => {
  it("opens the context view for the open session and says why not without one", () => {
    const a = ctx({ id: "s-1", agent: "claude" });
    run("context", "", a.c);
    expect(a.out.context).toBe(true);
    const b = ctx();
    run("context", "", b.c);
    expect([b.out.context, b.out.note]).toEqual([false, "open a session first to inspect its context"]);
  });
});

describe("/files, /pr and /commits", () => {
  it("open the session tools for the open session and say why not without one", () => {
    const got = tools;
    const a = ctx({ id: "s-1", agent: "claude" });
    run("files", "", a.c);
    run("files", "web/a.ts:12", a.c);
    run("pr", "", a.c);
    run("commits", "", a.c);
    expect(got).toEqual([
      { kind: "files", id: "s-1" },
      { kind: "files", id: "s-1", path: "web/a.ts", line: 12 },
      { kind: "pr", id: "s-1" },
      { kind: "commits", id: "s-1" },
    ]);
    const b = ctx();
    run("files", "", b.c);
    expect(b.out.note).toBe("open a session first to browse its files");
    run("pr", "", b.c);
    expect(b.out.note).toBe("open a session first to see its branch and PR");
    run("commits", "", b.c);
    expect(b.out.note).toBe("open a session first to see its history");
    expect(got.length).toBe(4);
  });
});
