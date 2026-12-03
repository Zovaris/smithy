// One live connection per tab: the live channel's "events" topic (ADR 0018) replays everything
// from seq 0 (so the conversations rebuild on load) and resumes after the last seq on reconnect;
// /v1/state seeds the decisions. When the socket never opens (3 tries), when a picked server is
// proxied, or with ?transport=sse, /v1/events (SSE read with fetch) carries the same events. Screens subscribe with
// useLive; the actions below call the sessions and decisions API.
import { useEffect, useState } from "preact/hooks";
import { api, liveURL } from "./auth";
import { get, getJSON, send } from "./client";
import { apply, empty, type Ev, type Model } from "./model";
import { blank, fold, seed, setNames, type Sess, type Store } from "./store";
import { setEffortRules } from "./parity";
import type { Setup } from "./setup";

// synced is true once the backlog replay has landed: until then an empty list may only be unread.
export type Live = { store: Store; auto: Model; conn: "connecting" | "connected" | "reconnecting"; error: string; setup: Setup | null; host: string; synced?: boolean };

let cur: Live = { store: blank(), auto: empty(), conn: "connecting", error: "", setup: null, host: "" };
const subs = new Set<(l: Live) => void>();
let started = false;
let queued: Ev[] = [];
let frame = 0;
let hold: ReturnType<typeof setTimeout> | undefined;

function set(l: Live) {
  cur = l;
  subs.forEach((f) => f(cur));
}

function flush() {
  frame = 0;
  hold = undefined;
  const evs = queued;
  queued = [];
  const auto = evs.filter((e) => !e.kind.startsWith("session_")).reduce(apply, cur.auto);
  set({ ...cur, store: evs.reduce(fold, cur.store), auto, synced: true });
}

// The backlog replays in batch frames: they land as one render 80ms after the last batch, so the
// lists never show the history's in-between states (rows appearing, regrouping, moving).
function push(e: Ev, batch = false) {
  queued.push(e);
  if (batch || hold) return void (clearTimeout(hold), (hold = setTimeout(flush, 80)));
  if (!frame) frame = typeof requestAnimationFrame === "function" ? requestAnimationFrame(flush) : (setTimeout(flush, 16) as unknown as number);
}

// watch runs f when the daemon says topic changed (a live topic, ADR 0018); the transport that
// loads attaches it (socket.ts: on the topic, a burst coalesced; sse.ts: every 30 s). It returns
// the stop function.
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

// stream is the SSE fallback, loaded only when the socket is not used.
const stream = () => import("./sse").then((m) => (use(m.poll), m.stream(() => cur.store.last, push, (conn, error) => set({ ...cur, conn, error }))));

// sock is the open live socket, for a lazy screen's own topics; undefined on SSE.
export let sock: import("./socket").Socket | undefined;

// socket streams the events over the live channel; false when it is not to be used here. Both
// transports load as their own chunks, so neither counts against the first-load budget.
function socket(): boolean {
  const url = liveURL();
  if (!url || typeof WebSocket !== "function" || /[?&]transport=sse\b/.test(location.search)) return false;
  import("./socket").then(({ connect, watcher }) => {
    // A drop that is back within 1.5s never shows "reconnecting".
    let lag: ReturnType<typeof setTimeout> | undefined;
    const s = (sock = connect(url, {
      onState: (up) => {
        clearTimeout(lag);
        const to = () => set({ ...cur, conn: up ? "connected" : "reconnecting", error: up ? "" : "closed" });
        if (up) {
          to();
          setTimeout(() => void (cur.synced || hold || set({ ...cur, synced: true })), 300);
        } else lag = setTimeout(to, 1500);
      },
      onDown: () => {
        if (cur.conn !== "connecting") return;
        s.close();
        sock = undefined;
        stream();
      },
    }));
    use(watcher(s));
    s.on("events", (m) => {
      if (m.method === "batch") (m.data as Ev[]).forEach((e) => push(e, true));
      else if (m.data) push(m.data as Ev);
    });
  }, stream);
  return true;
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
  if (!socket()) stream();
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

export const startSession = (b: { agent: string; model: string; effort?: string; dir: string; message: string }): Promise<Sess> => send<Sess>("POST", "/v1/sessions", b);
export const sendMessage = (id: string, text: string) => send("POST", `/v1/sessions/${encodeURIComponent(id)}/messages`, { text });
export const archiveSession = (id: string, archived: boolean) => send("PUT", `/v1/sessions/${encodeURIComponent(id)}/archive`, { archived });
export const stopSession = (id: string) => send("POST", `/v1/sessions/${encodeURIComponent(id)}/stop`, {});

// decide answers a decision; the daemon keeps the first answer, so a 409 is not an error here.
export async function decide(id: string, answer: string): Promise<string> {
  const r = await api("/v1/decisions", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ id, answer }) });
  if (r.ok || r.status === 409) {
    set({ ...cur, store: { ...cur.store, decisions: cur.store.decisions.map((d) => (d.id === id && d.answer == null ? { ...d, answer, by: "you" } : d)) } });
    return r.ok ? "" : "already answered";
  }
  const b = await r.json().catch(() => ({}));
  return (b as { error?: string }).error ?? "HTTP " + r.status;
}
