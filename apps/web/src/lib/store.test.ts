import { describe, expect, it } from "vitest";
import {
  agentName,
  alone,
  sessionModel,
  ago,
  argLine,
  blank,
  copied,
  fold,
  foldAll,
  initials,
  kindOf,
  open,
  picks,
  primary,
  seed,
  sessionOf,
  sessions,
  setNames,
  taken,
  tree,
  groupSessions,
  projectGroups,
  type Ev,
  type Sess,
  type Store,
} from "./store";
import { parse, totals, withComments } from "./diff";
import { strays } from "./strays";
import { fallbacks } from "./fallback";

let seq = 0;
const ev = (kind: string, data: unknown, session = "s-1", time = "2026-11-25T10:00:00Z"): Ev => ({
  seq: ++seq,
  time,
  kind,
  session,
  data,
});
const run = (...es: Ev[]): Store => es.reduce(fold, blank());
const started = (id = "s-1", title = "Add retry") =>
  ev("session_started", { id, agent: "claude", model: "sonnet", dir: "/r", title, status: "done" }, id);

it("reads every line of a change, also one that looks like a header", () => {
  const [f, g] = parse(
    "diff --git a/q.sql b/q.sql\n--- a/q.sql\n+++ b/q.sql\n@@ -1 +1 @@\n--- old note\n+++ i;\ndiff --git a/n b/n\nnew file mode 100644\n--- /dev/null\n+++ b/n\n@@ -0,0 +1 @@\n+x\n",
  );
  expect([f.path, f.add, f.del, g.path, g.add]).toEqual(["q.sql", 1, 1, "n", 1]);
});

