import { describe, expect, it } from "vitest";
import { chillKey, finished, isAsk, status, toastFade, toggleFull } from "./chill";

describe("chill", () => {
  it("keeps at most three finished toasts, the older ones fading", () => {
    expect([0, 1, 2].map((i) => toastFade(i, 3))).toEqual([0.45, 0.7, 1]);
    expect(toastFade(0, 1)).toBe(1);
  });
  it("names the sessions that stopped working since the last look", () => {
    const before = { a: { status: "working" }, b: { status: "working" }, c: { status: "done" } };
    const after = { a: { status: "done" }, b: { status: "working" }, c: { status: "done" } };
    expect(finished(before, after)).toEqual(["a"]);
  });
  it("is one quiet line: verb, elapsed, tokens, tok/s and how many run", () => {
    const now = Date.parse("2026-12-09T12:01:15Z");
    const s = status({ verb: "tempering", start: "2026-12-09T12:00:00Z", out: 3000, tps: "40 tok/s", running: 2 }, now);
    expect(s).toBe("tempering · 1m 15s · 3.0k tok · 40 tok/s · 2 running");
    expect(status({ verb: "tempering", running: 0 }, now)).toBe("all quiet · 0 running");
    expect(status({ verb: "tempering", start: "2026-12-09T12:00:00Z", out: 0, tps: "", running: 1 }, now)).toBe(
      "tempering · 1m 15s · 1 running",
    );
  });
  it("tells an ask from a decision", () => {
    expect(isAsk({ id: "ask:k1" })).toBe(true);
    expect(isAsk({ id: "decide:b/i/k" })).toBe(false);
    for (const id of ["mode:auto/k", "model:x/k", "pr:x/k", "routine:x/k"]) expect(isAsk({ id })).toBe(false);
    expect(isAsk({ id: "secret:0123456789abcdef" })).toBe(false);
  });
});

describe("full screen", () => {
  it("enters on the root and leaves when something is full screen", async () => {
    const calls: string[] = [];
    const el = { requestFullscreen: async () => void calls.push("enter") };
    await toggleFull(el, { fullscreenElement: null, exitFullscreen: async () => void calls.push("exit") });
    await toggleFull(el, { fullscreenElement: {} as Element, exitFullscreen: async () => void calls.push("exit") });
    expect(calls).toEqual(["enter", "exit"]);
  });
  it("swallows a refused request", async () => {
    await expect(
      toggleFull(
        { requestFullscreen: () => Promise.reject(new Error("no")) },
        { fullscreenElement: null, exitFullscreen: async () => {} },
      ),
    ).resolves.toBeUndefined();
  });
  it("maps keys: F toggles, Esc leaves only outside full screen, typing keeps letters", () => {
    expect(chillKey({ key: "f" }, false, false)).toBe("full");
    expect(chillKey({ key: "F" }, false, true)).toBe("full");
    expect(chillKey({ key: "f" }, true, false)).toBe("");
    expect(chillKey({ key: "f", metaKey: true }, false, false)).toBe("");
    expect(chillKey({ key: "Escape" }, false, false)).toBe("leave");
    expect(chillKey({ key: "Escape" }, false, true)).toBe("");
    expect(chillKey({ key: "ArrowUp" }, false, false)).toBe("reply");
  });
});
