// One live connection per tab: the live channel's "events" topic (ADR 0018) replays everything
// from seq 0 (so the conversations rebuild on load) and resumes after the last seq on reconnect;
// /v1/state seeds the decisions. A picked server's socket goes through this daemon's proxy. Screens
// subscribe with useLive; the actions below call the sessions and decisions API.
import { useEffect, useState } from "preact/hooks";
import { api, liveURL } from "./auth";
import { transport } from "./transport";
import { get, getJSON, send } from "./client";
import { blank, type Ev, foldAll, seed, setNames, type Sess, type Store } from "./store";
import { setEffortRules } from "./parity";
import type { Setup } from "./setup";
import { pref } from "./prefs";
import { ready } from "./ready";

// synced is true once the backlog replay has landed: until then an empty list may only be unread.
export type Live = {
  store: Store;
  conn: "connecting" | "connected" | "reconnecting";
  error: string;
  setup: Setup | null;
  host: string;
  synced?: boolean;
};

let cur: Live = { store: blank(), conn: "connecting", error: "", setup: null, host: "" };
const subs = new Set<(l: Live) => void>();
let started = false;
let queued: Ev[] = [];
let frame = 0;
let hold = false;

function set(l: Live) {
  cur = l;
  subs.forEach((f) => f(cur));
}

function flush() {
  if (typeof cancelAnimationFrame === "function") cancelAnimationFrame(frame);
  clearTimeout(late);
  frame = 0;
  late = undefined;
  hold = false;
  const evs = queued;
  queued = [];
  set({ ...cur, store: foldAll(cur.store, evs), synced: cur.synced || !!evs.length });
}

// The backlog replays in batch frames, held until the subscribe reply says it has all arrived
// (synced), then rendered once: the lists never show the history's in-between states.
// A hidden page gets no frames: what changes its title or who works is folded once a second, and
// the words of an answer wait until you look or there are many.
let late: ReturnType<typeof setTimeout> | undefined;
function push(e: Ev, batch = false) {
  if (batch && !hold) {
    if (queued.length) flush();
    hold = true;
  }
  queued.push(e);
  if (hold) return;
  if (!frame)
    frame =
      typeof requestAnimationFrame === "function"
        ? requestAnimationFrame(flush)
        : (setTimeout(flush, 16) as unknown as number);
  if (typeof document === "object" && document.hidden && (e.kind !== "session_text" || queued.length > 2000))
    late ??= setTimeout(flush, 1000);
}

// watch runs f when the daemon says topic changed (a live topic, ADR 0018), a burst coalesced
// once the socket loads. It returns the stop function.
export type W = { t: string; f: () => void; off?: () => void };
const watches = new Set<W>();
let attach: ((w: W) => void) | undefined;
const use = (a: (w: W) => void) => watches.forEach((attach = a));

export function watch(t: string, f: () => void): () => void {
  const w: W = { t, f };
  watches.add(w);
  attach?.(w);
  return () => (watches.delete(w), w.off?.());
}

// sock is the open live socket, for a lazy screen's own topics; undefined until it loads.
export let sock: import("./socket").Socket | undefined;
const sockReady = ready<import("./socket").Socket>();
// withSock runs f with the live socket now or once it loads (the only transport, ADR 0018) and
// returns the stop function.
export const withSock = sockReady.use;

// socket streams the events over the live channel. It loads as its own chunk, off the first-load
// budget.
function socket() {
  const WS = transport().WebSocket;
  if (typeof WS !== "function") return set({ ...cur, error: "no WebSocket in this browser" });
  import("./socket").then(
    ({ connect, watcher }) => {
      // A drop that is back within 1.5s never shows "reconnecting".
      let lag: ReturnType<typeof setTimeout> | undefined;
      const s = (sock = connect(liveURL, {
        WS,
        onState: (up) => {
          clearTimeout(lag);
          // A history cut off half way comes whole again.
          if (hold) queued = [];
          hold = false;
          const to = () => set({ ...cur, conn: up ? "connected" : "reconnecting", error: up ? "" : "closed" });
          if (up) to();
          else lag = setTimeout(to, 1500);
        },
        onSynced: () => (flush(), set({ ...cur, synced: true })),
        onDown: () =>
          cur.conn === "connecting" && set({ ...cur, conn: "reconnecting", error: "cannot reach the live channel" }),
      }));
      use(watcher(s));
      sockReady.set(s);
      s.on("events", (m) => {
        if (m.method === "batch") (m.data as Ev[]).forEach((e) => push(e, true));
        else if (m.data) push(m.data as Ev);
      });
    },
    (e) => set({ ...cur, conn: "reconnecting", error: String(e) }),
  );
}

export async function loadSetup(): Promise<Setup | null> {
  const s = await getJSON<Setup>("/v1/setup").catch(() => null);
  if (s) {
    setEffortRules(s.effort);
    setNames(s.agents ?? []);
    set({ ...cur, setup: s });
  }
  return s;
}

export function start() {
  if (started) return;
  started = true;
  get("/v1/state")
    .then((st) => set({ ...cur, store: seed(cur.store, st.pending ?? []) }))
    .catch(() => {});
  loadSetup();
  socket();
}

export const live = () => cur;

export function useLive(): Live {
  const [l, s] = useState(cur);
  useEffect(() => {
    subs.add(s);
    s(cur);
    return () => void subs.delete(s);
  }, []);
  return l;
}

export const startSession = (
  b: { dir: string; message: string } & ({ agent: string; model: string; effort?: string } | { bot: string }),
): Promise<Sess> =>
  send<Sess>("POST", "/v1/sessions", b).then((s) => {
    if (pref("start", "")) void import("./starttask").then((m) => m.started(b.message));
    return s;
  });
/** arrived waits until a session just made is in the store, a moment at most: its page opens with it there. */
export const arrived = (id: string, ms = 1500) =>
  new Promise<void>((done) => {
    const see = (l: Live) => {
      if (!l.store.sessions[id]) return;
      end();
    };
    const end = () => (subs.delete(see), clearTimeout(t), done());
    const t = setTimeout(end, ms);
    subs.add(see);
    see(cur);
  });
export const sendMessage = (id: string, text: string) =>
  send("POST", `/v1/sessions/${encodeURIComponent(id)}/messages`, { text });
export const archiveSession = (id: string, archived: boolean) =>
  send("PUT", `/v1/sessions/${encodeURIComponent(id)}/archive`, { archived });
export const stopSession = (id: string) => send("POST", `/v1/sessions/${encodeURIComponent(id)}/stop`, {});

// decide answers a decision; the daemon keeps the first answer, so a 409 is not an error here.
export async function decide(id: string, answer: string): Promise<string> {
  const r = await api("/v1/decisions", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ id, answer }),
  });
  if (r.ok || r.status === 409) {
    set({
      ...cur,
      store: {
        ...cur.store,
        decisions: cur.store.decisions.map((d) => (d.id === id && d.answer == null ? { ...d, answer, by: "you" } : d)),
      },
    });
    return r.ok ? "" : "already answered";
  }
  const b = await r.json().catch(() => ({}));
  return (b as { error?: string }).error ?? "HTTP " + r.status;
}
