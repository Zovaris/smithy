import { describe, expect, it } from "vitest";
import { agentName, barAgent, barKeys, dots, meter, short, windowName, type AgentLimits, type LimitWindow } from "./shellbar";

describe("barAgent", () => {
  const now = 1_000_000;
  const win = (id: string, utilization: number, resets_at?: number): LimitWindow => ({ id, utilization, resets_at });
  const list: AgentLimits[] = [
    { agent: "opencode", windows: [], turns: 9 },
    { agent: "codex", source: "cli", windows: [win("five_hour", 0.02, now + 60), win("seven_day", 0.5, now + 600), win("month", 0.25)], turns: 4 },
    { agent: "claude", source: "session", windows: [win("five_hour", 0.9, now - 1), win("seven_day", 0.3, now + 5)], turns: 2 },
  ];
  it("is nothing when no agent is known: the bar shows no meter, never a made-up number", () => {
    expect(barAgent([], undefined, now)).toBeUndefined();
    expect(barAgent(undefined, "", now)).toBeUndefined();
  });
  it("is the agent of the session in front, by its plain name", () => {
    expect(barAgent(list, "codex", now)?.windows.map((w) => w.id)).toEqual(["five_hour", "seven_day", "month"]);
    expect(barAgent(list, "acp:claude", now)?.agent).toBe("claude");
  });
  it("leaves out a window whose reset has passed", () => {
    expect(barAgent(list, "claude", now)?.windows).toEqual([win("seven_day", 0.3, now + 5)]);
  });
  it("names an agent smithy has no limit data for, with no window", () => {
    expect(barAgent(list, "api:openkodo", now)).toEqual({ agent: "api:openkodo", windows: [], turns: 0 });
    expect(barAgent([{ agent: "api:openkodo", source: "script", script: "openkodo", windows: [win("month", 0.2)], turns: 0, spend_today: 1.5 }], "api:openkodo", now)?.spend_today).toBe(1.5);
    expect(barAgent(list, "opencode", now)?.agent).toBe("opencode");
    expect(barAgent(list, "opencode", now)?.windows).toEqual([]);
  });
  it("is the most used agent with a report when no session is in front, else the most used one", () => {
    expect(barAgent(list, undefined, now)?.agent).toBe("codex");
    expect(barAgent([list[0], { agent: "claude", windows: [win("five_hour", 0.9, now - 1)], turns: 2 }], undefined, now)).toEqual({ agent: "opencode", windows: [], turns: 9 });
  });
  it("keeps a limit an account hit only until it lifts", () => {
    expect(barAgent([{ agent: "pi", windows: [], turns: 1, limited_until: now + 9 }], "pi", now)?.limited_until).toBe(now + 9);
    expect(barAgent([{ agent: "pi", windows: [], turns: 1, limited_until: now - 9 }], "pi", now)?.limited_until).toBeUndefined();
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

describe("meter", () => {
  it("is the share as a whole percent and a tone that warns near the limit", () => {
    expect(meter(0.62)).toEqual({ pct: 62, tone: "" });
    expect(meter(0.75)).toEqual({ pct: 75, tone: "wait" });
    expect(meter(0.955)).toEqual({ pct: 96, tone: "fail" });
    expect(meter(1.4)).toEqual({ pct: 100, tone: "fail" });
    expect(meter(-1)).toEqual({ pct: 0, tone: "" });
  });
});

describe("dots", () => {
  it("fills whole dots only, and one dot for any use at all", () => {
    expect(dots(0, 12)).toBe(0);
    expect(dots(0.01, 12)).toBe(1);
    expect(dots(0.62, 12)).toBe(7);
    expect(dots(0.31, 12)).toBe(3);
    expect(dots(1, 12)).toBe(12);
    expect(dots(3, 12)).toBe(12);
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
