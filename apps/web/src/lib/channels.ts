import type { BotTokens, Channel, ChannelEdit, ChannelList, ChannelsSaved, ChatApp, ChatBot } from "./api.gen";
import { api } from "./auth";

export const APP: Record<string, string> = { telegram: "Telegram", slack: "Slack", discord: "Discord" };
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
    (APP[c.app] ?? c.app) + (c.bot && c.bot !== "default" ? ` (bot ${c.bot})` : ""),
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

/** A refused change: field is the form field it is about, "rev" when the settings changed meanwhile. */
export class FieldError extends Error {
  constructor(
    message: string,
    readonly field = "",
  ) {
    super(message);
  }
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const r = await api(path, {
    method,
    ...(body === undefined ? {} : { headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }),
  });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new FieldError(j.error || `HTTP ${r.status}`, j.field);
  return j;
}

const botPath = (app: string, bot: string) => `/v1/connect/bots/${encodeURIComponent(app)}/${encodeURIComponent(bot)}`;
export const saveChannel = (e: ChannelEdit) => call<ChannelsSaved>("POST", "/v1/connect/channels", e);
export const removeChannel = (rev: string, c: Channel) =>
  call<ChannelsSaved>("DELETE", "/v1/connect/channels", { rev, at: c.at, key: c.key });
export const saveBot = (app: string, bot: string, t: BotTokens) => call<ChannelsSaved>("PUT", botPath(app, bot), t);
export const removeBot = (b: ChatBot) => call<ChannelsSaved>("DELETE", botPath(b.app, b.name));

/** The bot choice that opens the fields of a new one. */
export const NEW_BOT = "+new";

/** The channel form as it is typed. was is the channel being edited, null for a new one. */
export type ChannelForm = {
  was: Channel | null;
  name: string;
  app: string;
  bot: string;
  botname: string;
  token: string;
  socket: string;
  channel: string;
  mode: string;
  trigger: string;
  project: string;
  users: string;
  kinds: string[];
  as: string;
  prompt: string;
};
export type FormField = Exclude<keyof ChannelForm, "was">;

export const appOf = (l: ChannelList, name: string): ChatApp =>
  l.apps.find((a) => a.name === name) ?? { name, label: APP[name] ?? name, channel: "", users: "", token: "" };

/** The app's bots; an app with none starts with its default one. */
export const botsOf = (l: ChannelList, app: string): string[] => {
  const names = l.bots.filter((b) => b.app === app).map((b) => b.name);
  return names.length ? names : ["default"];
};

export function formOf(l: ChannelList, c: Channel | null): ChannelForm {
  const app = c?.app ?? l.bots[0]?.app ?? "telegram";
  return {
    was: c,
    name: c?.name ?? "",
    app,
    bot: c?.bot || botsOf(l, app)[0],
    botname: "",
    token: "",
    socket: "",
    channel: c?.channel ?? "",
    mode: c?.mode ?? "chat",
    trigger: c?.trigger || "all",
    project: c?.project ?? "",
    users: c?.users.join(", ") ?? "",
    kinds: c?.kinds ?? [],
    as: c?.as ?? "",
    prompt: c?.prompt ?? "",
  };
}

/** A change of the form with what hangs on it: another app has other bots, each mode its usual trigger. */
export function change(l: ChannelList, f: ChannelForm, p: Partial<ChannelForm>): ChannelForm {
  const n = { ...f, ...p };
  if (p.app && p.app !== f.app) n.bot = botsOf(l, p.app)[0];
  if (n.app !== f.app || n.bot !== f.bot) n.token = n.socket = "";
  if (p.mode && p.mode !== f.mode) n.trigger = p.mode === "ideas" ? "tag" : "all";
  return n;
}

/** Whether the chosen bot has no token yet; a default one may have it from the environment. */
export function needsToken(l: ChannelList, f: ChannelForm): boolean {
  const b = l.bots.find((b) => b.app === f.app && b.name === f.bot);
  return !b || /^no /.test(b.error ?? "");
}

/** The fields the chosen app, bot and mode use, in the form's order. */
export function fieldsOf(l: ChannelList, f: ChannelForm): FormField[] {
  const socket = !!appOf(l, f.app).socket;
  const out: (FormField | false)[] = [
    "name",
    !f.was && "app",
    "bot",
    f.bot === NEW_BOT && "botname",
    needsToken(l, f) && "token",
    needsToken(l, f) && socket && "socket",
    "channel",
    "mode",
    f.mode !== "notify" && "trigger",
    f.mode !== "notify" && "project",
    "users",
    "kinds",
    f.mode === "chat" && "as",
    f.mode === "chat" && "prompt",
  ];
  return out.filter((x): x is FormField => !!x);
}

/** What a save sends: the bot's tokens first when it needs them, then the channel. */
export function editOf(l: ChannelList, f: ChannelForm): { bot?: BotTokens; name: string; edit: ChannelEdit } {
  const has = new Set(fieldsOf(l, f));
  const v = (k: FormField) => (has.has(k) ? String(f[k]).trim() : "");
  const bot = f.bot === NEW_BOT ? v("botname") : f.bot;
  if (!bot) throw new FieldError("the bot needs a name", "botname");
  if (f.bot === NEW_BOT && l.bots.some((b) => b.app === f.app && b.name === bot))
    throw new FieldError("there is a bot with this name already: choose it above", "botname");
  // The entry may have moved in the list since the form opened.
  const now = f.was && l.channels.find((c) => c.key === f.was!.key);
  if (f.was && !now) throw new FieldError("This channel was removed meanwhile.");
  return {
    bot: has.has("token") ? { token: f.token.trim(), socket: v("socket") } : undefined,
    name: bot,
    edit: {
      rev: l.rev,
      at: now ? now.at : -1,
      key: now ? now.key : "",
      channel: {
        key: "",
        at: -1,
        name: v("name"),
        app: f.app,
        bot,
        channel: v("channel"),
        mode: f.mode,
        trigger: v("trigger"),
        project: v("project"),
        users: f.users.split(/[\s,]+/).filter(Boolean),
        kinds: f.kinds,
        as: v("as"),
        prompt: v("prompt"),
      },
    },
  };
}

/** What removing a channel does, for its confirmation. */
export const removal = (c: Channel) =>
  "smithy stops posting and listening there. Messages and sessions stay." +
  (c.older?.length ? ` It also removes the setting ${c.older.join(" and ")}, which names the same place.` : "");