describe("fold", () => {
  it("records a child's parent and orders children under their parent", () => {
    const s = run(
      started("s-a", "parent"),
      started("s-z", "other"),
      ev("session_started", { id: "s-b", agent: "claude", dir: "/r", title: "child", parent: "s-a" }, "s-b"),
    );
    expect(s.sessions["s-b"].parent).toBe("s-a");
    expect(tree(sessions(s)).map((x) => x.id)).toEqual(["s-z", "s-a", "s-b"]);
  });
  it("says while a chat is being summed up, then leaves a line with how it went", () => {
    const busy = run(started(), ev("session_compaction", { state: "running" }));
    expect(busy.compacting?.["s-1"]).toBe(true);
    expect(busy.convo["s-1"]).toEqual([]);
    const done = run(
      started(),
      ev("session_compaction", { state: "queued" }),
      ev("session_compaction", { state: "done" }),
    );
    expect(done.compacting?.["s-1"]).toBe(false);
    expect(done.convo["s-1"]).toMatchObject([
      { kind: "note", text: "The start of this chat was summed up to free space." },
    ]);
    const bad = run(started(), ev("session_compaction", { state: "failed", detail: "no model" }));
    expect(bad.convo["s-1"]).toMatchObject([{ kind: "note", text: "The chat could not be summed up: no model" }]);
  });
  it("marks the answer a failed status ends as failed, and only that one", () => {
    const s = run(
      started(),
      ev("session_message", { role: "user", text: "a" }),
      ev("session_message", { role: "agent", text: "ok" }),
      ev("session_status", { status: "done" }),
      ev("session_message", { role: "user", text: "b" }),
      ev("session_message", { role: "agent", text: "error: no key" }),
      ev("session_status", { status: "failed" }),
    );
    const l = s.convo["s-1"];
    expect(l[1]).not.toHaveProperty("failed");
    expect(l[3]).toMatchObject({ kind: "agent", failed: true });
  });
  it("puts usage sent before a whole answer (codex) on that answer's turn", () => {
    const s = run(
      started(),
      ev("session_message", { role: "user", text: "hi" }),
      ev("session_usage", { input_tokens: 9, output_tokens: 154, gen_ms: 5250 }),
      ev("session_message", { role: "agent", text: "answer" }),
    );
    const l = s.convo["s-1"];
    expect(l.length).toBe(2);
    expect(l[1]).toMatchObject({ kind: "agent", out: 154, gen: 5250 });
  });
  it("keeps each message's seq, the id a fork starts from, and the fork's parent", () => {
    const s = run(
      started(),
      ev("session_message", { role: "user", text: "hi" }),
      ev("session_text", { text: "hel" }),
      ev("session_message", { role: "agent", text: "hel" }),
      ev(
        "session_started",
        { id: "s-f", agent: "claude", dir: "/r", title: "Add retry", fork_of: "s-1", fork_at: 4 },
        "s-f",
      ),
    );
    const [you, agent] = s.convo["s-1"] as { kind: string; seq?: number }[];
    expect([you.kind, you.seq, agent.kind, agent.seq]).toEqual(["you", seq - 3, "agent", seq - 1]);
    expect(s.sessions["s-f"]).toMatchObject({ fork_of: "s-1", fork_at: 4 });
  });
  it("links a cut session to its successor both ways", () => {
    const s = run(
      started(),
      ev("session_started", { id: "s-c", agent: "claude", dir: "/r", title: "t", cut_from: "s-1" }, "s-c"),
      ev("session_cut", { to: "s-c" }),
    );
    expect(s.sessions["s-1"].cut_to).toBe("s-c");
    expect(s.sessions["s-c"].cut_from).toBe("s-1");
  });
  it("shows a bus message where the receiver got it", () => {
    const s = run(
      started("s-a"),
      ev("session_message", { role: "user", by: "session:s-b", text: "Message from session s-b: done" }, "s-a"),
    );
    expect(s.convo["s-a"]).toMatchObject([{ kind: "you", text: "Message from session s-b: done" }]);
  });
  it("keeps the daemon's log lines for /log, newest last and at most 200", () => {
    const lines = Array.from({ length: 205 }, (_, i) => ev("log", { line: "daemon: " + i }, ""));
    const s = run(...lines);
    expect(s.log.length).toBe(200);
    expect(s.log[199]).toBe("daemon: 204");
  });
  it("keeps workflow notifications, newest last and at most 20", () => {
    const s = run(
      ...Array.from({ length: 22 }, (_, i) => ev("workflow_note", { workflow: "d", title: "t" + i, text: "why" }, "")),
    );
    expect(s.notes.length).toBe(20);
    expect(s.notes[19]).toEqual({ at: "2026-11-25T10:00:00Z", workflow: "d", title: "t21", text: "why" });
  });
  it("pins a session's goal and notes each change in the conversation", () => {
    const s = run(
      started(),
      ev("session_goal", { goal: "ship it" }),
      ev("session_goal", { goal: "ship it", state: "met", turns: 2 }),
    );
    expect([s.sessions["s-1"].goal, s.sessions["s-1"].goal_state]).toEqual(["ship it", "met"]);
    const said = (st: Store) =>
      st.convo["s-1"]
        .flatMap((i) => (i.kind === "agent" ? i.parts : []))
        .map((p) => (p.kind === "text" ? p.text.trim() : ""));
    expect(said(s)).toEqual(["goal set: ship it", "goal met"]);
    const c = run(started(), ev("session_goal", { goal: "x" }), ev("session_goal", { goal: "" }));
    expect(c.sessions["s-1"].goal).toBe("");
    expect(said(c)).toEqual(["goal set: x", "goal cleared"]);
  });
  it("keeps a session's model and effort when /model or /effort changes them", () => {
    const s = run(started(), ev("session_model", { model: "opus", effort: "low" }));
    expect([s.sessions["s-1"].model, s.sessions["s-1"].effort]).toEqual(["opus", "low"]);
  });
  it("moves a role session to its fallback agent and notes it", () => {
    const note = "claude usage limit → using codex:gpt-5 (role main)";
    const s = run(
      started(),
      ev("session_notice", { text: note, fallback: "true" }),
      ev("session_model", { model: "gpt-5", effort: "", agent: "codex" }),
    );
    expect([s.sessions["s-1"].agent, s.sessions["s-1"].model]).toEqual(["codex", "gpt-5"]);
    expect(s.convo["s-1"].at(-1)).toMatchObject({ kind: "note", text: note });
    const t = Date.parse("2026-11-25T10:00:00Z");
    const w = run(
      started(),
      ev("session_notice", { text: "warning: x" }),
      ev("session_notice", { text: note, fallback: "true" }),
    );
    expect(fallbacks(w.convo["s-1"], t)).toEqual([note]);
    expect(fallbacks(w.convo["s-1"], t + 1000)).toEqual([]);
  });
  it("ends a cancelled spawned task as cancelled, not working", () => {
    const s = run(
      started("s-1", "one"),
      ev("session_status", { status: "working" }, "s-1"),
      ev("session_status", { status: "cancelled", detail: "cancelled" }, "s-1"),
    );
    expect(sessions(s).map((x) => x.status)).toEqual(["cancelled"]);
  });
  it("starts a session and moves the latest updated to the top", () => {
    const s = run(started("s-1", "one"), started("s-2", "two"), ev("session_status", { status: "working" }, "s-1"));
    expect(sessions(s).map((x) => [x.id, x.status])).toEqual([
      ["s-1", "working"],
      ["s-2", "done"],
    ]);
  });
  it("ignores events at or below the last seq", () => {
    const a = started();
    const s = fold(run(a), a);
    expect(s.order).toEqual(["s-1"]);
  });
  it("streams text, groups tools and skips the duplicate final reply", () => {
    const s = run(
      started(),
      ev("session_message", { role: "user", text: "add retry" }),
      ev("session_text", { text: "Reading " }),
      ev("session_text", { text: "the sender." }),
      ev("session_tool", { name: "Read", args: { file_path: "a.go" } }),
      ev("session_tool", { name: "Edit", args: { file_path: "a.go" } }),
      ev("session_text", { text: "Done." }),
      ev("session_message", { role: "agent", text: "Reading the sender.Done." }),
    );
    const c = s.convo["s-1"];
    expect(c.map((i) => i.kind)).toEqual(["you", "agent"]);
    const parts = (c[1] as Extract<(typeof c)[1], { kind: "agent" }>).parts;
    expect(parts.map((p) => p.kind)).toEqual(["text", "tools", "text"]);
    expect(parts[0]).toEqual({ kind: "text", text: "Reading the sender." });
  });
  it("lets a different final reply replace noisy streamed text", () => {
    const s = run(
      started(),
      ev("session_text", { text: 'ms":1}\n' }),
      ev("session_tool", { name: "Read" }),
      ev("session_message", { role: "agent", text: "Clean." }),
    );
    expect((s.convo["s-1"][0] as any).parts).toEqual([
      { kind: "tools", tools: [{ name: "Read", at: "2026-11-25T10:00:00Z" }] },
      { kind: "text", text: "Clean." },
    ]);
  });
  it("keeps what it said between its steps when the final reply is only the end", () => {
    const s = run(
      started(),
      ev("session_text", { text: "I read it first." }),
      ev("session_tool", { name: "Read" }),
      ev("session_text", { text: "It is\n\nfixed." }),
      ev("session_message", { role: "agent", text: "It is fixed." }),
    );
    expect((s.convo["s-1"][0] as any).parts.map((p: any) => p.text ?? p.kind)).toEqual([
      "I read it first.",
      "tools",
      "It is\n\nfixed.",
    ]);
  });
  it("shows a call from its start, and puts its end in the same place", () => {
    const tools = (s: Store) =>
      (s.convo["s-1"][0] as any).parts.flatMap((p: any) => (p.kind === "tools" ? p.tools : [p.text]));
    let s = run(
      started(),
      ev("session_tool_start", { id: "a", name: "Bash", args: { command: "sleep" } }),
      ev("session_tool_start", { id: "b", name: "Read" }),
    );
    expect(tools(s).map((t: any) => [t.id, t.running])).toEqual([
      ["a", true],
      ["b", true],
    ]);
    s = fold(s, ev("session_text", { text: "Meanwhile." }));
    s = fold(s, ev("session_tool", { id: "a", name: "Bash", output: "ok" }));
    expect(tools(s).map((t: any) => t.output ?? t.running ?? t)).toEqual(["ok", true, "Meanwhile."]);
    expect(tools(fold(s, ev("session_tool", { id: "c", name: "Bash" })))).toHaveLength(4);
  });
  describe("a message sent while a turn runs", () => {
    const you = (text: string) => ev("session_message", { role: "user", text });
    const says = (text: string) => ev("session_text", { text });
    const status = (status: string, detail = "") => ev("session_status", { status, detail });
    const shape = (s: Store) =>
      s.convo["s-1"].map((i: any) => (i.kind === "you" ? i.text + (i.wait ? ":" + i.wait : "") : i.parts[0]?.text));
    const two = () =>
      run(started(), status("done"), you("one"), status("working"), says("A"), you("two"), you("three"));
    it("waits after the answer that goes on, then gets its own", () => {
      let s = run(started(), status("done"), you("one"), status("working"), you("two"));
      s = [says("A"), ev("session_tool", { name: "Read" })].reduce(fold, s);
      expect(shape(s)).toEqual(["one", "A", "two:next"]);
      expect(taken(s.convo["s-1"])).toBe(2);
      s = [ev("session_message", { role: "agent", text: "A" }), ev("session_cache", {}), says("B")].reduce(fold, s);
      expect(shape(s)).toEqual(["one", "A", "two", "B"]);
      s = [ev("session_cache", {}), status("done"), you("three")].reduce(fold, s);
      expect(shape(s)).toEqual(["one", "A", "two", "B", "three"]);
    });
    it("goes one by one", () => {
      expect(shape(fold(two(), ev("session_cache", {})))).toEqual(["one", "A", "two", "three:next"]);
    });
    it("is lost when the session is stopped, and does not take the next answer", () => {
      const was = two();
      const s = [status("done", "stopped"), ev("session_cache", {}), you("four"), status("working"), says("D")].reduce(
        fold,
        was,
      );
      expect(shape(s)).toEqual(["one", "A", "two:lost", "three:lost", "four", "D"]);
    });
    it("had its answer in a log that does not say where a turn ends", () => {
      expect(shape(fold(two(), status("done")))).toEqual(["one", "A", "two", "three"]);
    });
  });
  it("uses the final reply when nothing streamed", () => {
    const s = run(
      started(),
      ev("session_message", { role: "user", text: "hi" }),
      ev("session_message", { role: "agent", text: "hello" }),
    );
    expect(s.convo["s-1"][1]).toMatchObject({ kind: "agent", parts: [{ kind: "text", text: "hello" }] });
  });
  it("puts a decision inline in its session and closes it when answered", () => {
    let s = run(
      started(),
      ev("decision_asked", {
        id: "perm:s-1/1",
        question: "Run rm?",
        options: ["run once", "always allow this pattern", "deny"],
      }),
    );
    expect(open(s).map((d) => [d.id, d.session])).toEqual([["perm:s-1/1", "s-1"]]);
    expect(s.convo["s-1"][0]).toMatchObject({ kind: "agent", parts: [{ kind: "decision", id: "perm:s-1/1" }] });
    s = fold(s, ev("decision_answered", { id: "perm:s-1/1", answer: "deny", by: "me" }, ""));
    expect(open(s)).toEqual([]);
    expect(s.decisions[0]).toMatchObject({ answer: "deny", by: "me" });
  });
  it("shows a question card after a reload, when /v1/state seeded it before the replay", () => {
    const seeded = seed(blank(), [{ id: "ask:q9", question: "Ship it?", options: ["yes", "no"] }]);
    const evs = [started(), ev("decision_asked", { id: "ask:q9", question: "Ship it?", options: ["yes", "no"] })];
    const s = evs.reduce(fold, seeded);
    expect(s.decisions).toHaveLength(1);
    expect(s.decisions[0].session).toBe("s-1");
    expect(s.convo["s-1"][0]).toMatchObject({ kind: "agent", parts: [{ kind: "decision", id: "ask:q9" }] });
    expect(fold(s, evs[1]).convo["s-1"][0]).toMatchObject({ parts: [{ kind: "decision", id: "ask:q9" }] });
    expect((fold(s, evs[1]).convo["s-1"][0] as { parts: unknown[] }).parts).toHaveLength(1);
  });
  it("sums usage and keeps the latest diff", () => {
    const s = run(
      started(),
      ev("session_usage", { input_tokens: 10, output_tokens: 2, cost_usd: 0.1 }),
      ev("session_usage", { input_tokens: 5, output_tokens: 1 }),
      ev("session_diff", { stat: "1 file", patch: "p1" }),
      ev("session_diff", { stat: "2 files", patch: "p2" }),
    );
    expect(s.sessions["s-1"].usage).toEqual({ input_tokens: 15, output_tokens: 3, cost_usd: 0.1 });
    expect(s.diffs["s-1"].patch).toBe("p2");
  });
  it("leaves cost unknown when no event priced it", () => {
    const s = run(started(), ev("session_usage", { input_tokens: 1, output_tokens: 1 }));
    expect(s.sessions["s-1"].usage?.cost_usd).toBeUndefined();
  });
  it("keeps multi-select and free-text flags of a question", () => {
    const s = run(
      started(),
      ev("decision_asked", {
        id: "ask:q1",
        question: "Which checks?",
        options: ["lint", "test"],
        multi: true,
        other: true,
      }),
    );
    expect(s.decisions[0]).toMatchObject({ multi: true, other: true });
    const t = seed(blank(), [{ id: "ask:q2", question: "Db?", options: ["a"], other: true }]);
    expect(t.decisions[0]).toMatchObject({ multi: false, other: true });
    expect(picks(["lint", "test", "e2e"], new Set([2, 0]))).toBe("lint, e2e");
  });

  it("seeds pending decisions once", () => {
    const s = seed(seed(blank(), [{ id: "guard:ab", question: "Run x?" }]), [{ id: "guard:ab", question: "Run x?" }]);
    expect(s.decisions).toHaveLength(1);
    expect(s.decisions[0].options).toEqual(["yes", "no"]);
    expect(s.decisions[0].free).toBe(true);
  });
});

