import { BLOOM_AVATARS } from "@winkfold/avatars/core";
import { describe, expect, it } from "vitest";
import { facesOf } from "../components/face";
import type { BotInfo } from "./api.gen";
import {
  BOT_NAME,
  botAt,
  botChat,
  botFacts,
  botNow,
  botPath,
  botState,
  comesBack,
  itself,
  newBotEdit,
  newTopic,
  places,
  said,
  sortBots,
  talkPlace,
  wakeWhen,
} from "./bots";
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
  it("comes back by itself: the next time first, and says when", () => {
    const now = new Date(2026, 11, 23, 10, 0);
    const at = (d: number, h: number) => new Date(2026, 11, d, h, 0).toISOString();
    const b = botNow(
      bot({}),
      store([
        talk("a", "ideas", "1", { wakes: [{ id: "2", at: at(26, 9), note: "Later" }] }),
        talk("b", "ideas", "2", {
          wakes: [
            { id: "1", at: at(23, 17), note: "Soon" },
            { id: "3", at: at(30, 9), note: "Merge it", pr: "https://github.com/o/r/pull/7" },
          ],
        }),
      ]),
    );
    expect(comesBack(b).map((w) => [w.session, w.note])).toEqual([
      ["b", "Soon"],
      ["a", "Later"],
      ["b", "Merge it"],
    ]);
    expect(wakeWhen(comesBack(b)[0], now)).toMatch(/^today /);
    expect(wakeWhen(comesBack(b)[1], now)).not.toMatch(/today/);
    expect(wakeWhen(comesBack(b)[2], now)).toBe("when #7 moves");
  });
  it("says what wrote a message that no person did", () => {
    const ss = { "s-1": talk("s-1", "smithy", "1") };
    expect(["", undefined, "local", "discord:5"].map((by) => itself(by, ss))).toEqual(["", "", "", ""]);
    expect(itself("wake", ss)).toBe("Came back by itself");
    expect(itself("routine:digest", ss)).toBe("Started by its routine digest");
    expect(itself("session:s-1", ss)).toBe("From smithy");
    expect(itself("session:s-9", ss)).toBe("From another session");
  });
  it("leaves out the line that keeps an answer out of a channel", () => {
    expect(said("All is well.\n\nNO_REPLY")).toBe("All is well.\n");
    expect(said("`NO_REPLY`")).toBe("Nothing to tell.");
    expect(said("NO_REPLY is a word")).toBe("NO_REPLY is a word");
  });
  it("writes the file of a new bot and says where it answers", () => {
    const f = {
      name: "x",
      about: " Reviews\nchanges ",
      told: "Read it.\n",
      merges: "" as const,
      at: "",
      app: "discord",
      channel: "",
    };
    expect(newBotEdit(f)).toEqual({ text: "---\nabout: Reviews changes\n---\nRead it.\n", was: "" });
    expect(newBotEdit({ ...f, merges: "auto", at: "talk" })).toEqual({
      text: "---\nabout: Reviews changes\nautonomy: auto\n---\nRead it.\n",
      was: "",
      channel: "talk",
    });
    expect(newBotEdit({ ...f, at: "+", channel: " reviews " })).toMatchObject({
      new_channel: "reviews",
      app: "discord",
    });
    const l = [
      bot({
        name: "smithy",
        channels: [
          { name: "talk", app: "discord" },
          { name: "off", app: "slack", error: "no token" },
        ],
      }),
      bot({ name: "ideas", channels: [{ name: "ideas", app: "discord" }] }),
    ];
    expect(places(l)).toEqual({ free: ["talk"], apps: ["discord"] });
  });
  it("says where a conversation is", () => {
    const one = bot({ channels: [{ name: "talk", app: "discord" }] });
    expect(talkPlace(talk("a", "ideas", "1"))).toBe("here");
    expect(talkPlace(talk("a", "ideas", "1", { channel: "web", parent: "s-1" }))).toBe("asked by a bot");
    expect(
      botChat(botNow(bot({}), store([talk("a", "ideas", "1", { channel: "web", parent: "s-1" })]))),
    ).toBeUndefined();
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
