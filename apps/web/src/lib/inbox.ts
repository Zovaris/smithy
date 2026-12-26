// The inbox: what the daemon told you (GET /v1/notices), newest first, with this device's read
// marks. The daemon's inbox connector keeps the same note that drives the push; a new one here
// also shows as a toast.
import { ago } from "./store";

export type Notice = {
  id: number;
  time: string;
  kind: string;
  server?: string;
  session?: string;
  title: string;
  text?: string;
  url?: string;
  decision?: string;
  answered?: string;
  read?: boolean;
};
export type NoticeList = { notices: Notice[]; unread: number };

type Tone = "neutral" | "accent" | "success" | "warning" | "danger";
export type Entry = { id: string; title: string; description?: string; time: string; unread: boolean; tone: Tone };

const TONE: Record<string, Tone> = {
  decision: "warning",
  pr_ready: "accent",
  blocked: "warning",
  session_done: "success",
  pr_merged: "success",
  spec_written: "accent",
  session_failed: "danger",
  ci_red: "danger",
  orchestrator_failed: "danger",
  serve_down: "danger",
  stuck: "danger",
  spec_failed: "danger",
};

export const tone = (kind: string): Tone => TONE[kind] ?? "neutral";

// tagged reports whether any notice came from a saved server: then every row names its server.
export const tagged = (ns: Notice[]) => ns.some((n) => !!n.server);

// rows are the notices as the panel's entries.
export function rows(ns: Notice[], now = Date.now()): Entry[] {
  const tag = tagged(ns);
  return ns.map((n) => {
    const where = tag ? (n.server || "this machine") + " · " : "";
    const desc = n.answered ? "Answered: " + n.answered : n.text?.split("\n")[0];
    return {
      id: String(n.id),
      title: n.title,
      description: desc || undefined,
      time: where + ago(n.time, now),
      unread: !n.read,
      tone: tone(n.kind),
    };
  });
}

// target is where opening a notice lands: its session, else the decisions page for a decision;
// a notice from a saved server switches this tab to that server first. null: nowhere to go.
export function target(n: Notice, known: (id: string) => boolean): { server: string; hash: string } | null {
  const server = n.server ?? "";
  if (n.session && (server || known(n.session))) return { server, hash: "#/s/" + encodeURIComponent(n.session) };
  if (n.decision) return { server, hash: "#/decisions" };
  return null;
}

// link is the page a notice with nowhere to go in smithy opens: a new issue. Only https.
export const link = (n: Notice): string => (n.url?.startsWith("https://") ? n.url : "");

// fresh is the unread notices newer than seen (the newest id already shown), oldest first, for
// toasts; seen < 0 is the first load, which toasts nothing.
export function fresh(ns: Notice[], seen: number): Notice[] {
  if (seen < 0) return [];
  return ns.filter((n) => n.id > seen && !n.read).reverse();
}

/** unreadBy counts what was said and nobody read, by session. A question is not counted: it has a mark of its own. */
export function unreadBy(ns: Notice[]): Record<string, number> {
  const by: Record<string, number> = {};
  for (const n of ns)
    if (!n.read && !n.server && n.session && n.kind !== "decision") by[n.session] = (by[n.session] ?? 0) + 1;
  return by;
}

// watching reports whether n is about the session on screen, in a focused, visible window: then
// it is not news, so it is marked read without a toast or a native notification.
export function watching(n: Notice, hash: string, focused: boolean): boolean {
  return focused && !n.server && !!n.session && hash === "#/s/" + encodeURIComponent(n.session);
}