describe("helpers", () => {
  it("finds the session of a permission decision", () => {
    expect(sessionOf("perm:s-9/2")).toBe("s-9");
    expect(sessionOf("guard:ab")).toBe("");
    expect(sessionOf("guard:ab", "s-3")).toBe("s-3");
  });
  it("reads an API session's model from its agent", () => {
    expect(sessionModel("api:good/m2", "")).toBe("m2");
    expect(sessionModel("api:good", "")).toBe("");
    expect(sessionModel("claude", "")).toBe("");
    expect(sessionModel("claude", "opus")).toBe("opus");
  });
  it("knows when a folder is one session's alone", () => {
    const st = (...l: Partial<Sess>[]) =>
      ({ ...blank(), sessions: Object.fromEntries(l.map((s) => [s.id, { dir: "/w", ...s }])) }) as Store;
    const s = { id: "a", dir: "/w" } as Sess;
    expect(alone(st(s), s)).toBe(true);
    expect(alone(st(s, { id: "b" }), s)).toBe(false);
    expect(alone(st(s, { id: "b", dir: "/x" }, { id: "c", parent: "a" }), s)).toBe(true);
    expect(alone(st({ id: "a", cut_from: "b" }, { id: "b", cut_to: "a" }), { ...s, cut_from: "b" })).toBe(true);
  });
  it("gives a background run that only had a file name a title", () => {
    const at = (id: string, title: string) =>
      fold(blank(), {
        seq: 1,
        time: "t",
        kind: "session_started",
        session: id,
        data: { id, title, dir: "/w", agent: "claude" },
      }).sessions[id].title;
    expect(at("h-1", "20261224-001145.prompt.md")).toBe("Background run");
    expect(at("h-1", "Review pull request 9")).toBe("Review pull request 9");
    expect(at("s-1", "README.md")).toBe("README.md");
  });
  it("names agents by what the daemon serves, else the raw name", () => {
    setNames([]);
    expect(agentName("pi")).toBe("pi");
    expect(agentName("acp:dsh")).toBe("dsh");
    setNames([
      { name: "pi", display: "Pi" },
      { name: "dsh", display: "dsh" },
      { name: "api:anthropic", display: "Anthropic API" },
      { name: "zed" },
    ]);
    expect(agentName("pi")).toBe("Pi");
    expect(agentName("api:anthropic/claude-sonnet-5-5")).toBe("Anthropic API");
    expect(agentName("zed")).toBe("zed");
    expect(agentName("")).toBe("smithy");
  });
  it("names agents and decision kinds", () => {
    setNames([
      { name: "claude", display: "Claude Code" },
      { name: "codex", display: "Codex" },
      { name: "opencode", display: "OpenCode" },
      { name: "api:anthropic", display: "Anthropic API" },
    ]);
    expect(agentName("claude")).toBe("Claude Code");
    expect(agentName("acp:codex")).toBe("Codex");
    expect(agentName("api:anthropic/claude-sonnet-5-5")).toBe("Anthropic API");
    expect(initials("claude")).toBe("CC");
    expect(initials("opencode")).toBe("OP");
    const d = {
      id: "guard:1",
      session: "",
      question: "Run git reset --hard?",
      options: ["run once", "deny"],
      asked: "",
    };
    expect(kindOf(d)).toBe("guard · blocked command");
    expect(primary(d)).toBe("deny");
    expect(primary({ ...d, options: ["merge", "later"] })).toBe("merge");
  });
  it("keeps decisions no session asked out of the session's transcript", () => {
    const own = { id: "perm:1", session: "s-1", question: "Edit a.go?", options: ["yes"], asked: "" };
    const guard = { id: "guard:1", session: "", question: "Run rm -rf dist?", options: ["deny"], asked: "" };
    const done = { ...guard, id: "guard:2", answer: "deny" };
    expect(strays([own, guard, done]).map((d) => d.id)).toEqual(["guard:1"]);
    expect(strays([own])).toEqual([]);
  });
  it("reads a tool's main argument", () => {
    expect(argLine({ name: "Bash", args: { command: "go test ./..." } })).toBe("go test ./...");
    expect(argLine({ name: "Read", args: '{"file_path":"a.go"}' })).toBe("a.go");
    expect(argLine({ name: "X" })).toBe("");
  });
  it("says how long ago", () => {
    const now = Date.parse("2026-11-25T12:00:00Z");
    expect(ago("2026-11-25T11:59:50Z", now)).toBe("now");
    expect(ago("2026-11-25T11:48:00Z", now)).toBe("12 min ago");
    expect(ago("2026-11-25T10:00:00Z", now)).toBe("2 h ago");
  });
});

