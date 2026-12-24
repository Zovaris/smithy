import { describe, expect, it } from "vitest";
import { calmKey, finished, toggleFull } from "./calm";

describe("the calm view", () => {
  it("names the sessions that stopped working since the last look", () => {
    const before = { a: { status: "working" }, b: { status: "working" }, c: { status: "done" } };
    const after = { a: { status: "done" }, b: { status: "working" }, c: { status: "done" } };
    expect(finished(before, after)).toEqual(["a"]);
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
    expect(calmKey({ key: "f" }, false, false)).toBe("full");
    expect(calmKey({ key: "F" }, false, true)).toBe("full");
    expect(calmKey({ key: "f" }, true, false)).toBe("");
    expect(calmKey({ key: "f", metaKey: true }, false, false)).toBe("");
    expect(calmKey({ key: "Escape" }, false, false)).toBe("leave");
    expect(calmKey({ key: "Escape" }, false, true)).toBe("");
    expect(calmKey({ key: "ArrowUp" }, false, false)).toBe("reply");
  });
});
