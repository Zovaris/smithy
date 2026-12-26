// /btw: a question on the side about the open session, answered by a quick model from what it knows
// now, while the turn goes on. Nothing of it reaches the chat unless you add it.
import { render } from "preact";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { Btn, I } from "../../kit/kit";
import { enter } from "../../kit/move";
import type { BtwAnswer, BtwTurn } from "../../lib/api.gen";
import { postJSON } from "../../lib/client";
import { route } from "../../lib/router";
import { sendMessage, withSock } from "../../lib/live";
import { Md } from "../../components/md";
import "./btw.css";

type Topic = { on(topic: string, f: (m: { data?: unknown }) => void): () => void };

// The daemon gives up on a side question after three minutes. Past this its answer was lost, with a daemon
// that stopped or a connection that was down when it came: the topic keeps none.
const LOST = 4 * 60_000;

// ask posts the question and resolves with its answer from the live topic (subscribed first, so
// an answer that beats the reply is kept).
export async function ask(
  id: string,
  q: string,
  turns: BtwTurn[],
  sock: Topic,
  post: (path: string, body: unknown) => Promise<BtwAnswer>,
): Promise<BtwAnswer> {
  const path = "/v1/sessions/" + encodeURIComponent(id) + "/btw";
  const th = turns.length ? { thread: turns } : {};
  const got = new Map<string, BtwAnswer>();
  let want = "",
    done: (a: BtwAnswer) => void = () => {},
    timer: ReturnType<typeof setTimeout> | undefined;
  const answer = new Promise<BtwAnswer>((ok) => (done = ok));
  const off = sock.on("btw", (m) => {
    const a = m.data as BtwAnswer | undefined;
    if (!a?.id) return;
    if (a.id === want) done(a);
    else got.set(a.id, a);
  });
  try {
    want = (await post(path, { question: q, ...th })).id;
    const early = got.get(want);
    if (early) return early;
    const lost = new Promise<never>((_, no) => {
      timer = setTimeout(() => no(new Error("The answer did not arrive. Ask again.")), LOST);
    });
    return await Promise.race([answer, lost]);
  } finally {
    clearTimeout(timer);
    off();
  }
}

// addText is the message "Add to session" sends: the question and its answer.
export const addText = (a: BtwAnswer) =>
  "Side question: " + a.question + "\n\nAnswer (" + (a.model || "a quick side model") + "): " + a.answer;

// Item is one question in the pane.
export type Item = { key: number; id: string; q: string; a?: BtwAnswer; err?: string; added?: boolean };

const KEEP = 24;

// thread is what a follow-up carries: the answered pairs, oldest first.
export const thread = (l: Item[]): BtwTurn[] =>
  l.flatMap((x) => (x.a && !x.err ? [{ question: x.q, answer: x.a.answer ?? "" }] : []));

export const push = (l: Item[], it: Item) => [...l, it].slice(-KEEP);
export const settle = (l: Item[], key: number, p: Partial<Item>) => l.map((x) => (x.key === key ? { ...x, ...p } : x));
export const drop = (l: Item[], key: number) => l.filter((x) => x.key !== key);

let items: Item[] = [];
let seq = 0;
let host: HTMLElement | null = null;

// inSession is whether the hash shows session id: the pane belongs to it and shows nowhere else.
export const inSession = (hash: string, id: string) => {
  const v = route(hash);
  return v.name === "session" && v.id === id;
};

function set(l: Item[]) {
  items = l;
  const on = l.length > 0 && inSession(location.hash, l[0].id);
  if (host) render(on ? <Pane items={l} /> : null, host);
}

function Card({ it }: { it: Item }) {
  const add = () =>
    it.a &&
    sendMessage(it.id, addText(it.a)).then(
      () => set(settle(items, it.key, { added: true })),
      (e) => set(settle(items, it.key, { err: String((e as Error).message ?? e) })),
    );
  return (
    <section aria-busy={!it.a && !it.err}>
      <b>{it.q}</b>
      {it.err ? (
        <p class="btw-err">{it.err}</p>
      ) : it.a ? (
        <>
          <Md text={it.a.answer || "It said nothing."} />
          <p class="t3">
            {[it.a.model || "A quick model", it.a.cost_usd != null && "$" + it.a.cost_usd.toFixed(4)]
              .filter(Boolean)
              .join(", ")}
          </p>
        </>
      ) : (
        <p class="shim">Thinking, while the chat goes on</p>
      )}
      <div>
        {it.a && !it.err && (
          <Btn s i={it.added ? "check" : "plus"} off={it.added} on={add}>
            {it.added ? "In the chat" : "Add to the chat"}
          </Btn>
        )}
        <Btn s k="g" i="x" label="Remove it" on={() => set(drop(items, it.key))} />
      </div>
    </section>
  );
}

function Pane({ items }: { items: Item[] }) {
  const r = useRef<HTMLElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const n = items.length;
  useLayoutEffect(() => enter(r.current, 22, 0, 0, 280), []);
  useEffect(() => {
    list.current?.scrollTo({ top: list.current.scrollHeight });
  }, [n]);
  const [q, setQ] = useState("");
  const send = (e: Event) => {
    e.preventDefault();
    const t = q.trim();
    if (!t || !items.length) return;
    setQ("");
    open(items[0].id, t);
  };
  const back = () => document.querySelector<HTMLTextAreaElement>(".comp textarea")?.focus();
  return (
    <aside class="btw" ref={r} aria-label="On the side" onKeyDown={(e) => e.key === "Escape" && back()}>
      <div class="ph">
        <b>On the side</b>
        <span class="sp" />
        <Btn s k="g" i="x" label="Close" on={() => set([])} />
      </div>
      <div class="btw-l" ref={list} aria-live="polite">
        {items.map((it) => (
          <Card key={it.key} it={it} />
        ))}
      </div>
      <form onSubmit={send}>
        <input
          aria-label="Ask something else on the side"
          placeholder="Ask something else"
          value={q}
          maxLength={2048}
          onInput={(e) => setQ(e.currentTarget.value)}
        />
        <button type="submit" class="btn sm sq p" aria-label="Ask" disabled={!q.trim()}>
          <I n="up" z={15} />
        </button>
      </form>
    </aside>
  );
}

// open adds a question to the thread, opening the pane beside the chat if it is closed; a
// question about another session starts a new thread.
export function open(id: string, q: string) {
  if (!host) {
    document.body.appendChild((host = document.createElement("div")));
    addEventListener("hashchange", () => set(items));
  }
  const key = ++seq;
  const prev = items.length && items[0].id !== id ? [] : items;
  const turns = thread(prev);
  set(push(prev, { key, id, q }));
  new Promise<Topic>((ok) => withSock((s) => (ok(s), () => {})))
    .then((s) => ask(id, q, turns, s, postJSON))
    .then(
      (a) => set(settle(items, key, a.error ? { err: a.error } : { a })),
      (e) => set(settle(items, key, { err: String((e as Error).message ?? e) })),
    );
}
