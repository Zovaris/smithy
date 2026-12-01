import { describe, expect, it } from "vitest";
import { recent } from "./recent";
import type { Sess } from "./store";

const s = (id: string, dir: string, active: string, extra: Partial<Sess> = {}): Sess =>
  ({ id, agent: "claude", dir, title: id, status: "done", created: "2026-11-01T00:00:00Z", updated: "2026-11-01T00:00:00Z", active, ...extra });

describe("recent", () => {
  it("lists this project's sessions by last activity, then other projects' up to five", () => {
    const l = [
      s("a", "/p", "2026-11-20T10:00:00Z"),
      s("b", "/q", "2026-11-25T10:00:00Z"),
      s("c", "/p", "2026-11-24T10:00:00Z"),
      s("d", "/q", "2026-11-21T10:00:00Z"),
      s("e", "/r", "2026-11-22T10:00:00Z"),
      s("f", "/r", "2026-11-23T10:00:00Z"),
      s("g", "/p", "2026-11-26T10:00:00Z", { archived: true }),
    ];
    expect(recent(l, "/p").map((x) => x.id)).toEqual(["c", "a", "b", "f", "e"]);
  });
  it("falls back to the start time when a session has no activity yet", () => {
    const l = [s("a", "/p", ""), s("b", "/p", "2026-10-01T00:00:00Z")];
    l[0].created = "2026-11-01T00:00:00Z";
    expect(recent(l, "/p").map((x) => x.id)).toEqual(["a", "b"]);
  });
});
