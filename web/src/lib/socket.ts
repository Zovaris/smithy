// The live channel's web client (ADR 0018): one WebSocket per tab, typed calls from the generated
// method table, topics with resume (the last seq and epoch per topic) and reconnect with jittered
// backoff. onDown runs after `tries` opens in a row fail, so the caller can say it is unreachable.
import type { LiveMsg, Methods } from "./api.gen";

export type Push = LiveMsg & { topic: string };
type Pending = [(r: unknown) => void, (e: Error) => void];

export type Socket = {
  call<M extends keyof Methods>(method: M, params: Methods[M]["params"]): Promise<Methods[M]["result"]>;
  on(topic: string, f: (m: Push) => void, replay?: boolean): () => void;
  close(): void;
};

// last is the newest connection, for lazy chunks that add a topic to it (/btw).
export let last: Socket | undefined;

export function connect(url: string, o: { onState?: (up: boolean) => void; onDown?: () => void; onSynced?: () => void; tries?: number; WS?: typeof WebSocket } = {}): Socket {
  const WS = o.WS ?? WebSocket;
  const subs = new Map<string, Set<(m: Push) => void>>();
  const seq: Record<string, number> = {};
  const wait = new Map<number, Pending>();
  let ws: WebSocket | null = null;
  let id = 0;
  let epoch = "";
  let fails = 0;
  let closed = false;
  let was = false;
  let timer: ReturnType<typeof setTimeout> | undefined;

  const send = (method: string, params: unknown) =>
    new Promise<unknown>((ok, no) => {
      if (ws?.readyState !== 1) return no(new Error("offline"));
      wait.set(++id, [ok, no]);
      ws.send(JSON.stringify({ id, method, params }));
    });
  const subscribe = (topics: string[]) =>
    topics.length && send("subscribe", { topics, since: Object.fromEntries(topics.filter((t) => t in seq).map((t) => [t, seq[t]])), epoch }).catch(() => {});

  const open = () => {
    const s = (ws = new WS(url));
    let up = false;
    s.onopen = () => {
      up = was = true;
      fails = 0;
      o.onState?.(true);
      // The subscribe reply comes after its backlog batches: from then on everything is live.
      Promise.resolve(subscribe([...subs.keys()])).then(() => o.onSynced?.());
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
      if (m.seq != null) seq[m.topic] = m.seq;
      subs.get(m.topic)?.forEach((f) => f(m as Push));
    };
    s.onclose = () => {
      wait.forEach((p) => p[1](new Error("closed")));
      wait.clear();
      if (closed) return;
      if (up) o.onState?.(false);
      else if (++fails === (o.tries ?? 3)) o.onDown?.();
      // Once it has been up, the daemon is likely restarting: retry every 2s at most, not 10s.
      const d = Math.min(was ? 2000 : 10000, 500 * 2 ** Math.min(fails, 5));
      timer = setTimeout(open, d / 2 + Math.random() * (d / 2));
    };
  };
  open();

  return (last = {
    call: (method, params) => send(method, params) as never,
    on(topic, f, replay = true) {
      let set = subs.get(topic);
      if (!set) {
        subs.set(topic, (set = new Set()));
        if (replay && !(topic in seq)) seq[topic] = 0;
        if (ws?.readyState === 1) subscribe([topic]);
      }
      set.add(f);
      return () => {
        set.delete(f);
        if (set.size) return;
        subs.delete(topic);
        if (ws?.readyState === 1) send("unsubscribe", { topics: [topic] }).catch(() => {});
      };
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
