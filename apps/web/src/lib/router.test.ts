import { describe, expect, it, vi } from "vitest";
import { AUTOMATIONS_PATH, canonical, tabIn, tabPath } from "./canonical";
import { animates, AUTOMATIONS, GROUPS, MORE, href, NAV, path, PAGES, route, transition, viewOf } from "./router";

describe("route", () => {
  it("maps a hash to a view", () => {
    expect(route("#/s/s-ab12")).toEqual({ name: "session", id: "s-ab12" });
    expect(route("#/board")).toEqual({ name: "board" });
    expect(route("#/setup")).toEqual({ name: "setup" });
    expect(route("#/memory")).toEqual({ name: "memory" });
    expect(route("#/plans/smithy/v029/02-tui.md")).toEqual({ name: "plans" });
    expect(route("#/new")).toEqual({ name: "new" });
  });
  it("keeps old session links working", () => {
    expect(route("#/sessions?s=s-1")).toEqual({ name: "session", id: "s-1" });
    expect(route("#/sessions")).toEqual({ name: "sessions" });
  });
  it("defaults to a new session for empty or unknown hashes", () => {
    expect(route("")).toEqual({ name: "new" });
    expect(route("#/nope")).toEqual({ name: "new" });
  });
  it("round-trips through href", () => {
    for (const v of [{ name: "session", id: "s-1/x" } as const, { name: "usage" } as const])
      expect(route(href(v))).toEqual(v);
  });
  it("opens Settings from #/settings and its sections", () => {
    expect(route("#/settings")).toEqual({ name: "setup" });
    expect(route("#/settings/servers")).toEqual({ name: "setup" });
    expect(route("#/setup/roles")).toEqual({ name: "setup" });
  });
  it("opens Usage from the old #/agents links", () => {
    expect(route("#/agents")).toEqual({ name: "usage" });
    expect(route("#/usage")).toEqual({ name: "usage" });
  });
  it("opens the Sessions list at #/sessions; a session stays at #/s/<id>", () => {
    expect(route(href({ name: "sessions" }))).toEqual({ name: "sessions" });
    expect(PAGES.find((p) => p.id === "sessions")?.label).toBe("Sessions");
  });
  it("labels every routed page", () => {
    expect(PAGES.find((p) => p.id === "usage")?.label).toBe("Usage");
    expect(PAGES.find((p) => p.id === "setup")?.label).toBe("Settings");
  });
});

describe("navigation", () => {
  it("groups the pages the way the TUI does: Work, Watch, Automate, Configure", () => {
    expect(GROUPS.map((g) => [g.label, g.items.map((i) => i.label)])).toEqual([
      ["Work", ["Sessions", "Decisions", "Board", "Plans"]],
      ["Watch", ["Stats", "Usage", "Bench"]],
      ["Automate", ["Bots", "Automations", "Memory"]],
      ["Configure", ["Settings"]],
    ]);
  });
  it("numbers the items Alt+Shift+1 to 9, then 0, in that order, and Bots -", () => {
    expect(NAV.map((n) => n.key)).toEqual(["1", "2", "3", "4", "5", "6", "7", "-", "8", "9", "0"]);
    expect(NAV[0].view).toEqual({ name: "sessions" });
  });
  it("keeps only Decisions, Sessions and Stats as sidebar rows; every other page is under More with its key", () => {
    expect(MORE.map((i) => i.label)).toEqual(["Board", "Plans", "Usage", "Bench", "Bots", "Automations", "Memory"]);
    expect(MORE.map((i) => i.key)).toEqual(["3", "4", "6", "7", "-", "8", "9"]);
  });
  it("points Automations at one constant", () => {
    expect(NAV.find((n) => n.id === "automations")?.view).toEqual({ name: AUTOMATIONS });
    expect(AUTOMATIONS).toBe("automations");
  });
});

