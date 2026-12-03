import { describe, expect, it } from "vitest";
import { facets, pageOf, PAGE_SIZE, query, type Filter } from "./sesslist";
import type { Sess } from "./store";

const s = (i: number, o: Partial<Sess> = {}): Sess => ({
  id: "s" + i, agent: i % 2 ? "codex" : "claude", dir: "/w/" + (i % 3 ? "api" : "web"), title: "task " + i,
  status: i % 4 ? "done" : "working", created: "", updated: new Date(Date.UTC(2026, 0, 1, 0, i)).toISOString(), ...o,
});
const all = Array.from({ length: 2500 }, (_, i) => s(i));
const none: Filter = { q: "", status: "", agent: "", project: "" };

describe("sessions list", () => {
  it("filters by status, agent, project and text together", () => {
    const got = query(all, { q: "task 1", status: "working", agent: "claude", project: "web" });
    expect(got.length).toBeGreaterThan(0);
    for (const x of got) expect([x.status, x.agent, x.dir, x.title.startsWith("task 1")]).toEqual(["working", "claude", "/w/web", true]);
  });
  it("lists the newest first and keeps archived sessions out unless asked", () => {
    const list = [...all.slice(0, 3), s(9, { archived: true })];
    expect(query(list, none).map((x) => x.id)).toEqual(["s2", "s1", "s0"]);
    expect(query(list, { ...none, status: "archived" }).map((x) => x.id)).toEqual(["s9"]);
  });
  it("pages thousands of sessions and clamps the page", () => {
    const p = pageOf(query(all, none), 99);
    expect(p.pages).toBe(Math.ceil(2500 / PAGE_SIZE));
    expect(p.page).toBe(p.pages - 1);
    expect(p.rows.length).toBe(2500 - (p.pages - 1) * PAGE_SIZE);
    expect(pageOf([], 3)).toEqual({ rows: [], page: 0, pages: 1, from: 0, to: 0, total: 0 });
  });
  it("offers the agents and projects that have sessions", () => {
    expect(facets(all)).toEqual({ agents: ["claude", "codex"], projects: ["api", "web"] });
  });
});