describe("diff", () => {
  const patch = [
    "diff --git a/notify/webhook.go b/notify/webhook.go",
    "index 1..2 100644",
    "--- a/notify/webhook.go",
    "+++ b/notify/webhook.go",
    "@@ -40,3 +40,4 @@ func Send",
    " ctx := x",
    "-  return post()",
    "+  for i := 0; i < 3; i++ {",
    "+  }",
    "diff --git a/old.txt b/old.txt",
    "deleted file mode 100644",
    "--- a/old.txt",
    "+++ /dev/null",
    "@@ -1 +0,0 @@",
    "-gone",
  ].join("\n");
  it("splits files and counts lines with numbers", () => {
    const fs = parse(patch);
    expect(fs.map((f) => [f.path, f.add, f.del])).toEqual([
      ["notify/webhook.go", 2, 1],
      ["old.txt", 0, 1],
    ]);
    expect(fs[0].lines.map((l) => [l.t, l.n])).toEqual([
      ["hunk", undefined],
      ["ctx", 40],
      ["del", 41],
      ["add", 41],
      ["add", 42],
    ]);
    expect(totals(fs)).toEqual({ add: 2, del: 2 });
  });
  it("puts diff comments before the next message", () => {
    expect(withComments("go on", [{ path: "a.go", line: 4, text: "use ctx" }])).toBe(
      "Comments on the diff:\n- a.go:4: use ctx\n\ngo on",
    );
    expect(withComments("go on", [])).toBe("go on");
  });
});

