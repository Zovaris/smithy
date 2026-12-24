import { describe, expect, it } from "vitest";
import { agentRows, crumbs, maxOf, resultLine, running, withKids } from "./agenttree";
import { blank, fold, type Sess, type Store } from "./store";
import type { Ev } from "./store";

const s = (id: string, parent?: string, role?: string, model?: string, status: Sess["status"] = "working"): Sess => ({
  id,
  agent: "claude",
  dir: "/r",
  title: id,
  status,
  created: "",
  updated: "",
  parent,
  role,
  model,
});
const name = (r: ReturnType<typeof agentRows>[number]) =>
  r.kind === "agent" ? r.s.id + ":" + r.depth : "g:" + r.depth;

describe("agentRows", () => {
  it("indents the whole tree, to any depth", () => {
    const rows = agentRows([s("a"), s("b", "a"), s("c", "b"), s("d", "c")], new Set());
    expect(rows.map(name)).toEqual(["a:0", "b:1", "c:2", "d:3"]);
  });
  it("groups siblings with the same role and model, with progress", () => {
    const l = [
      s("p"),
      s("x1", "p", "build", "m1", "done"),
      s("x2", "p", "build", "m1"),
      s("y", "p", "review", "m2"),
      s("x3", "p", "build", "m1", "done"),
    ];
    const rows = agentRows(l, new Set());
    expect(rows[1]).toMatchObject({ kind: "group", role: "build", model: "m1", depth: 1, done: 2, open: true });
    expect(rows.map(name)).toEqual(["p:0", "g:1", "x1:2", "x2:2", "x3:2", "y:1"]);
  });
  it("hides a collapsed group's members and their subtrees", () => {
    const l = [s("p"), s("x1", "p", "build", "m1"), s("x2", "p", "build", "m1"), s("k", "x1")];
    const key = (agentRows(l, new Set())[1] as { key: string }).key;
    expect(agentRows(l, new Set([key])).map(name)).toEqual(["p:0", "g:1"]);
  });
  it("never groups a lone child or children without a role or model", () => {
    const rows = agentRows([s("p"), s("a", "p", "build", "m"), s("b", "p"), s("c", "p")], new Set());
    expect(rows.every((r) => r.kind === "agent")).toBe(true);
  });
  it("survives a parent cycle", () => {
    expect(agentRows([s("a", "b"), s("b", "a")], new Set()).length).toBe(2);
  });
});

describe("crumbs", () => {
  it("lists the ancestors from the root down", () => {
    const st = { ...blank(), sessions: { a: s("a"), b: s("b", "a"), c: s("c", "b") } } as Store;
    expect(crumbs(st, "c").map((x) => x.id)).toEqual(["a", "b"]);
    expect(crumbs(st, "a")).toEqual([]);
  });
  it("stops on a cycle or a parent it does not know", () => {
    const st = { ...blank(), sessions: { a: s("a", "b"), b: s("b", "a"), c: s("c", "gone") } } as Store;
    expect(crumbs(st, "a").length).toBeLessThanOrEqual(1);
    expect(crumbs(st, "c")).toEqual([]);
  });
});

let seq = 0;
const ev = (kind: string, data: unknown, session: string): Ev => ({
  seq: ++seq,
  time: "2026-11-25T10:00:00Z",
  kind,
  session,
  data,
});
const child = { id: "k", agent: "claude", dir: "/r", title: "k", parent: "p", status: "done" };

describe("resultLine", () => {
  const talk = (text: string) =>
    [ev("session_started", child, "k"), ev("session_message", { role: "agent", text }, "k")].reduce(fold, blank());
  it("prefers the standard result's first summary line", () => {
    expect(
      resultLine(talk("work\ndone: completed\nsummary: added retry to the client\nsummary: 4 tests\nverdict: ok"), "k"),
    ).toBe("added retry to the client");
  });
  it("falls back to the done state, then the last line of the answer", () => {
    expect(resultLine(talk("done: failed\nverdict: no key"), "k")).toBe("failed: no key");
    expect(resultLine(talk("first\n\nlast words here"), "k")).toBe("last words here");
  });
  it("is empty while the child has said nothing", () => {
    expect(resultLine([ev("session_started", child, "k")].reduce(fold, blank()), "k")).toBe("");
  });
});

describe("withKids", () => {
  it("keeps finished descendants of a live session, and drops finished roots", () => {
    const l = [
      s("a"),
      s("b", "a", "x", "m", "done"),
      s("c", "b", undefined, undefined, "done"),
      s("old", undefined, undefined, undefined, "done"),
    ];
    expect(withKids(l, [l[0]]).map((x) => x.id)).toEqual(["a", "b", "c"]);
  });
});

describe("maxOf", () => {
  const row = (value: string) => [{ key: "session.max", value }];
  it("reads session.max, 20 when unset or out of range", () => {
    expect(maxOf(row("60"))).toBe(60);
    expect(maxOf(row(""))).toBe(20);
    expect(maxOf(row("500"))).toBe(20);
    expect(maxOf([])).toBe(20);
  });
});

describe("running", () => {
  it("counts working and waiting sessions", () => {
    expect(
      running([s("a"), s("b", "a", undefined, undefined, "needs_you"), s("c", "a", undefined, undefined, "done")]),
    ).toBe(2);
  });
});
