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

// The faces of the last list, so the first picture of a bot is its own and not the one its name alone gives.
const FACES = "smithy.faces";
export type Faced = Pick<BotInfo, "name" | "face">;
export const facedBefore = (): Faced[] | null => {
  try {
    const l: unknown = JSON.parse(localStorage.getItem(FACES) ?? "null");
    return Array.isArray(l) ? l.filter((x) => typeof x?.name === "string") : null;
  } catch {
    return null;
  }
};
export const setBots = (list: BotList) => {
  try {
    localStorage.setItem(FACES, JSON.stringify(list.bots.map((b) => ({ name: b.name, face: b.face }))));
  } catch {
    // A private window: the faces wait for the list each time.
  }
  put({ list, error: "" });
};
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
/** ownWork says that a message was not written by a person: a routine, another session or its own wake-up sent it. */
export const ownWork = (by = ""): boolean => /^(wake$|routine:|session:)/.test(by);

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
/** asked is a message no person wrote without the words smithy puts around it for the agent that reads it. */
export function asked(by: string | undefined, text: string): string {
  const kind = (by ?? "").split(":")[0];
  if (kind === "routine") return text.split("\n\nThis is your routine ")[0];
  if (kind === "wake") return [...text.matchAll(/^- (.+)$/gm)].map((m) => m[1]).join("\n") || text;
  const m = kind === "session" && /<(question|answer|bus-message)\b[^>\n]*>\n([\s\S]*)\n<\/\1>/.exec(text);
  return m ? m[2].replaceAll(`<\\/${m[1]}`, `</${m[1]}`) : text;
}
/** newsOf is the conversations a bot has here with something nobody read, the newest first, and how much there is.
 * What it says in a chat app is read there. */
export function newsOf(b: BotNow, unread: Record<string, number>): { n: number; at?: Sess } {
  const l = b.talks.filter((s) => (s.channel === "web" || !s.channel) && !s.parent && unread[s.id]);
  return { n: l.reduce((n, s) => n + unread[s.id], 0), at: l[0] };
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

/** editBot is the page where a bot's file is written; without a name, a new one's. */
export const editBot = (name = "") => "#/newbot" + (name ? "/" + encodeURIComponent(name) : "");

/** botState is a bot's state word and the mark it takes. */
export function botState(b: BotInfo): { s: "needs_you" | "working" | "failed" | "idle"; word: string } {
  if (b.state === "off") return { s: "failed", word: "off" };
  if (b.state === "needs_you") return { s: "needs_you", word: "needs you" };
  return b.state === "working" ? { s: "working", word: "working" } : { s: "idle", word: "idle" };
}

/** botWakes is what makes a bot work by itself, in a few words: its one routine, or how many, else when it comes back. */
export function botWakes(b: BotNow, now = new Date()): string {
  const on = b.routines.filter((r) => r.enabled);
  if (on.length) return on.length === 1 ? on[0].every || on[0].name : on.length + " routines";
  const next = comesBack(b)[0];
  return next ? "back " + wakeWhen(next, now) : "";
}

/** The names a bot file takes, as the daemon checks them. */
export const BOT_NAME = /^[a-z0-9][a-z0-9_-]{0,31}$/;

/** Place is where a bot is to answer from now on: "" for nothing new, "+" for a new channel, else a channel there is. */
export type Place = { at: string; app: string; channel: string };
/** botEdit is what writes its file, was being the text it had, and gives it its channel. */
export function botEdit(text: string, was: string, p: Place): BotEdit {
  if (p.at === "+") return { text, was, new_channel: p.channel.trim(), app: p.app };
  return p.at ? { text, was, channel: p.at } : { text, was };
}
/** places is where a bot can be sent to answer: the channels where only the main bot does, and the apps with one. */
export function places(l: BotInfo[]): { free: string[]; apps: string[] } {
  const all = l.flatMap((b) => b.channels.filter((c) => !c.error).map((c) => ({ ...c, bot: b.name })));
  return {
    free: all.filter((c) => c.bot === "smithy").map((c) => c.name),
    apps: [...new Set(all.map((c) => c.app))],
  };
}