import { shortPR, split } from "../components/ui";
describe("guard questions", () => {
  it("pull the command or host out as code", () => {
    expect(split("Run this command? git reset --hard origin/main")).toEqual({
      title: "Run a command that matches the guard?",
      code: "git reset --hard origin/main",
    });
    expect(split("Fetch from evil.example?")).toEqual({
      title: "Fetch from a host the guard blocks?",
      code: "evil.example",
    });
    expect(split("Merge #12?")).toEqual({ title: "Merge #12?", code: "" });
  });
  it("writes a pull request's address short", () => {
    expect(shortPR("Merge https://github.com/o/app/pull/4 (b/v1)?")).toBe("Merge app #4 (b/v1)?");
    expect(shortPR("See https://gitlab.com/g/sub/app/-/merge_requests/7")).toBe("See app #7");
    expect(shortPR("Read https://example.com/pull")).toBe("Read https://example.com/pull");
  });
});

import { prose } from "./store";
describe("prose", () => {
  it("drops stream-json lines a CLI log leaks and keeps the words", () => {
    expect(prose("all green\nGOAL MET: go test ok")).toBe("all green");
    expect(prose('{"type":"system"}\nDone: retry added.\n{"result":"x","n":1}\n{not json}')).toBe(
      "Done: retry added.\n{not json}",
    );
  });
});

