import { useEffect, useMemo, useState } from "preact/hooks";
import type { BotEdit, BotInfo, BotList, Wake } from "./api.gen";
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
  b?.talks.find((s) => s.channel === "web" && !s.routine && !s.parent && !s.cut_to);

/** talkPlace is where a conversation of a bot happens. */
export const talkPlace = (s: Sess, b?: BotInfo) => {
  if (s.parent) return "asked by a bot";
  if (s.channel === "web" || !s.channel) return "here";
  const app = s.channel.split("/")[0];
  return b?.channels.length === 1 && b.channels[0].app === app ? "#" + b.channels[0].name : app;
};
/** comesBack is every time the bot goes back to one of its conversations by itself, the next one first. */
export const comesBack = (b: BotNow) =>
  b.talks
    .flatMap((s) => (s.wakes ?? []).map((w) => ({ ...w, session: s.id })))
    .sort((x, y) => x.at.localeCompare(y.at));
export const wakeWhen = (w: Wake, now = new Date()) => {
  const at = new Date(w.at);
  const time = at.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  const day =
    at.toDateString() === now.toDateString()
      ? "today"
      : at.toLocaleDateString([], { weekday: "short", day: "numeric", month: "short" });
  return w.pr ? "when #" + w.pr.split("/").pop() + " moves" : day + " " + time;
};
export const cancelWake = (session: string, id: string) =>
  send("DELETE", `/v1/sessions/${encodeURIComponent(session)}/wakes/${encodeURIComponent(id)}`);

/** itself says what wrote a message that no person did, "" for a person's. */
export function itself(by: string | undefined, sessions: Record<string, Sess>): string {
  const [kind, rest] = (by ?? "").split(/:(.*)/s);
  if (kind === "wake") return "Came back by itself";
  if (kind === "routine") return "Started by its routine " + rest;
  if (kind === "session") return "From " + (sessions[rest]?.bot || "another session");
  return "";
}
/** said is what a bot answered without the line that keeps it out of a channel. */
export const said = (text: string) => text.replace(/(^|\n)[ `*.]*NO_REPLY[ `*.]*\s*$/, "") || "Nothing to tell.";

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

/** NewBot is what the form asks for a new bot. at is "" for here only, "+" for a new channel, else a channel. */
export type NewBot = {
  name: string;
  about: string;
  told: string;
  merges: "" | "auto" | "manual";
  at: string;
  app: string;
  channel: string;
};
/** newBotEdit is what creates it: its file, and where it answers. */
export function newBotEdit(f: NewBot): BotEdit {
  const head = [f.about.trim() && "about: " + f.about.trim().replace(/\s+/g, " "), f.merges && "autonomy: " + f.merges];
  const text = ["---", ...head.filter(Boolean), "---", f.told.trim(), ""].join("\n");
  if (f.at === "+") return { text, was: "", new_channel: f.channel.trim(), app: f.app };
  return f.at ? { text, was: "", channel: f.at } : { text, was: "" };
}
/** places is where a new bot can answer: the channels where only the main bot does, and the apps with one. */
export function places(l: BotInfo[]): { free: string[]; apps: string[] } {
  const all = l.flatMap((b) => b.channels.filter((c) => !c.error).map((c) => ({ ...c, bot: b.name })));
  return {
    free: all.filter((c) => c.bot === "smithy").map((c) => c.name),
    apps: [...new Set(all.map((c) => c.app))],
  };
}
