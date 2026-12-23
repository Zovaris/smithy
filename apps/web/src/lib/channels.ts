import type { Channel } from "./api.gen";

const APP: Record<string, string> = { telegram: "Telegram", slack: "Slack", discord: "Discord" };
const MODE: Record<string, string> = {
  notify: "Alerts only",
  chat: "Chat: a message starts a session",
  ideas: "Ideas: a message becomes a plan",
};
const TRIGGER: Record<string, string> = { all: "every message", tag: "only #smithy, smithy: or a mention" };

const base = (dir: string) => dir.split(/[\\/]/).filter(Boolean).pop() ?? dir;

/** What a chat channel does, in plain words: app, mode, trigger, project and who it hears. */
export function channelFacts(c: Channel): string[] {
  const n = c.users.length;
  return [
    APP[c.app] ?? c.app,
    MODE[c.mode] ?? c.mode,
    c.mode === "notify" ? "" : (TRIGGER[c.trigger ?? ""] ?? ""),
    c.mode === "notify" ? "" : c.project ? "in " + base(c.project) : "in the default project",
    n ? `hears ${n} ${n === 1 ? "person" : "people"}` : "hears nobody",
  ].filter(Boolean);
}

/** The state word of a channel: a chat or ideas channel nobody may write in does nothing. */
export const channelState = (c: Channel): { s: "ready" | "needs_you" | "idle"; word: string } =>
  c.error
    ? { s: "needs_you", word: "off" }
    : c.mode !== "notify" && !c.users.length
      ? { s: "idle", word: "no users" }
      : { s: "ready", word: "on" };
