import { BLOOM_AVATARS } from "@winkfold/avatars/core";
import { describe, expect, it } from "vitest";
import { facesOf } from "../components/face";
import type { BotInfo } from "./api.gen";
import { BOT_NAME, botAt, botChat, botFacts, botNow, botPath, botState, newTopic, sortBots, talkPlace } from "./bots";
import type { Dec, Sess } from "./store";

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
    expect(botAt(newTopic("ideas"))).toBe("ideas");
  });
  it("says its state and where it answers", () => {
    expect(botState(bot({ state: "off" })).word).toBe("off");
    expect(botState(bot({ state: "needs_you" }))).toEqual({ s: "needs_you", word: "needs you" });
    expect(botFacts(bot({}))).toEqual([]);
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

describe("a bot as it stands", () => {
  const talk = (id: string, bot: string, updated: string, p: Partial<Sess> = {}) =>
    ({ id, bot, channel: "web", status: "done", title: id, dir: "/w", created: updated, updated, ...p }) as Sess;
  const store = (sessions: Sess[], decisions: Partial<Dec>[] = []) => ({
    sessions: Object.fromEntries(sessions.map((s) => [s.id, s])),
    decisions: decisions as Dec[],
  });
  it("needs you while a question of its conversations is open, and works while one of them does", () => {
    const st = store(
      [talk("a", "ideas", "1"), talk("b", "ops", "2", { status: "working" }), talk("c", "ops", "3")],
      [
        { id: "1", session: "a" },
        { id: "2", session: "c", answer: "yes" },
      ],
    );
    expect(botNow(bot({}), st)).toMatchObject({ state: "needs_you", last: "1" });
    expect(botNow(bot({ name: "ops" }), st)).toMatchObject({ state: "working", last: "3", asks: [] });
    expect(botNow(bot({ name: "docs" }), st)).toMatchObject({ state: "idle", last: "", talks: [] });
    expect(botNow(bot({ state: "off" }), st).state).toBe("off");
  });
  it("comes first when it needs you, then when it works, then by its last use, then by name", () => {
    const st = store(
      [
        talk("a", "old", "1"),
        talk("b", "new", "5"),
        talk("c", "busy", "2", { status: "working" }),
        talk("d", "asks", "0"),
      ],
      [{ id: "1", session: "d" }],
    );
    const l = ["z", "a", "old", "new", "busy", "asks"].map((name) => botNow(bot({ name }), st));
    expect(sortBots(l).map((b) => b.name)).toEqual(["asks", "busy", "new", "old", "a", "z"]);
  });
  it("opens the last conversation you started here: not a chat app's, a routine's, an archived or a continued one", () => {
    const b = botNow(
      bot({}),
      store([
        talk("mine", "ideas", "2"),
        talk("older", "ideas", "1"),
        talk("chat", "ideas", "9", { channel: "discord/5" }),
        talk("run", "ideas", "8", { routine: "digest" }),
        talk("gone", "ideas", "7", { archived: true }),
        talk("cut", "ideas", "6", { cut_to: "mine" }),
      ]),
    );
    expect(botChat(b)?.id).toBe("mine");
    expect(botChat(undefined)).toBeUndefined();
  });
  it("says where a conversation is", () => {
    const one = bot({ channels: [{ name: "talk", app: "discord" }] });
    expect(talkPlace(talk("a", "ideas", "1"))).toBe("here");
    expect(talkPlace(talk("a", "ideas", "1", { channel: "discord/5" }), one)).toBe("#talk");
    expect(talkPlace(talk("a", "ideas", "1", { channel: "slack/5" }), one)).toBe("slack");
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
