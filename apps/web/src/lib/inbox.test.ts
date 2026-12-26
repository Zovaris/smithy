import { describe, expect, it } from "vitest";
import { fresh, link, rows, target, unreadBy, watching, type Notice } from "./inbox";

const now = Date.parse("2026-12-04T12:00:00Z");
const n = (o: Partial<Notice>): Notice => ({
  id: 1,
  time: "2026-12-04T11:58:00Z",
  kind: "decision",
  title: "Decision needed",
  ...o,
});

describe("inbox", () => {
  it("lists notices with tone, unread and an answer", () => {
    const r = rows(
      [n({ id: 2, kind: "ci_red", title: "CI red · x" }), n({ id: 1, read: true, answered: "pg (by ana)" })],
      now,
    );
    expect(r[0]).toMatchObject({ id: "2", tone: "danger", unread: true, title: "CI red · x" });
    expect(r[1]).toMatchObject({ unread: false, description: "Answered: pg (by ana)" });
    expect(String(r[0].time)).not.toContain("·");
  });
  it("names each row's server once any notice comes from a saved server", () => {
    const r = rows([n({ id: 2, server: "box" }), n({ id: 1 })], now);
    expect(String(r[0].time)).toMatch(/^box · /);
    expect(String(r[1].time)).toMatch(/^this machine · /);
  });
  it("opens the session, else the decisions page, on the notice's server", () => {
    expect(target(n({ session: "s1" }), (id) => id === "s1")).toEqual({ server: "", hash: "#/s/s1" });
    expect(target(n({ session: "gone", decision: "ask:k" }), () => false)).toEqual({ server: "", hash: "#/decisions" });
    expect(target(n({ server: "box", session: "s9", decision: "ask:k" }), () => false)).toEqual({
      server: "box",
      hash: "#/s/s9",
    });
    expect(target(n({ kind: "ci_red", decision: undefined }), () => false)).toBeNull();
  });
  it("opens a new issue's link, and only an https one", () => {
    expect(link(n({ kind: "pr_ready", url: "https://linear.app/acme/issue/TK-1" }))).toBe(
      "https://linear.app/acme/issue/TK-1",
    );
    expect(link(n({ url: "javascript:alert(1)" }))).toBe("");
    expect(link(n({}))).toBe("");
  });
  it("toasts only unread notices newer than the last one shown, never on first load", () => {
    const ns = [n({ id: 3 }), n({ id: 2, read: true }), n({ id: 1 })];
    expect(fresh(ns, -1)).toEqual([]);
    expect(fresh(ns, 1).map((x) => x.id)).toEqual([3]);
  });
});

describe("watching", () => {
  const n = { id: 1, time: "", kind: "session_done", title: "done", session: "a b" };
  it("is the open session in a focused window only", () => {
    expect(watching(n, "#/s/a%20b", true)).toBe(true);
    expect(watching(n, "#/s/a%20b", false)).toBe(false);
    expect(watching(n, "#/s/other", true)).toBe(false);
    expect(watching({ ...n, server: "box" }, "#/s/a%20b", true)).toBe(false);
  });
});

describe("unreadBy", () => {
  it("counts by session, not what was read nor what another server said", () => {
    const n = (o: Partial<Notice>) =>
      ({ id: 1, time: "", kind: "session_done", title: "", session: "a", ...o }) as Notice;
    expect(
      unreadBy([
        n({}),
        n({}),
        n({ read: true }),
        n({ server: "box" }),
        n({ kind: "decision" }),
        n({ session: undefined }),
      ]),
    ).toEqual({
      a: 2,
    });
  });
});