import { blocks } from "../components/md";
describe("md blocks", () => {
  it("splits paragraphs, lists and fences", () => {
    expect(blocks("Done.\n\n- one\n- two\n1. a\n```\nx := 1\n```\nend").map((b) => [b.t, b.lines.length])).toEqual([
      ["p", 1],
      ["ul", 2],
      ["ol", 1],
      ["pre", 1],
      ["p", 1],
    ]);
  });
  it("marks a ```bash run fence as runnable, plain fences not", () => {
    const b = blocks("Try:\n```bash run\ngo test ./...\n```\n```bash\nls\n```\n```sh run\na\nb\n```");
    expect(b.filter((x) => x.t === "pre").map((x) => [x.run, x.lines.join("\n")])).toEqual([
      [true, "go test ./..."],
      [undefined, "ls"],
      [true, "a\nb"],
    ]);
  });
  it("keeps a !cmd run from session_shell once, in transcript order", () => {
    const sh = {
      id: "sh-1",
      cmd: "ls",
      dir: "/p",
      lines: [{ text: "a" }, { text: "b", err: true }],
      code: 2,
      took_ms: 40,
      cut: true,
    };
    const s = run(
      started(),
      ev("session_message", { role: "user", text: "hi" }),
      ev("session_shell", sh),
      ev("session_shell", sh),
    );
    const c = s.convo[Object.keys(s.convo)[0]];
    expect(c.map((i) => i.kind)).toEqual(["you", "shell"]);
    expect(c[1]).toMatchObject({ kind: "shell", x: { id: "sh-1", cmd: "ls", code: 2, cut: true, lines: sh.lines } });
  });
});

