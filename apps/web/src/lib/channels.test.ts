import { describe, expect, it } from "vitest";
import type { Channel, ChannelList } from "./api.gen";
import {
  botsOf,
  change,
  channelFacts,
  channelState,
  editOf,
  FieldError,
  fieldsOf,
  formOf,
  NEW_BOT,
  removal,
} from "./channels";

const ch = (more: Partial<Channel>): Channel => ({
  at: 0,
  key: "discord/500",
  name: "alerts",
  app: "discord",
  bot: "default",
  channel: "500",
  mode: "notify",
  users: [],
  kinds: [],
  ...more,
});

describe("chat channel rows", () => {
  it("says what each mode does, its trigger, project and users", () => {
    expect(channelFacts(ch({}))).toEqual(["Discord", "Alerts only", "hears nobody"]);
    expect(channelFacts(ch({ mode: "ideas", trigger: "tag", project: "/code/shop", users: ["5"] }))).toEqual([
      "Discord",
      "Ideas: a message becomes a plan",
      "only #smithy, smithy: or a mention",
      "in shop",
      "hears 1 person",
    ]);
    expect(channelFacts(ch({ mode: "chat", trigger: "all", users: ["5", "6"] }))).toContain("in the default project");
  });
  it("marks a channel that is off or hears nobody", () => {
    expect(channelState(ch({})).word).toBe("on");
    expect(channelState(ch({ mode: "chat" })).word).toBe("no users");
    expect(channelState(ch({ error: "no bot token" })).word).toBe("off");
  });
});

const list = (more: Partial<ChannelList> = {}): ChannelList => ({
  channels: [],
  bots: [{ app: "slack", name: "default", channels: 1, stored: true }],
  apps: [
    { name: "telegram", label: "Telegram", channel: "", users: "", token: "" },
    { name: "slack", label: "Slack", channel: "", users: "", token: "", socket: "xapp" },
    { name: "discord", label: "Discord", channel: "", users: "", token: "" },
  ],
  kinds: ["done"],
  rev: "r1",
  editable: true,
  ...more,
});

const field = (f: () => unknown) => {
  try {
    f();
  } catch (x) {
    return (x as FieldError).field;
  }
};

describe("the channel form", () => {
  it("shows only the fields the mode uses", () => {
    const l = list();
    const f = formOf(l, null);
    expect(f.app).toBe("slack");
    expect(fieldsOf(l, f)).toEqual([
      "name",
      "app",
      "bot",
      "channel",
      "mode",
      "trigger",
      "project",
      "users",
      "kinds",
      "as",
      "prompt",
    ]);
    expect(fieldsOf(l, change(l, f, { mode: "ideas" }))).not.toContain("prompt");
    const alerts = fieldsOf(l, change(l, f, { mode: "notify" }));
    for (const k of ["trigger", "project", "as", "prompt"]) expect(alerts).not.toContain(k);
  });
  it("asks for a token only when the bot has none", () => {
    const l = list();
    const f = formOf(l, null);
    const has = (p: object) => fieldsOf(l, change(l, f, p)).filter((k) => /bot|token|socket/.test(k));
    expect(has({ app: "discord" })).toEqual(["bot", "token"]);
    expect(has({ bot: NEW_BOT })).toEqual(["bot", "botname", "token", "socket"]);
    const off = (error: string) =>
      list({ bots: [{ app: "slack", name: "default", channels: 1, stored: true, error }] });
    expect(fieldsOf(off("no app-level token for Socket Mode"), f)).toContain("socket");
    expect(fieldsOf(off("the app refused this bot"), f)).not.toContain("token");
  });
  it("drops a typed token when the app or bot changes, and picks the mode's trigger", () => {
    const l = list();
    const f = { ...formOf(l, null), bot: NEW_BOT, token: "secret", socket: "s" };
    expect(change(l, f, { app: "telegram" })).toMatchObject({ bot: "default", token: "", socket: "" });
    expect(change(l, f, { name: "x" }).token).toBe("secret");
    expect(change(l, f, { mode: "ideas" }).trigger).toBe("tag");
    expect(botsOf(l, "telegram")).toEqual(["default"]);
  });
  it("sends no hidden field, and the token apart from the channel", () => {
    const l = list();
    const f = {
      ...formOf(l, null),
      name: " team ",
      bot: NEW_BOT,
      botname: "beta",
      token: " xoxb ",
      socket: "xapp",
      users: "U1, U2\nU3",
      as: "ideas",
      prompt: "hi",
      project: "/code",
    };
    const s = editOf(l, change(l, f, { mode: "notify" }));
    expect(s.bot).toEqual({ token: "xoxb", socket: "xapp" });
    expect(s.edit).toMatchObject({ rev: "r1", at: -1, key: "" });
    expect(s.edit.channel).toMatchObject({ name: "team", bot: "beta", trigger: "", project: "", as: "", prompt: "" });
    expect(editOf(l, f).edit.channel.as).toBe("ideas");
    expect(s.edit.channel.users).toEqual(["U1", "U2", "U3"]);
    expect(JSON.stringify(s.edit)).not.toContain("xoxb");
    expect(editOf(l, formOf(l, null)).bot).toBeUndefined();
  });
  it("finds the edited channel again after the list changed", () => {
    const c = ch({ key: "discord/500", at: 1 });
    const f = formOf(list({ channels: [c] }), c);
    expect(editOf(list({ rev: "r2", channels: [{ ...c, at: 0 }] }), f).edit).toMatchObject({
      rev: "r2",
      at: 0,
      key: "discord/500",
    });
    expect(field(() => editOf(list(), f))).toBe("");
  });
  it("names the field of a bot without a name or with a taken one", () => {
    const l = list();
    const f = { ...formOf(l, null), bot: NEW_BOT };
    expect(field(() => editOf(l, f))).toBe("botname");
    expect(field(() => editOf(l, { ...f, botname: "default" }))).toBe("botname");
  });
  it("says which older setting goes with a channel", () => {
    expect(removal(ch({}))).not.toContain("setting");
    expect(removal(ch({ older: ["notify.telegram.chat"] }))).toContain("notify.telegram.chat");
  });
});
