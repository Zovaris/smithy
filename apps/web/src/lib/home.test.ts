import { expect, it } from "vitest";
import { lastSaid, RECENT_ROWS, recentSessions } from "./home";
import { blank, type Sess, type Store } from "./store";

const at = (min: number) => new Date(Date.UTC(2026, 11, 7, 12, 60 - min)).toISOString();
const sess = (id: string, min: number, o: Partial<Sess> = {}) => ({ id, updated: at(min), ...o }) as Sess;

it("lists the sessions last touched first, a few of them, without archived ones", () => {
  const l = [sess("a", 40), sess("b", 4), sess("c", 1, { archived: true }), sess("d", 50, { active: at(2) })];
  expect(recentSessions(l).map((s) => s.id)).toEqual(["d", "b", "a"]);
  expect(l[0].id).toBe("a");
  expect(recentSessions([1, 2, 3, 4, 5, 6].map((n) => sess(String(n), n)))).toHaveLength(RECENT_ROWS);
  expect(recentSessions([])).toEqual([]);
});

it("gives a bot one row, its newest talk, and leaves background runs out", () => {
  const l = [sess("a", 9, { bot: "smithy" }), sess("b", 2, { bot: "smithy" }), sess("c", 5), sess("h-1", 1)];
  expect(recentSessions(l).map((s) => s.id)).toEqual(["b", "c"]);
});

it("says the last thing said as one plain line", () => {
  const st = (text: string) =>
    ({ ...blank(), convo: { a: [{ kind: "agent", at: "", parts: [{ kind: "text", text }] }] } }) as Store;
  expect(lastSaid(st("Look:\n\n- **Merged** `main` in [#9](https://x)"), sess("a", 1))).toBe("Merged main in #9");
  expect(lastSaid(st("- #41 waits"), sess("a", 1))).toBe("#41 waits");
  expect(lastSaid(st("NO_REPLY"), sess("a", 1))).toBe("Nothing to tell.");
  expect(lastSaid(blank(), sess("a", 1))).toBe("");
  const usage = { status: "failed", detail: "smithy agent: unknown option --resume usage: smithy agent" } as const;
  expect(lastSaid(blank(), sess("a", 1, usage))).toBe("The agent could not start");
  expect(lastSaid(blank(), sess("a", 1, { ...usage, detail: "smithy agent: No credit" }))).toBe("No credit");
});
