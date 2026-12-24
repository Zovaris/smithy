import { describe, expect, it } from "vitest";
import { agentName, barKeys, usageAgents, short, windowName, type AgentLimits, type LimitWindow } from "./shellbar";

describe("usage in the status bar", () => {
  const now = 1_000_000;
  const win = (id: string, utilization: number, resets_at?: number): LimitWindow => ({ id, utilization, resets_at });
  const list: AgentLimits[] = [
    { agent: "opencode", windows: [], turns: 9 },
    {
      agent: "codex",
      source: "cli",
      windows: [win("five_hour", 0.02, now + 60), win("seven_day", 0.5, now + 600), win("month", 0.25)],
      turns: 4,
    },
    {
      agent: "claude",
      source: "session",
      windows: [win("five_hour", 0.9, now - 1), win("seven_day", 0.3, now + 5)],
      turns: 2,
    },
  ];
  it("lists every agent with its windows in percent, leaving out those past their reset", () => {
    const as = usageAgents(list, undefined, now);
    expect(as.map((a) => a.agent)).toEqual(["opencode", "codex", "claude"]);
    expect(as[2].windows).toEqual([win("seven_day", 30, now + 5)]);
  });
  it("falls back to claude's own session reports when the daemon gives no list", () => {
    const as = usageAgents(undefined, { s1: { five_hour: { utilization: 0.4, resets_at: now + 9 } } }, now);
    expect(as).toEqual([
      {
        agent: "claude",
        source: "session",
        turns: 0,
        limited_until: undefined,
        windows: [{ id: "five_hour", minutes: 300, utilization: 40, resets_at: now + 9 }],
      },
    ]);
    expect(usageAgents(undefined, undefined, now)).toEqual([]);
  });
  it("keeps a limit an account hit only until it lifts", () => {
    expect(
      usageAgents([{ agent: "pi", windows: [], turns: 1, limited_until: now + 9 }], undefined, now)[0].limited_until,
    ).toBe(now + 9);
    expect(
      usageAgents([{ agent: "pi", windows: [], turns: 1, limited_until: now - 9 }], undefined, now)[0].limited_until,
    ).toBeUndefined();
  });
});

describe("agentName", () => {
  it("is the agent without its kind", () => {
    expect(agentName("api:openkodo")).toBe("openkodo");
    expect(agentName("acp:claude")).toBe("claude");
    expect(agentName("codex")).toBe("codex");
  });
});

describe("windowName", () => {
  it("names the 5-hour, weekly and monthly windows, and any other by its length", () => {
    expect(windowName({ id: "five_hour", utilization: 0 })).toEqual(["5h", "5-hour limit"]);
    expect(windowName({ id: "seven_day", utilization: 0 })).toEqual(["week", "Weekly limit"]);
    expect(windowName({ id: "month", utilization: 0 })).toEqual(["month", "Monthly limit"]);
    expect(windowName({ id: "1440m", minutes: 1440, utilization: 0 })).toEqual(["1d", "1-day limit"]);
    expect(windowName({ id: "180m", minutes: 180, utilization: 0 })).toEqual(["3h", "3-hour limit"]);
    expect(windowName({ id: "45m", minutes: 45, utilization: 0 })).toEqual(["45m", "45-minute limit"]);
  });
  it("keeps a usage script's own name for a window it does not know, short names for the ones it does", () => {
    expect(windowName({ id: "five_hour", label: "Session (5h)", utilization: 0 })).toEqual(["5h", "Session (5h)"]);
    expect(windowName({ id: "month", label: "Monthly credits", utilization: 0 })).toEqual(["month", "Monthly credits"]);
    expect(windowName({ id: "requests", label: "Requests", utilization: 0 })).toEqual(["Requests", "Requests"]);
    expect(windowName({ id: "requests", utilization: 0 })).toEqual(["requests", "requests"]);
  });
});

describe("barKeys", () => {
  it("names the keys of the view, the palette always last", () => {
    for (const v of ["session", "new", "sessions", "stats", "setup"]) {
      const ks = barKeys(v, true);
      expect(ks[ks.length - 1]).toEqual(["⌘K", "commands"]);
      expect(barKeys(v, false).pop()).toEqual(["Ctrl+K", "commands"]);
      expect(ks.length).toBeGreaterThan(1);
      expect(ks.length).toBeLessThanOrEqual(5);
    }
    expect(barKeys("session", false).map((k) => k[0])).toEqual(["↵", "/", "Alt+]", "Alt+[", "Ctrl+K"]);
    expect(barKeys("stats", true).map((k) => k[0])).toEqual(["⌥N", "⌥[", "⌥⇧1–0", "⌘K"]);
    expect(barKeys("session").map((k) => k[1])).toContain("side panel");
    expect(barKeys("stats").map((k) => k[1])).not.toContain("side panel");
  });
});

describe("short", () => {
  it("writes a row's age in the sidebar's width", () => {
    expect(short("now")).toBe("now");
    expect(short("4 min ago")).toBe("4m");
    expect(short("2 h ago")).toBe("2h");
    expect(short("1 d ago")).toBe("1d");
    expect(short("")).toBe("");
  });
});
