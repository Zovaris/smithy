// /btw <question>: a side thread about the open session, answered by btw.model from a snapshot
// while the turn goes on. Each answer comes over the live channel's "btw" topic into a side pane that never blocks the chat: no backdrop, the
// composer keeps working. The pane's own input asks follow-ups with the thread's earlier pairs. A
// pair reaches the session only on its "Add to session". Its own chunk, loaded on first use, so
// the first load does not grow.
import { render } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import { Button } from "@zovaris/sephiro/button";
import "@zovaris/sephiro/css/button.css";
import type { BtwAnswer, BtwTurn } from "../../lib/api.gen";
import { postJSON } from "../../lib/client";
import { route } from "../../lib/router";
import { sendMessage, withSock } from "../../lib/live";
import { Md } from "../../components/md";
import "./btw.css";

type Topic = { on(topic: string, f: (m: { data?: unknown }) => void): () => void };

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
    done: (a: BtwAnswer) => void = () => {};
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
    return early ?? (await answer);
  } finally {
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
  document.documentElement.classList.toggle("btw-on", on);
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
    <section class="btw-item" aria-busy={!it.a && !it.err}>
      <p class="btw-q">{it.q}</p>
      {it.err ? (
        <p class="btw-err">{it.err}</p>
      ) : it.a ? (
        <>
          <div class="btw-a">
            <Md text={it.a.answer || "(no answer)"} />
          </div>
          <p class="btw-meta">
            {(it.a.model || "side model") +
              (it.a.cost_usd != null ? " · $" + it.a.cost_usd.toFixed(4) : "") +
              (it.added ? " · added to the session" : " · not in the session's context")}
          </p>
        </>
      ) : (
        <p class="btw-wait">Thinking… the turn goes on meanwhile.</p>
      )}
      <div class="btw-acts">
        <Button variant="quiet" size="sm" onClick={() => set(drop(items, it.key))}>
          Dismiss
        </Button>
        {!it.err && (
          <Button variant="primary" size="sm" disabled={!it.a || it.added} onClick={add}>
            {it.added ? "Added" : "Add to session"}
          </Button>
        )}
      </div>
    </section>
  );
}

function Pane({ items }: { items: Item[] }) {
  const list = useRef<HTMLDivElement>(null);
  const n = items.length;
  useEffect(() => {
    const el = list.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [n]);
  const [q, setQ] = useState("");
  const send = (e: Event) => {
    e.preventDefault();
    const t = q.trim();
    if (!t || !items.length) return;
    setQ("");
    open(items[0].id, t);
  };
  const back = () => document.querySelector<HTMLTextAreaElement>(".composer-wrap textarea")?.focus();
  return (
    <aside class="btw" aria-label="By the way" onKeyDown={(e) => e.key === "Escape" && back()}>
      <header class="btw-head">
        <h2>By the way</h2>
        <Button variant="quiet" size="sm" onClick={() => set([])}>
          Close
        </Button>
      </header>
      <div class="btw-list" ref={list} aria-live="polite">
        {items.map((it) => (
          <Card key={it.key} it={it} />
        ))}
      </div>
      <form class="btw-ask" onSubmit={send}>
        <label class="sr" for="btw-in">
          Follow-up question
        </label>
        <textarea
          id="btw-in"
          rows={1}
          placeholder="Ask a follow-up"
          value={q}
          maxLength={2048}
          onInput={(e) => setQ(e.currentTarget.value)}
          onKeyDown={(e) => e.key === "Enter" && !e.shiftKey && !e.isComposing && send(e)}
        />
        <Button variant="primary" size="sm" type="submit" disabled={!q.trim()}>
          Ask
        </Button>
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