describe("v0.26 session events", () => {
  it("shows a CLI notice as its own note, not in the reply", () => {
    const s = run(
      started(),
      ev("session_message", { role: "user", text: "hi" }),
      ev("session_notice", { text: "warning: --mode auto is not available" }),
      ev("session_text", { text: "Hello." }),
    );
    const c = s.convo[Object.keys(s.convo)[0]];
    expect(c.map((i) => i.kind)).toEqual(["you", "note", "agent"]);
    expect(c[1]).toMatchObject({ kind: "note", text: "warning: --mode auto is not available" });
  });
  it("archives and brings back a session", () => {
    const s = run(started(), ev("session_archive", { archived: true }));
    expect(s.sessions["s-1"].archived).toBe(true);
    expect(fold(s, ev("session_archive", { archived: false })).sessions["s-1"].archived).toBe(false);
  });
  it("records the last message time as active", () => {
    const s = run(started(), ev("session_message", { role: "user", text: "hi" }, "s-1", "2026-11-25T11:00:00Z"));
    expect(s.sessions["s-1"].active).toBe("2026-11-25T11:00:00Z");
  });
  it("keeps the last session_changes", () => {
    const c = {
      session: "s-1",
      branch: "main",
      added: 3,
      removed: 1,
      files: 2,
      gh: true,
      pr: { number: 7, title: "x", url: "u", checks: "failing" },
    };
    expect(run(started(), ev("session_changes", c)).changes?.["s-1"]).toEqual(c);
  });
  it("takes context from the last turn, then a later estimate, and keeps the turn's cache", () => {
    let s = run(
      started(),
      ev("session_usage", { input_tokens: 10, cache_read_tokens: 80, cache_write_tokens: 10, context_tokens: 2000 }),
    );
    expect(s.ctx?.["s-1"]).toEqual({ used: 2000 });
    s = fold(s, ev("session_usage", { input_tokens: 500, cache_read_tokens: 100 }));
    expect(s.ctx?.["s-1"]).toEqual({ used: 600 });
    s = fold(s, ev("session_context", { used: 900, estimated: true, window: 200000 }));
    expect(s.ctx?.["s-1"]).toEqual({ used: 900, est: true });
    s = fold(s, ev("session_cache", { input_tokens: 20, cache_read_tokens: 80, cache_read_known: true }));
    expect(s.cache?.["s-1"]).toMatchObject({ cache_read_tokens: 80 });
    s = fold(s, ev("session_limits", { five_hour: { utilization: 0.04, resets_at: 9 } }));
    expect(s.limits?.["s-1"]?.five_hour?.utilization).toBe(0.04);
  });
});

describe("groupSessions", () => {
  it("puts working and waiting sessions under Running, the rest under Recent, order kept", () => {
    const ss = [
      { id: "a", status: "done" },
      { id: "b", status: "working" },
      { id: "c", status: "needs_you" },
      { id: "d", status: "failed" },
    ] as Sess[];
    const g = groupSessions(ss);
    expect(g.running.map((s) => s.id)).toEqual(["b", "c"]);
    expect(g.recent.map((s) => s.id)).toEqual(["a", "d"]);
  });
});

describe("projectGroups", () => {
  it("groups by project in first-seen order, running and waiting first inside each", () => {
    const ss = [
      { id: "a", status: "done", dir: "/r/web" },
      { id: "b", status: "working", dir: "/r/api/" },
      { id: "c", status: "needs_you", dir: "/r/web" },
      { id: "d", status: "failed", dir: "" },
    ] as Sess[];
    expect(projectGroups(ss).map((g) => [g.name, g.items.map((s) => s.id), g.live])).toEqual([
      ["web", ["c", "a"], 1],
      ["api", ["b"], 1],
      ["", ["d"], 0],
    ]);
  });
});

