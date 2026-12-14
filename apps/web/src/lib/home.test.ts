import { describe, expect, it } from "vitest";
import { needsYou, recentSessions } from "./home";
import type { Dec, Sess } from "./store";

const now = Date.parse("2026-12-07T12:00:00Z");
const at = (min: number) => new Date(now - min * 60000).toISOString();
const sess = (id: string, min: number, o: Partial<Sess> = {}): Sess => ({
  id,
  agent: "claude",
  dir: "/w/storefront-api",
  title: "T " + id,
  status: "working",
  created: at(min),
  updated: at(min),
  ...o,
});
const dec = (id: string, session: string, min: number, o: Partial<Dec> = {}): Dec => ({
  id,
  session,
  question: "Q " + id,
  options: ["yes", "no"],
  asked: at(min),
  ...o,
});

describe("needsYou", () => {
  const sessions = { a: sess("a", 30), b: sess("b", 20, { dir: "C:\\w\\mobile-app" }) };
  it("lists the open decisions newest first, with session, project and age", () => {
    const rows = needsYou([dec("1", "a", 9), dec("2", "b", 2), dec("3", "a", 5, { answer: "yes" })], sessions, now);
    expect(rows.map((r) => r.id)).toEqual(["2", "1"]);
    expect(rows[0]).toEqual({ id: "2", question: "Q 2", where: "T b · mobile-app · b", age: "2m", href: "#/s/b" });
  });
  it("sends a decision without a known session to the Decisions page", () => {
    expect(needsYou([dec("1", "gone", 1)], sessions, now)[0]).toMatchObject({ where: "gone", href: "#/decisions" });
  });
  it("keeps a few", () => {
    expect(
      needsYou(
        [1, 2, 3, 4, 5].map((n) => dec(String(n), "a", n)),
        sessions,
        now,
      ).map((r) => r.id),
    ).toEqual(["1", "2", "3"]);
  });
});

describe("recentSessions", () => {
  it("lists the sessions last touched first, without archived ones", () => {
    const rows = recentSessions(
      [
        sess("a", 240, { status: "done" }),
        sess("b", 4),
        sess("c", 1, { archived: true }),
        sess("d", 21, { dir: "/w/infra-terraform" }),
      ],
      now,
    );
    expect(rows.map((r) => r.id)).toEqual(["b", "d", "a"]);
    expect(rows[1]).toEqual({
      id: "d",
      title: "T d",
      status: "working",
      project: "infra-terraform",
      age: "21m",
      href: "#/s/d",
    });
  });
  it("keeps a few and is empty with none", () => {
    expect(
      recentSessions(
        [1, 2, 3, 4].map((n) => sess(String(n), n)),
        now,
      ),
    ).toHaveLength(3);
    expect(recentSessions([], now)).toEqual([]);
  });
});
