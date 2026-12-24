import { describe, expect, it } from "vitest";
import { DEFAULT, KINDS, loudest, NOTES, read, soundOf } from "./sound";

describe("sounds", () => {
  it.each([
    ["decision", false, "needs"],
    ["pr_ready", false, "needs"],
    ["blocked", true, "needs"],
    ["session_done", false, "done"],
    ["session_done", true, "bot"],
    ["pr_merged", true, "done"],
    ["session_failed", true, "failed"],
    ["ci_red", false, "failed"],
    ["serve_down", false, "failed"],
    ["stuck", false, "failed"],
    ["limited", false, "failed"],
  ])("%s (bot: %s) is %s", (kind, bot, want) => expect(soundOf(kind, bot)).toBe(want));

  it("plays one for several things, the one that matters most", () => {
    expect(loudest(["done", "failed", "needs"], DEFAULT)).toBe("failed");
    expect(loudest(["done", "failed"], { ...DEFAULT, failed: false })).toBe("done");
    expect(loudest([], DEFAULT)).toBeUndefined();
  });
  it("plays none when all are off or at no volume", () => {
    expect(loudest(["done"], { ...DEFAULT, on: false })).toBeUndefined();
    expect(loudest(["done"], { ...DEFAULT, volume: 0 })).toBeUndefined();
  });
  it("is on until the settings say otherwise", () => {
    expect(read([])).toEqual(DEFAULT);
    expect(
      read([
        { key: "ui.sounds_done", value: "false" },
        { key: "ui.sounds_volume", value: "400" },
      ]),
    ).toEqual({ ...DEFAULT, done: false, volume: 100 });
    expect(read([{ key: "ui.sounds", value: "false" }]).on).toBe(false);
  });
  it("keeps every sound under 400 ms", () => {
    for (const k of KINDS) expect(Math.max(...NOTES[k].map((n) => n.at + n.len))).toBeLessThan(0.4);
  });
});