describe("automations", () => {
  it("is one page with a Workflows and a Cron tab", () => {
    expect(AUTOMATIONS_PATH).toBe("/automations");
    expect(route("#/automations")).toEqual({ name: "automations" });
    expect(route("#/automations/cron")).toEqual({ name: "automations" });
    expect(tabIn("/automations")).toBe("workflows");
    expect(tabIn("/automations/cron")).toBe("cron");
    expect(tabIn("/automations/nope")).toBe("workflows");
    expect(tabPath("cron")).toBe("/automations/cron");
    expect(path({ name: "automations" })).toBe(AUTOMATIONS_PATH);
    expect(PAGES.filter((p) => ["workflows", "cron", "automations"].includes(p.id)).map((p) => p.label)).toEqual([
      "Automations",
    ]);
  });
  it("sends the old pages to their tab", () => {
    expect(route("#/workflows")).toEqual({ name: "automations" });
    expect(route("#/cron")).toEqual({ name: "automations" });
    expect(tabIn("/cron")).toBe("cron");
    expect(tabIn("#/workflows")).toBe("workflows");
    expect(canonical("/cron")).toBe("/automations/cron");
    expect(canonical("/workflows")).toBe("/automations/workflows");
    expect(canonical("/automations")).toBe("/automations/workflows");
    expect(canonical("/automations/cron")).toBeUndefined();
    expect(canonical("/board")).toBeUndefined();
    expect(route("#/schedules")).toEqual({ name: "automations" });
    expect(tabIn("#/schedules")).toBe("cron");
    expect(canonical("/schedules")).toBe("/automations/cron");
  });
  it("never sends an old page to New session", () => {
    const old: Record<string, string> = {
      agents: "usage",
      settings: "setup",
      workflows: "automations",
      cron: "automations",
      schedules: "automations",
    };
    for (const [from, to] of Object.entries(old)) expect(route("#/" + from), from).toEqual({ name: to });
    expect(route("#/sessions?s=abc")).toEqual({ name: "session", id: "abc" });
  });
});

describe("transition", () => {
  const motion = (reduce: boolean) => vi.stubGlobal("matchMedia", () => ({ matches: reduce }));
  it("runs the navigation inside a view transition", async () => {
    motion(false);
    let ran = 0;
    const doc = { startViewTransition: vi.fn((cb: () => Promise<void>) => cb()) };
    transition(() => ran++, doc as never);
    expect(doc.startViewTransition).toHaveBeenCalledOnce();
    expect(ran).toBe(1);
  });
  it("navigates without a transition when unsupported or motion is reduced", () => {
    let ran = 0;
    motion(false);
    transition(() => ran++, {} as never);
    motion(true);
    const doc = { startViewTransition: vi.fn() };
    transition(() => ran++, doc as never);
    expect(ran).toBe(2);
    expect(doc.startViewTransition).not.toHaveBeenCalled();
  });
  it("routes wouter paths like hashes", () => {
    expect(route("/s/a%2Fb")).toEqual({ name: "session", id: "a/b" });
    expect(route("/sessions?s=s-1")).toEqual({ name: "session", id: "s-1" });
    expect(path({ name: "board" })).toBe("/board");
  });
});

describe("animates", () => {
  it("animates page to page only, never a session switch", () => {
    expect(animates({ name: "board" }, { name: "bench" })).toBe(true);
    expect(animates({ name: "new" }, { name: "setup" })).toBe(true);
    expect(animates({ name: "session", id: "a" }, { name: "session", id: "b" })).toBe(false);
    expect(animates({ name: "new" }, { name: "session", id: "a" })).toBe(false);
    expect(animates({ name: "session", id: "a" }, { name: "board" })).toBe(false);
    expect(animates({ name: "board" }, { name: "board" })).toBe(false);
  });
});

describe("viewOf", () => {
  it("returns the same view object while the location stays the same", () => {
    const a = viewOf("/board");
    expect(viewOf("/board")).toBe(a);
    expect(viewOf("/bench")).not.toBe(a);
    expect(viewOf("/bench")).toEqual({ name: "bench" });
  });
});
