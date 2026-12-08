import { Badge } from "@zovaris/sephiro/badge";
import { Button } from "@zovaris/sephiro/button";
import { Input } from "@zovaris/sephiro/input";
import { Kbd } from "@zovaris/sephiro/kbd";
import { Notice } from "@zovaris/sephiro/notice";
import "@zovaris/sephiro/css/badge.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/input.css";
import "@zovaris/sephiro/css/kbd.css";
import "@zovaris/sephiro/css/notice.css";
import { useState } from "preact/hooks";
import { decide } from "../lib/live";
import { isSample, kindOf, picks, primary, type Dec } from "../lib/store";
import { label, split, St } from "./ui";
import "../enter.css";

// Decision is the question card: numbered options (a click or its number answers; on a
// multi-select question they toggle and Send answers), and a free-text "Other" when the asker takes one. The daemon keeps
// the first answer from any client, so a late click reads "already answered".
export default function Decision({ d }: { d: Dec }) {
  const [busy, setBusy] = useState("");
  const [err, setErr] = useState("");
  const [picked, setPicked] = useState<Set<number>>(new Set());
  const [text, setText] = useState("");
  const { title, code } = split(d.question);
  const sample = isSample(d) && <Badge size="sm" title="Pinned by /ask or the demo to show how decisions look">sample</Badge>;
  if (d.answer != null)
    return (
      <div class="decide done" role="group" aria-label={d.question}>
        <div class="hd">
          <St s="idle" word="answered" />
          <span class="t3">{kindOf(d)}</span>
          {sample}
        </div>
        <span class="t2">{code ? <code>{code}</code> : d.question}</span>
        <span>Answered: <b>{label(d.answer)}</b>{d.by ? <span class="t3"> · by {d.by}</span> : null}</span>
      </div>
    );
  const go = async (a: string) => {
    if (!a.trim()) return;
    setBusy(a);
    setErr(await decide(d.id, a.trim()).catch((e) => String(e)));
    setBusy("");
  };
  const p = primary(d);
  const opts = d.multi ? d.options : [p, ...d.options.filter((o) => o !== p)];
  const toggle = (i: number) => setPicked((s) => {
      const n = new Set(s);
      if (!n.delete(i)) n.add(i);
      return n;
    });
  const key = (e: KeyboardEvent) => {
    if ((e.target as HTMLElement).tagName === "INPUT" || e.metaKey || e.ctrlKey || e.altKey) return;
    const i = Number(e.key) - 1;
    if (!Number.isInteger(i) || i < 0 || i >= opts.length) return;
    e.preventDefault();
    if (d.multi) toggle(i);
    else go(opts[i]);
  };
  return (
    <div class="decide" role="group" aria-label={d.question} data-decision={d.id} tabIndex={-1} onKeyDown={key}>
      <div class="hd">
        <St s="needs_you" word="waiting on you" />
        <span class="t3">{kindOf(d)}{d.multi ? " · pick any" : ""}</span>
        {sample}
      </div>
      <h3>{title}</h3>
      {code && <pre>{code}</pre>}
      <div class="btns">
        {opts.map((o, i) => (
          d.multi ? (
            <Button className={picked.has(i) ? "on" : undefined} aria-pressed={picked.has(i)} disabled={!!busy} onClick={() => toggle(i)}>
              <Kbd keys={String(i + 1)} variant="ghost" />{label(o)}
            </Button>
          ) : (
            <Button variant={o === p ? "primary" : o === "deny" ? "danger" : "secondary"} loading={busy === o} disabled={!!busy && busy !== o} onClick={() => go(o)} data-primary={o === p ? "" : undefined}>
              <Kbd keys={String(i + 1)} variant="ghost" />{label(o)}
            </Button>
          )
        ))}
        {d.multi && (
          <Button variant="primary" disabled={!!busy || !picked.size} onClick={() => go(picks(d.options, picked))}>
            Send<Kbd keys="↵" variant="ghost" />
          </Button>
        )}
      </div>
      {d.other && (
        <form class="other" onSubmit={(e) => { e.preventDefault(); go(text); }}>
          <Input size="sm" aria-label="Other answer" placeholder="Other: your own answer" value={text} onInput={(e) => setText((e.target as HTMLInputElement).value)} disabled={!!busy} />
          <Button size="sm" type="submit" disabled={!!busy || !text.trim()}>Answer</Button>
        </form>
      )}
      {err && <Notice variant="danger">{err}</Notice>}
    </div>
  );
}
