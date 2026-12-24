import { expect, it } from "vitest";
import { RECENT_ROWS, recentSessions } from "./home";
import type { Sess } from "./store";

const at = (min: number) => new Date(Date.UTC(2026, 11, 7, 12, 60 - min)).toISOString();
const sess = (id: string, min: number, o: Partial<Sess> = {}) => ({ id, updated: at(min), ...o }) as Sess;

it("lists the sessions last touched first, a few of them, without archived ones", () => {
  const l = [sess("a", 40), sess("b", 4), sess("c", 1, { archived: true }), sess("d", 50, { active: at(2) })];
  expect(recentSessions(l).map((s) => s.id)).toEqual(["d", "b", "a"]);
  expect(l[0].id).toBe("a");
  expect(recentSessions([1, 2, 3, 4, 5, 6].map((n) => sess(String(n), n)))).toHaveLength(RECENT_ROWS);
  expect(recentSessions([])).toEqual([]);
});
