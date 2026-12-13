import { describe, expect, it } from "vitest";
import { blank, fold, type Store } from "./store";
import { dur, run, secs } from "./timeline";

let seq = 0;
const ev = (kind: string, data: unknown, session: string, time: string) => ({ seq: ++seq, time, kind, session, data });

function store(): Store {
  return [
    ev(
      "session_started",
      { id: "a", agent: "claude", dir: "/r", title: "fix", status: "working", created: "2026-11-26T10:00:00Z" },
      "a",
      "2026-11-26T10:00:00Z",
    ),
    ev(
      "session_tool",
      { id: "t1", name: "Read", args: { path: "main.go" }, took: "2.0s" },
      "a",
      "2026-11-26T10:00:05Z",
    ),
    ev(
      "session_tool",
      { id: "t2", name: "Bash", args: { command: "go test" }, took: "1.5s", is_error: true },
      "a",
      "2026-11-26T10:00:10Z",
    ),
    ev(
      "session_started",
      {
        id: "b",
        agent: "claude",
        dir: "/r",
        title: "look around",
        status: "working",
        parent: "a",
        created: "2026-11-26T10:00:06Z",
      },
      "b",
      "2026-11-26T10:00:06Z",
    ),
    ev("session_tool", { id: "t3", name: "Grep", args: { pattern: "x" } }, "b", "2026-11-26T10:00:07Z"),
    ev("session_status", { status: "done" }, "b", "2026-11-26T10:00:08Z"),
    ev("session_status", { status: "done" }, "a", "2026-11-26T10:00:12Z"),
  ].reduce(fold, blank());
}

describe("run timeline", () => {
  it("places each call from its finish time and duration, sub-sessions nested, in start order", () => {
    const st = store();
    const r = run(st, st.sessions.a);
    expect(r.steps.map((s) => s.name)).toEqual(["Read", "subagent", "Bash"]);
    const [read, sub, bash] = r.steps;
    expect(read.end - read.start).toBe(2000);
    expect(read.arg).toBe("main.go");
    expect(bash.status).toBe("err");
    expect(sub.arg).toBe("look around");
    expect(sub.sub?.map((s) => s.name)).toEqual(["Grep"]);
    expect(sub.sub?.[0].start).toBe(sub.sub?.[0].end);
    expect(r.count).toBe(4);
    expect(r.end).toBeGreaterThanOrEqual(bash.end);
  });
  it("reads a runner's took and says a span", () => {
    expect(secs("1.2s")).toBe(1200);
    expect(secs("850ms")).toBe(850);
    expect(secs("2m3s")).toBe(123_000);
    expect(secs(undefined)).toBe(0);
    expect(dur(850)).toBe("850ms");
    expect(dur(4200)).toBe("4.2s");
    expect(dur(185_000)).toBe("3m 05s");
    expect(dur(4_320_000)).toBe("1h 12m");
  });
});
