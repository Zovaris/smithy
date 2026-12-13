import { describe, expect, it } from "vitest";
import tui from "../../../../cli/internal/surface/tui/chat/handoff_test.go?raw";
import { args, done } from "./handoff";

describe("/handoff", () => {
  it("reads the argument as the TUI does", () => {
    const cases = [...tui.matchAll(/^\t\t"([^"]*)": +\{"([^"]*)", "([^"]*)"\},$/gm)];
    expect(cases.length).toBeGreaterThan(4);
    for (const [, input, to, path] of cases) expect([input, args(input)]).toEqual([input, { to, path }]);
  });
  it("names the file, and the session it continued in", () => {
    expect(done({ session: "s-1", path: "/w/.smithy/handoffs/a.md" })).toBe(
      "handoff written: /w/.smithy/handoffs/a.md",
    );
    expect(done({ session: "s-1", path: "/w/h.md", agent: "claude", model: "haiku", migrated: "s-2" })).toBe(
      "continued in session s-2 on claude haiku from /w/h.md",
    );
  });
});
