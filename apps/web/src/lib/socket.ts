// The live channel's web client (ADR 0018): one WebSocket per tab, typed calls from the generated
// method table, topics with resume (the last seq and epoch per topic) and reconnect with jittered
// backoff. onDown runs after `tries` opens in a row fail, so the caller can say it is unreachable.
import type { LiveMsg, Methods } from "./api.gen";
import { DENIED_EVENT, transport, type Target } from "./transport";

export type Push = LiveMsg & { topic: string };
type Pending = [(r: unknown) => void, (e: Error) => void];

export type Socket = {
  call<M extends keyof Methods>(method: M, params: Methods[M]["params"]): Promise<Methods[M]["result"]>;
  on(topic: string, f: (m: Push) => void, replay?: boolean): () => void;
  close(): void;
  /** now tries to connect again at once instead of waiting for the next try. */
  now(): void;
};

// ticketURL is the live channel's URL on t with a one-use ticket (ADR 0022): a WebSocket cannot
// send headers, and a token in a URL would land in proxy logs. The ticket always comes from t's
// daemon, also for a picked server, whose socket goes through that daemon's proxy.
export async function ticketURL(t: Target, path: string): Promise<string> {
  const u = new URL(t.base + path, location.href);
  u.protocol = u.protocol == "https:" ? "wss:" : "ws:";
  if (t.token) {
    const r = await transport().fetch(t.base + "/v1/live/ticket", {
      method: "POST",
      headers: { Authorization: `Bearer ${t.token}`, "Content-Type": "application/json" },
      body: "{}",
    });
    if (r.status === 401) dispatchEvent(new Event(DENIED_EVENT));
    if (!r.ok) throw new Error(`live ticket: ${r.status}`);
    u.searchParams.set("ticket", ((await r.json()) as { ticket: string }).ticket);
  }
  return u.toString();
}

// last is the newest connection, for lazy chunks that add a topic to it (/btw).
export let last: Socket | undefined;

export function connect(
  url: string | (() => Promise<string>),
  o: {
    onState?: (up: boolean) => void;
    onDown?: () => void;
    onSynced?: () => void;
    tries?: number;
    WS?: typeof WebSocket;
  } = {},
): Socket {
  const WS = o.WS ?? WebSocket;
  const subs = new Map<string, Set<(m: Push) => void>>();
  const seq: Record<string, number> = {};
  const from: Record<string, string> = {};
  const wait = new Map<number, Pending>();
  let ws: WebSocket | null = null;
  let id = 0;
  let epoch = "";
  let fails = 0;
  let closed = false;
  let was = false;
  let tries = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;

  const send = (method: string, params: unknown) =>
    new Promise<unknown>((ok, no) => {
      if (ws?.readyState !== 1) return no(new Error("offline"));
      wait.set(++id, [ok, no]);
      ws.send(JSON.stringify({ id, method, params }));
    });
  // A topic goes on from the daemon it was last heard from: with the new daemon's epoch, one it has not
  // sent yet (the connection dropped first) would look up to date and keep what the old daemon said.
  const subscribe = (topics: string[]) => {
    const by: Record<string, string[]> = {};
    for (const t of topics) (by[from[t] ?? epoch] ??= []).push(t);
    return Promise.all(
      Object.entries(by).map(([epoch, topics]) =>
        send("subscribe", {
          topics,
          since: Object.fromEntries(topics.filter((t) => t in seq).map((t) => [t, seq[t]])),
          epoch,
          compact: true,
        }).catch(() => {}),
      ),
    );
  };

  const retry = (up: boolean) => {
    wait.forEach((p) => p[1](new Error("closed")));
    wait.clear();
    if (closed) return;
    if (up) o.onState?.(false);
    else if (++fails === (o.tries ?? 3)) o.onDown?.();
    // Once it has been up, the daemon is likely restarting: retry every 2s at most, not 10s.
    const d = Math.min(was ? 2000 : 10000, 500 * 2 ** Math.min(fails, 5));
    timer = setTimeout(open, d / 2 + Math.random() * (d / 2));
  };
  // url as a function gives a fresh one-use URL (a live ticket) for every open. Asking for it can take
  // long while the daemon is away: an answer that comes after a newer try began is left alone, or two
  // connections would live side by side.
  const open = () => {
    if (typeof url == "string") return start(url);
    const mine = ++tries;
    void url().then(
      (u) => mine === tries && start(u),
      () => mine === tries && retry(false),
    );
  };
  const start = (u: string) => {
    if (closed) return;
    const s = (ws = new WS(u));
    let up = false;
    s.onopen = () => {
      up = was = true;
      fails = 0;
      o.onState?.(true);
      // The subscribe reply comes after its backlog batches: from then on everything is live.
      // A connection lost before that has only part of it.
      void subscribe([...subs.keys()]).then(() => s.readyState === 1 && o.onSynced?.());
    };
    s.onmessage = (e) => {
      const m = JSON.parse(e.data as string) as LiveMsg;
      const p = m.id != null && wait.get(m.id);
      if (p) {
        wait.delete(m.id!);
        if (m.error) p[1](new Error(m.error.message));
        else p[0](m.result);
        return;
      }
      if (!m.topic) return;
      if (m.epoch) epoch = m.epoch;
      // One still on its way when its last listener left was heard by nobody: it is not counted as had.
      const to = subs.get(m.topic);
      if (!to) return;
      from[m.topic] = epoch;
      if (m.seq != null) seq[m.topic] = m.seq;
      to.forEach((f) => f(m as Push));
    };
    s.onclose = () => retry(up);
  };
  open();

  return (last = {
    call: (method, params) => send(method, params) as never,
    on(topic, f, replay = true) {
      let set = subs.get(topic);
      if (!set) {
        subs.set(topic, (set = new Set()));
        if (replay && !(topic in seq)) seq[topic] = 0;
        if (ws?.readyState === 1) void subscribe([topic]);
      }
      set.add(f);
      return () => {
        set.delete(f);
        if (set.size) return;
        subs.delete(topic);
        if (ws?.readyState === 1) send("unsubscribe", { topics: [topic] }).catch(() => {});
      };
    },
    now() {
      if (closed || (ws && ws.readyState < 2)) return;
      clearTimeout(timer);
      open();
    },
    close() {
      closed = true;
      clearTimeout(timer);
      ws?.close();
    },
  });
}

// watcher attaches a live.ts watch to its topic on s, live only, coalescing a burst into one call.
export const watcher = (s: Socket) => (w: { t: string; f: () => void; off?: () => void }) => {
  let k: ReturnType<typeof setTimeout>;
  const off = s.on(w.t, () => (clearTimeout(k), (k = setTimeout(w.f, 100))), false);
  w.off = () => (off(), clearTimeout(k));
};
