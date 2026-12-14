import { afterEach, describe, expect, it, vi } from "vitest";
import { ago, loadCommit, loadLog, refKind, refOptions } from "./commits";

describe("commits", () => {
  afterEach(() => vi.unstubAllGlobals());
  it("asks the daemon for a page of the log with the query", async () => {
    const f = vi.fn(
      async () => new Response(JSON.stringify({ commits: [], skip: 100, more: false, ref: "v1" }), { status: 200 }),
    );
    vi.stubGlobal("fetch", f);
    await loadLog("s 1", { ref: "v1", path: "web/src", text: "fix" }, 100);
    await loadCommit("s 1", "abc1234");
    const urls = f.mock.calls.map((c) => String((c as unknown[])[0]));
    expect(urls[0]).toContain("/v1/sessions/s%201/commits?ref=v1&path=web%2Fsrc&q=fix&skip=100&limit=100");
    expect(urls[1]).toContain("/v1/sessions/s%201/commit?sha=abc1234");
  });
  it("says ages in one unit like the TUI", () => {
    const now = Date.parse("2026-12-03T12:00:00Z");
    expect(ago("2026-12-03T11:59:30Z", now)).toBe("just now");
    expect(ago("2026-12-03T11:15:00Z", now)).toBe("45m ago");
    expect(ago("2026-12-02T10:00:00Z", now)).toBe("26h ago");
    expect(ago("2026-11-20T12:00:00Z", now)).toBe("13d ago");
  });
  it("tones refs and lists every ref to pick", () => {
    expect(["HEAD -> main", "tag: v1", "origin/main", "feat"].map(refKind)).toEqual([
      "head",
      "tag",
      "remote",
      "branch",
    ]);
    expect(
      refOptions({ head: "feat", local: ["feat"], remote: ["origin/main"], tags: ["v1"] }).map((o) => o.v),
    ).toEqual(["", "feat", "origin/main", "v1"]);
    expect(refOptions(null)).toEqual([{ v: "", l: "HEAD" }]);
  });
});
