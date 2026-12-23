import { describe, expect, it } from "vitest";
import type { Channel } from "./api.gen";
import { channelFacts, channelState } from "./channels";

const ch = (more: Partial<Channel>): Channel => ({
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
