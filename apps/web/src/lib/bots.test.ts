import { describe, expect, it } from "vitest";
import type { BotInfo } from "./api.gen";
import {
  asked,
  BOT_NAME,
  botAt,
  botChat,
  botEdit,
  botNow,
  botPath,
  botState,
  botWakes,
  type BotNow,
  comesBack,
  itself,
  newsOf,
  newTopic,
  places,
  said,
  sortBots,
  talkPlace,
  wakeWhen,
} from "./bots";
import type { Dec, Sess } from "./store";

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
  it("says its state", () => {
    expect(botState(bot({ state: "off" })).word).toBe("off");
    expect(botState(bot({ state: "needs_you" }))).toEqual({ s: "needs_you", word: "needs you" });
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
  it("shows what bots tell each other without the words for the agent", () => {
    const q = 'The bot ideas asks you this.\n<question from="ideas">\nIs a <\\/question> fine?\nSay so.\n</question>';
    expect(asked("session:s-1", q)).toBe("Is a </question> fine?\nSay so.");
    expect(asked("session:s-1", 'It says.\n<answer from="docs">\nBlue\n</answer>\nGo on.')).toBe("Blue");
    expect(asked("session:s-1", "Do the first half")).toBe("Do the first half");
    expect(asked("routine:digest", "What merged?\n\nThis is your routine digest")).toBe("What merged?");
    expect(asked("wake", "You asked to come back:\n- look at #7\n- tell Sam")).toBe("look at #7\ntell Sam");
    expect(asked("local", '<answer from="x">\nmine\n</answer>')).toContain("<answer");
  });
  it("counts what a bot said here that nobody read, and leads to the newest", () => {
    const b = {
      talks: [talk("a", "docs", "3"), { ...talk("b", "docs", "2"), channel: "discord/1" }, talk("c", "docs", "1")],
    } as BotNow;
    b.talks[0].channel = b.talks[2].channel = "web";
    expect(newsOf(b, { a: 0, b: 4, c: 2 })).toEqual({ n: 2, at: b.talks[2] });
    expect(newsOf(b, {}).at).toBeUndefined();
  });
  it("leaves out the line that keeps an answer out of a channel", () => {
    expect(said("All is well.\n\nNO_REPLY")).toBe("All is well.\n");
    expect(said("`NO_REPLY`")).toBe("Nothing to tell.");
    expect(said("NO_REPLY is a word")).toBe("NO_REPLY is a word");
  });
  it("says what wakes it: its routine, how many, or when it comes back", () => {
    const b = (enabled: boolean[]) =>
      botNow(
        bot({
          routines: enabled.map((on) => ({
            enabled: on,
            name: "digest",
            every: "every day at 9:00",
          })) as BotInfo["routines"],
        }),
        store([]),
      );
    expect(botWakes(b([]))).toBe("");
    expect(botWakes(b([true, false]))).toBe("every day at 9:00");
    expect(botWakes(b([true, true]))).toBe("2 routines");
    const now = new Date(2026, 11, 23, 10, 0);
    const wakes = [{ id: "1", at: new Date(2026, 11, 23, 17, 0).toISOString(), note: "Soon" }];
    expect(botWakes(botNow(bot({}), store([talk("a", "ideas", "1", { wakes })])), now)).toMatch(/^back today /);
  });
  it("writes its file and says where it answers", () => {
    const at = { at: "", app: "discord", channel: "" };
    expect(botEdit("Hi.", "", at)).toEqual({ text: "Hi.", was: "" });
    expect(botEdit("Hi.", "Ho.", { ...at, at: "talk" })).toEqual({ text: "Hi.", was: "Ho.", channel: "talk" });
    expect(botEdit("Hi.", "", { ...at, at: "+", channel: " reviews " })).toEqual({
      text: "Hi.",
      was: "",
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