// backlog is a replay's worth of events for n sessions: every kind fold reads, interleaved so
// turns, tool runs, decisions and order moves cross sessions, with some events sent twice.
function backlog(n: number): Ev[] {
  let q = 0,
    r = 7;
  const rnd = (k: number) => ((r = (r * 1103515245 + 12345) & 0x7fffffff), r % k);
  const out: Ev[] = [];
  const e = (kind: string, session: string, data: unknown) =>
    out.push({ seq: ++q, time: "2026-11-25T10:00:" + String(q % 60).padStart(2, "0") + "Z", kind, session, data });
  for (let i = 0; i < n; i++) {
    const id = "s-" + i;
    e("session_started", id, { id, agent: "claude", dir: "/r/" + (i % 5), title: "t" + i, status: "working" });
    const o = "s-" + rnd(i + 1);
    e("session_message", o, { role: "user", text: "do " + i });
    e("session_text", o, { text: "on it " });
    e("session_tool", o, { name: "Read", args: { path: "/a" } });
    e("session_tool", o, { name: "Edit", args: { path: "/b" } });
    e("session_text", o, { text: "done" });
    e("session_message", o, { role: "assistant", text: rnd(3) ? "on it done" : "something else" });
    e("session_usage", o, { input_tokens: 10, output_tokens: 5, cost_usd: 0.01 });
    e("session_status", o, { status: ["working", "needs_you", "done", "failed"][rnd(4)], detail: "x" });
    if (rnd(4) === 0) e("decision_asked", o, { id: "d-" + i, question: "ok?", options: ["yes", "no"] });
    if (i > 2 && rnd(3) === 0) e("decision_answered", "", { id: "d-" + rnd(i), answer: "yes", by: "web" });
    if (rnd(5) === 0) e("session_shell", o, { id: "sh-" + rnd(4), cmd: "ls", lines: [{ text: "a" }], code: 0 });
    if (rnd(6) === 0) e("session_goal", o, { goal: "g", state: rnd(2) ? "met" : "" });
    if (rnd(6) === 0) e("session_diff", o, { stat: "1 file", patch: "+a" });
    if (rnd(6) === 0) e("session_changes", o, { added: 1, removed: 0, files: 1, gh: false });
    if (rnd(6) === 0) e("session_cache", o, { input_tokens: 1, cache_read_tokens: 2 });
    if (rnd(6) === 0) e("session_context", o, { used: 100, estimated: rnd(2) === 0 });
    if (rnd(6) === 0) e("session_links", o, { pr: "x" });
    if (rnd(6) === 0) e("session_model", o, { model: "opus", effort: "low" });
    if (rnd(6) === 0) e("session_archive", o, { archived: true });
    if (rnd(6) === 0) e("session_notice", o, { text: "compacted" });
    if (rnd(8) === 0) e("workflow_note", "", { workflow: "w", title: "n" + i, text: "why" });
    e("log", "", { line: "daemon: " + i });
    if (rnd(10) === 0) out.push(out[rnd(out.length)]);
  }
  return out;
}

const freeze = <T>(x: T): T => {
  if (x && typeof x === "object" && !Object.isFrozen(x)) {
    Object.freeze(x);
    Object.values(x).forEach(freeze);
  }
  return x;
};

describe("foldAll", () => {
  it("replays a backlog in one batch to the same store as event by event", () => {
    const evs = backlog(300);
    expect(foldAll(blank(), evs)).toEqual(evs.reduce(fold, blank()));
  });
  it("continues a store in batches without changing the store it was given", () => {
    const evs = backlog(200),
      half = Math.floor(evs.length / 2);
    const start = () => seed(blank(), [{ id: "d-3", question: "seeded?" }]);
    const one = freeze(foldAll(start(), evs.slice(0, half)));
    expect(foldAll(one, evs.slice(half - 5))).toEqual(evs.reduce(fold, start()));
    expect(foldAll(one, evs.slice(0, 3))).toBe(one);
  });
  it("replays 10k sessions copying each entry about once, not once per event", () => {
    for (const n of [1000, 10000]) {
      const evs = backlog(n);
      copied.n = 0;
      foldAll(blank(), evs);
      expect(copied.n).toBeLessThan(evs.length);
    }
    const perEvent = (evs: Ev[]) => {
      copied.n = 0;
      evs.reduce(fold, blank());
      return copied.n;
    };
    expect(perEvent(backlog(200))).toBeGreaterThan(200 * 100);
  });
});
