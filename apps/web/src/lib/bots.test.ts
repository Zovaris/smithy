import { BLOOM_AVATARS } from "@winkfold/avatars/core";
import { describe, expect, it } from "vitest";
import { facesOf } from "../components/face";
import type { BotInfo } from "./api.gen";
import { BOT_NAME, botAt, botFacts, botPath, botState } from "./bots";

const fs = "node:fs";
const { readFileSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };

const bot = (p: Partial<BotInfo>) =>
  ({ name: "ideas", state: "idle", channels: [], routines: [], ...p }) as unknown as BotInfo;

describe("bots", () => {
  it("has an address for the list and for each bot", () => {
    expect(botAt("/bots")).toBe("");
    expect(botAt("#/bots/ideas")).toBe("ideas");
    expect(botAt("/board/ideas")).toBe("");
    expect(botAt(botPath("ideas"))).toBe("ideas");
  });
  it("says its state and where it answers", () => {
    expect(botState(bot({ state: "off" })).word).toBe("off");
    expect(botState(bot({ state: "needs_you" }))).toEqual({ s: "needs_you", word: "needs you" });
    expect(botFacts(bot({}))).toEqual(["in no channel"]);
    const routines = [{ enabled: true }, { enabled: false }] as BotInfo["routines"];
    const channels = [
      { name: "talk", app: "discord" },
      { name: "old", app: "slack", error: "off" },
    ];
    expect(botFacts(bot({ routines, channels }))).toEqual(["#talk", "1 routine"]);
  });
  it("takes the names the daemon takes", () => {
    expect(["ops", "a_b-1"].every((n) => BOT_NAME.test(n))).toBe(true);
    expect(["", "Ops", "-a", "a/b", "a".repeat(33)].some((n) => BOT_NAME.test(n))).toBe(false);
  });
});

describe("faces", () => {
  it("are the ones a bot's file may name", () => {
    const go = readFileSync(new URL("../../../cli/internal/agent/bots/bots.go", import.meta.url), "utf8");
    const named = /Faces = strings\.Fields\("([^"]+)"\)/.exec(go)?.[1].split(" ");
    expect(BLOOM_AVATARS.map((a) => a.slug).sort()).toEqual(named);
  });
  it("differ between bots while there are any left, and keep the one a file names", () => {
    const eight = facesOf(
      ["smithy", "ops", "ideas", "docs", "tests", "release", "design", "support"].map((name) => ({ name })),
    );
    expect(new Set(eight.values()).size).toBe(8);
    const two = facesOf([{ name: "smithy" }, { name: "ideas", face: "wink" }]);
    expect(two.get("ideas")).toBe("wink");
    expect(two.get("smithy")).not.toBe("wink");
    expect(facesOf([...eight.keys(), "more"].map((name) => ({ name }))).get("more")).toBeTruthy();
  });
});
