import { describe, expect, it } from "vitest";
import { clock, liveRate, rateText, running, sessionRate, speed, turnMeta, turnText } from "./turnmeta";
import type { Item } from "./store";

const agent = (text: string, at: string): Item => ({ kind: "agent", at, parts: [{ kind: "text", text }] as never });
const you = (at: string): Item => ({ kind: "you", text: "hi", at });

describe("turn meta", () => {
  it("measures a turn to the next item and rates its text at four characters a token", () => {
    const items = [
      you("2026-01-01T10:00:00Z"),
      agent("x".repeat(400), "2026-01-01T10:00:00Z"),
      you("2026-01-01T10:00:04Z"),
    ];
    expect(turnMeta(items, 1, "", false)).toEqual({ took: "4.0s", tps: "~25 tok/s avg" });
  });
  it("measures the last turn to the session's update, and says nothing while it runs", () => {
    const items = [agent("short", "2026-01-01T10:00:00Z")];
    expect(turnMeta(items, 0, "2026-01-01T10:01:30Z", false)).toEqual({ took: "1m 30s", tps: "" });
    expect(turnMeta(items, 0, "2026-01-01T10:01:30Z", true)).toEqual({ took: "", tps: "" });
  });
  it("joins a turn's prose and dates it", () => {
    expect(turnText(agent("a", "x"))).toBe("a");
    expect(clock(new Date(1000).toISOString(), 30_000)).toBe("Just now");
    expect(clock("nope")).toBe("");
  });
  it("rates a turn whose text came whole by the model's step times", () => {
    const whole: Item = {
      kind: "agent",
      at: "2026-01-01T10:00:04.000Z",
      end: "2026-01-01T10:00:04.005Z",
      out: 600,
      gen: 3000,
      parts: [{ kind: "text", text: "x" }] as never,
    };
    expect(turnMeta([you("2026-01-01T10:00:00Z"), whole], 1, "", false).tps).toBe("200 tok/s avg");
  });
  it("times a whole-text turn without step times from its prompt, as an estimate", () => {
    const whole: Item = {
      kind: "agent",
      at: "2026-01-01T10:00:04.000Z",
      end: "2026-01-01T10:00:04.005Z",
      parts: [{ kind: "text", text: "x".repeat(1600) }] as never,
    };
    expect(turnMeta([you("2026-01-01T10:00:00Z"), whole], 1, "", false).tps).toBe("~100 tok/s avg");
    expect(turnMeta([you("2026-01-01T10:00:00Z"), { ...whole, out: 400 }], 1, "", false).tps).toBe("~100 tok/s avg");
  });
  it("shows no rate for a failed turn, measured or estimated, and leaves it out of the session's", () => {
    const failed: Item = {
      kind: "agent",
      at: "2026-01-01T10:00:04.000Z",
      end: "2026-01-01T10:00:08.000Z",
      out: 600,
      gen: 3000,
      failed: true,
      parts: [{ kind: "text", text: "x".repeat(400) }] as never,
    };
    const items = [you("2026-01-01T10:00:00Z"), failed];
    expect(turnMeta(items, 1, "", false)).toEqual({ took: "7.0s", tps: "" });
    expect(
      turnMeta([you("2026-01-01T10:00:00Z"), { ...failed, out: undefined, gen: undefined }], 1, "", false).tps,
    ).toBe("");
    expect(sessionRate(items, "", false)).toBeNull();
  });
  it("never divides by a near-zero time: under a second the rate is hidden", () => {
    const fast: Item = {
      kind: "agent",
      at: "2026-01-01T10:00:00.000Z",
      end: "2026-01-01T10:00:00.010Z",
      parts: [{ kind: "text", text: "x".repeat(21244) }] as never,
    };
    expect(turnMeta([fast], 0, "", false)).toEqual({ took: "", tps: "" });
    expect(rateText(5000, 0.2, true)).toBe("");
    expect(rateText(5000, 0, false)).toBe("");
    expect(rateText(500000, 10, true)).toBe("");
    expect(rateText(400, 10, false)).toBe("~40 tok/s");
  });
  it("prefers the daemon's token count and times the stream, counting the prompt wait in took", () => {
    const items: Item[] = [
      you("2026-01-01T10:00:00Z"),
      { kind: "agent", at: "2026-01-01T10:00:02Z", end: "2026-01-01T10:00:12Z", out: 400, parts: [] },
      you("2026-01-01T10:05:00Z"),
    ];
    expect(turnMeta(items, 1, "", false)).toEqual({ took: "12.0s", tps: "40 tok/s avg" });
  });
  it("averages a session's rate over its timed turns only", () => {
    const items: Item[] = [
      { kind: "agent", at: "2026-01-01T10:00:00Z", end: "2026-01-01T10:00:10Z", out: 300, parts: [] },
      { kind: "agent", at: "2026-01-01T10:01:00Z", end: "2026-01-01T10:01:00.100Z", out: 9000, parts: [] },
      { kind: "agent", at: "2026-01-01T10:02:00Z", end: "2026-01-01T10:02:10Z", out: 100, parts: [] },
    ];
    expect(sessionRate(items, "", false)).toEqual({ rate: 20, real: true });
    expect(sessionRate([], "", false)).toBeNull();
    expect(sessionRate(items.slice(1, 2), "", false)).toBeNull();
  });
});

describe("live rate", () => {
  const t0 = Date.parse("2026-01-01T10:00:00Z");
  it("uses the reported tokens over whole seconds", () => {
    const it = { ...agent("", "2026-01-01T10:00:00Z"), out: 120 } as Item;
    expect(liveRate(it, t0 + 3900)).toBe("40 tok/s");
  });
  it("estimates from the streamed text with ~ when no tokens are reported", () => {
    expect(liveRate(agent("x".repeat(320), "2026-01-01T10:00:00Z"), t0 + 2000)).toBe("~40 tok/s");
  });
  it("stays hidden until known: zero duration, no output, not an agent turn", () => {
    expect(liveRate({ ...agent("", "2026-01-01T10:00:00Z"), out: 500 } as Item, t0 + 400)).toBe("");
    expect(liveRate(agent("", "2026-01-01T10:00:00Z"), t0 + 5000)).toBe("");
    expect(liveRate(you("2026-01-01T10:00:00Z"), t0 + 5000)).toBe("");
    expect(liveRate(undefined, t0)).toBe("");
  });
  it("finds the running turn only while the session works", () => {
    const items = [you("2026-01-01T10:00:00Z"), agent("hi", "2026-01-01T10:00:00Z")];
    expect(running(items, true)).toBe(items[1]);
    expect(running(items, false)).toBeUndefined();
  });
});

describe("speed", () => {
  it("is the last turn's rate and the session average", () => {
    const items = [
      you("2026-01-01T10:00:00Z"),
      agent("x".repeat(400), "2026-01-01T10:00:00Z"),
      you("2026-01-01T10:00:04Z"),
      agent("x".repeat(80), "2026-01-01T10:00:04Z"),
      you("2026-01-01T10:00:06Z"),
    ];
    expect(speed(items, "", false)).toBe("~10 tok/s last · ~20 avg");
    expect(speed([], "", false)).toBe("");
  });
});
