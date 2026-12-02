// /btw <question>: a side question about the open session, answered by a cheap model from a
// snapshot while the turn goes on. The answer comes over the live channel's "btw" topic (or the
// reply itself on the SSE fallback) into a side sheet; it reaches the session only on "Add to
// session". Its own chunk, loaded on first use, so the first load does not grow.
import { render } from "preact";
import { useEffect, useState } from "preact/hooks";
import { Button } from "@zovaris/sephiro/button";
import { Drawer } from "@zovaris/sephiro/drawer";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/drawer.css";
import type { BtwAnswer } from "../../lib/api.gen";
import { postJSON } from "../../lib/client";
import { sendMessage } from "../../lib/live";
import { Md } from "../../components/md";
import "./btw.css";

type Topic = { on(topic: string, f: (m: { data?: unknown }) => void): () => void };

// ask posts the question and resolves with its answer: from the topic when a live socket is up
// (subscribed first, so an answer that beats the reply is kept), else from a waiting reply.
export async function ask(id: string, q: string, sock: Topic | undefined, post: (path: string, body: unknown) => Promise<BtwAnswer>): Promise<BtwAnswer> {
  const path = "/v1/sessions/" + encodeURIComponent(id) + "/btw";
  if (!sock) return post(path, { question: q, wait: true });
  const got = new Map<string, BtwAnswer>();
  let want = "", done: (a: BtwAnswer) => void = () => {};
  const answer = new Promise<BtwAnswer>((ok) => (done = ok));
  const off = sock.on("btw", (m) => {
    const a = m.data as BtwAnswer | undefined;
    if (!a?.id) return;
    if (a.id === want) done(a);
    else got.set(a.id, a);
  });
  try {
    want = (await post(path, { question: q })).id;
    const early = got.get(want);
    return early ?? (await answer);
  } finally {
    off();
  }
}

// addText is the message "Add to session" sends: the question and its answer.
export const addText = (a: BtwAnswer) => "Side question: " + a.question + "\n\nAnswer (" + (a.model || "a quick side model") + "): " + a.answer;

function Sheet({ id, q, onClose }: { id: string; q: string; onClose: () => void }) {
  const [a, setA] = useState<BtwAnswer | null>(null);
  const [err, setErr] = useState("");
  useEffect(() => {
    import("../../lib/socket")
      .then((s) => ask(id, q, s.last, postJSON))
      .then((x) => (x.error ? setErr(x.error) : setA(x)), (e) => setErr(String((e as Error).message ?? e)));
  }, []);
  const add = () => a && sendMessage(id, addText(a)).then(onClose, (e) => setErr(String((e as Error).message ?? e)));
  return (
    <Drawer open onClose={onClose} side="right" size="sm" title="By the way" description={q} className="btw"
      footer={<>
        <Button variant="quiet" size="sm" onClick={onClose}>Dismiss</Button>
        <Button variant="primary" size="sm" disabled={!a} onClick={add}>Add to session</Button>
      </>}>
      {err ? <p class="btw-err">{err}</p> : a ? (
        <>
          <div class="btw-a"><Md text={a.answer || "(no answer)"} /></div>
          <p class="btw-meta">{(a.model || "side model") + (a.cost_usd != null ? " · $" + a.cost_usd.toFixed(4) : "") + " · not in the session's context"}</p>
        </>
      ) : <p class="btw-wait">Thinking… the turn goes on meanwhile.</p>}
    </Drawer>
  );
}

let host: HTMLElement | null = null;

// open shows the sheet for a new question, replacing any open one.
export function open(id: string, q: string) {
  if (!host) document.body.appendChild((host = document.createElement("div")));
  const el = host;
  const close = () => render(null, el);
  render(null, el);
  render(<Sheet key={Date.now()} id={id} q={q} onClose={close} />, el);
}
