import type { BotEdit, BotInfo, BotList } from "./api.gen";
import { get, send } from "./client";

export const loadBots = () => get("/v1/bots");
const at = (name: string) => "/v1/bots/" + encodeURIComponent(name);
export const saveBotFile = (name: string, e: BotEdit) => send<BotList>("PUT", at(name), e);
export const removeBotFile = (name: string) => send<BotList>("DELETE", at(name));

/** botAt is the bot a location names, #/bots/<name>, "" for the list. */
export function botAt(loc: string): string {
  const [head, name] = loc
    .replace(/^#?\/?/, "")
    .split("?")[0]
    .split("/");
  return head === "bots" && name ? decodeURIComponent(name) : "";
}
export const botPath = (name = "") => "/bots" + (name ? "/" + encodeURIComponent(name) : "");

/** botState is a bot's state word and the mark it takes. */
export function botState(b: BotInfo): { s: "needs_you" | "working" | "failed" | "idle"; word: string } {
  if (b.state === "off") return { s: "failed", word: "off" };
  if (b.state === "needs_you") return { s: "needs_you", word: "needs you" };
  return b.state === "working" ? { s: "working", word: "working" } : { s: "idle", word: "idle" };
}

/** botFacts is where a bot answers and what it does by itself, in a few words. */
export function botFacts(b: BotInfo): string[] {
  const on = b.routines.filter((r) => r.enabled).length;
  return [
    ...b.channels.filter((c) => !c.error).map((c) => "#" + c.name),
    !b.channels.length ? "in no channel" : "",
    on ? `${on} ${on === 1 ? "routine" : "routines"}` : "",
  ].filter(Boolean);
}

/** The names a bot file takes, as the daemon checks them. */
export const BOT_NAME = /^[a-z0-9][a-z0-9_-]{0,31}$/;

/** What a new bot starts from: the header's keys are the ones docs/settings.md lists. */
export const NEW_BOT_FILE = `---
about: What it is for, in one line.
autonomy: manual
---
You are … Say who it talks to, what it does when somebody writes, and what it never does.
`;

// MAIN_BOT is the one that answers where a channel names no other.
export const MAIN_BOT = "smithy";
