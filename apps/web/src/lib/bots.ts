import { useEffect, useMemo, useState } from "preact/hooks";
import type { BotEdit, BotInfo, BotList } from "./api.gen";
import { get, send } from "./client";
import { useLive, watch } from "./live";
import type { Dec, Sess, Store } from "./store";

// One list for every part of the page that draws bots. Who works and who waits comes from the live store
// (botNow), so the list is read again only when its files, channels or routines may have changed.
type Shared = { list: BotList | null; error: string };
let shared: Shared = { list: null, error: "" };
const subs = new Set<(s: Shared) => void>();
let at0 = 0;
const put = (s: Shared) => ((shared = s), subs.forEach((f) => f(s)));

export const setBots = (list: BotList) => put({ list, error: "" });
export const reloadBots = () => (
  (at0 = Date.now()),
  get("/v1/bots").then(setBots, (e) => put({ ...shared, error: String((e as Error)?.message ?? e) }))
);

export function useBots(): Shared {
  const [s, set] = useState(shared);
  useEffect(() => {
    subs.add(set);
    set(shared);
    if (Date.now() - at0 > 5000) void reloadBots();
    const off = watch("workflows", () => void reloadBots());
    return () => (subs.delete(set), off());
  }, []);
  return s;
}

/** useBotsNow is every bot as it stands: the one that needs you first, then who works, then the last one used. */
export function useBotsNow(): BotNow[] {
  const { list } = useBots();
  const { store } = useLive();
  return useMemo(
    () => sortBots((list?.bots ?? []).map((b) => botNow(b, store))),
    [list, store.sessions, store.decisions],
  );
}

export type BotNow = BotInfo & { talks: Sess[]; asks: Dec[]; last: string };

/** botNow is b with its conversations, newest first, and its state from the live store. */
export function botNow(b: BotInfo, store: Pick<Store, "sessions" | "decisions">): BotNow {
  const moved = (s: Sess) => s.active || s.updated;
  const talks = Object.values(store.sessions)
    .filter((s) => s.bot === b.name && !s.archived)
    .sort((x, y) => moved(y).localeCompare(moved(x)));
  const asks = store.decisions.filter((d) => d.answer == null && store.sessions[d.session]?.bot === b.name);
  const state =
    b.state === "off"
      ? "off"
      : asks.length
        ? "needs_you"
        : talks.some((s) => s.status === "working")
          ? "working"
          : "idle";
  return { ...b, state, talks, asks, last: talks[0] ? moved(talks[0]) : "" };
}

const RANK: Record<string, number> = { needs_you: 0, working: 1 };
export const sortBots = (l: BotNow[]) =>
  [...l].sort(
    (a, b) =>
      (RANK[a.state] ?? 2) - (RANK[b.state] ?? 2) || b.last.localeCompare(a.last) || a.name.localeCompare(b.name),
  );

/** botChat is where you talk with a bot here: the newest conversation you started in smithy, "New topic" starts another. */
export const botChat = (b: BotNow | undefined): Sess | undefined =>
  b?.talks.find((s) => s.channel === "web" && !s.routine && !s.cut_to);

/** talkPlace is where a conversation of a bot happens. */
export const talkPlace = (s: Sess, b?: BotInfo) => {
  if (s.channel === "web" || !s.channel) return "here";
  const app = s.channel.split("/")[0];
  return b?.channels.length === 1 && b.channels[0].app === app ? "#" + b.channels[0].name : app;
};
export const talkTitle = (s: Sess) => (s.routine ? "Routine " + s.routine : s.title);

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
/** newTopic is the address that starts another conversation with a bot instead of opening the last one. */
export const newTopic = (name: string) => botPath(name) + "/new";

/** botState is a bot's state word and the mark it takes. */
export function botState(b: BotInfo): { s: "needs_you" | "working" | "failed" | "idle"; word: string } {
  if (b.state === "off") return { s: "failed", word: "off" };
  if (b.state === "needs_you") return { s: "needs_you", word: "needs you" };
  return b.state === "working" ? { s: "working", word: "working" } : { s: "idle", word: "idle" };
}

/** botFacts is where a bot answers besides here and what it does by itself, in a few words. */
export function botFacts(b: BotInfo): string[] {
  const on = b.routines.filter((r) => r.enabled).length;
  return [
    ...b.channels.filter((c) => !c.error).map((c) => "#" + c.name),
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
