import { describe, expect, it } from "vitest";
import {
  blocked,
  bytes,
  missing,
  olderServer,
  cleanAsk,
  freed,
  mergedOf,
  sortRepos,
  type StoragePart,
  type StorageRepo,
  type StorageWorktree,
} from "./storage";

const wt = (path: string, o: Partial<StorageWorktree> = {}): StorageWorktree => ({
  path,
  branch: path,
  kind: "smithy",
  bytes: 1000,
  ...o,
});
const repo = (r: string, ws: StorageWorktree[]): StorageRepo => ({ repo: r, name: r.split("/").pop()!, worktrees: ws });

describe("storage", () => {
  it("writes sizes the way the TUI and the CLI do", () => {
    expect([bytes(512), bytes(1536), bytes(2 * (1 << 20)), bytes(3.1 * (1 << 30))]).toEqual([
      "512B",
      "1.5KB",
      "2.0MB",
      "3.1GB",
    ]);
  });
  it("reports the space a delete freed, and what it kept", () => {
    expect(freed({ action: "logs", freed: 2048, removed: 2 }, "logs")).toBe("Freed 2.0KB: logs");
    expect(
      freed({ action: "merged", freed: 0, removed: 0, kept: ["wip: uncommitted changes"] }, "merged worktrees"),
    ).toBe("Nothing to free: merged worktrees · kept wip: uncommitted changes");
  });
  it("asks one question per clean, none when nothing is old enough", () => {
    const p = (clean: string, o: Partial<StoragePart> = {}): StoragePart => ({
      key: clean,
      label: clean,
      bytes: 4096,
      clean,
      ...o,
    });
    expect(cleanAsk(p("sessions"), 3, 30)).toBe("Delete 3 archived sessions older than 30 days?");
    expect(cleanAsk(p("sessions"), 1, 7)).toBe("Delete 1 archived session older than 7 days?");
    expect(cleanAsk(p("sessions"), 0, 30)).toBe("");
    expect(cleanAsk(p("logs", { count: 2 }), 0, 30)).toBe("Empty 2 log files (4.0KB)?");
    expect(cleanAsk(p("caches"), 0, 30)).toBe("Clear the caches (4.0KB)?");
  });
  it("deletes all merged only where it is safe: clean, unlocked, idle", () => {
    const r = repo("/w/a", [
      wt("ok", { merged: true }),
      wt("dirty", { merged: true, dirty: true }),
      wt("locked", { merged: true, locked: true }),
      wt("busy", { merged: true, busy: true }),
      wt("here", { merged: true, here: true }),
      wt("open"),
    ]);
    expect(mergedOf(r).map((w) => w.path)).toEqual(["ok"]);
    expect([
      blocked(wt("a", { here: true })),
      blocked(wt("b", { busy: true })),
      blocked(wt("c", { locked: true })),
      blocked(wt("d", { dirty: true })),
    ]).toEqual(["smithy runs here", "a session works here", "locked", ""]);
  });
  it("puts the current project's repo first, then the largest", () => {
    const rs = [repo("/w/small", [wt("x")]), repo("/w/big", [wt("y", { bytes: 9e9 })]), repo("/w/cur", [])];
    expect(sortRepos(rs, "/w/cur/sub").map((r) => r.name)).toEqual(["cur", "big", "small"]);
    expect(sortRepos(rs, "").map((r) => r.name)).toEqual(["big", "small", "cur"]);
  });
});

describe("older server", () => {
  it("says the server is older, with its version when known", () => {
    expect(olderServer("0.30.0-rc.1")).toBe(
      "This server's smithy (v0.30.0-rc.1) is older than this app and doesn't report storage. Update it to see this page.",
    );
    expect(olderServer("")).toBe(
      "This server's smithy is older than this app and doesn't report storage. Update it to see this page.",
    );
  });
});

describe("missing route", () => {
  it("is a bare 404 only", () => {
    expect(missing(new Error("HTTP 404"))).toBe(true);
    expect(missing(new Error("HTTP 500"))).toBe(false);
    expect(missing(new Error("worktree not found"))).toBe(false);
    expect(missing(null)).toBe(false);
  });
});
