// AskPanel is the one surface for asks and decisions (V2b): a slim panel on the composer's top
// edge, the composer's width. Its head is a state square, the question and Skip (Esc); then 32px
// option rows, each a number badge, the label and its description on the right, and last
// "Other…", which hands the answer to the composer's text box. Focus fills the row and turns the
// badge ember. An option with a preview opens a peek beside it while focused or hovered. A
// stepped ask shows progress squares and "2/3" with the answered steps as "✓ question · answer"
// lines; a permission shows its command and the verbs as options. A single choice answers at
// once. Keys: 1-9, ↑↓, Enter, Esc. The same panel stands alone on Decisions, where "Other…" opens
// a text box of its own and the keys go to one panel at a time, and over /chill.
import { useEffect, useRef, useState } from "preact/hooks";
import { denyOnly, hasPreview, joinAnswers, option, step } from "../lib/askview";
import { isAsk } from "../lib/chill";
import { decide, useLive } from "../lib/live";
import { origin, originLabel } from "../lib/origin";
import { href } from "../lib/router";
import type { Dec } from "../lib/store";
import { label, split } from "./ui";
import Preview from "./askpreview";
import "./askpanel.css";

type P = {
  d: Dec;
  here?: string;
  // solo stands alone (Decisions); glass sits over /chill; else it is the composer's top.
  solo?: boolean;
  glass?: boolean;
  onSkip?: () => void;
  // onOther moves to the free answer (the composer's text box); typed hands the panel the
  // function that sends what was typed there.
  onOther?: () => void;
  typed?: (send: ((t: string) => void) | null) => void;
};

export default function AskPanel({ d: whole, here, solo, glass, onSkip, onOther, typed }: P) {
  const store = useLive().store;
  const qs = whole.questions && whole.questions.length > 1 ? whole.questions : null;
  const [at, setAt] = useState(0);
  const [steps, setSteps] = useState<string[]>([]);
  const secret = whole.id.startsWith("secret:");
  const d = denyOnly(step(whole, at));
  const ask = isAsk(d);
  const from = origin(d, store.sessions, here);
  const { title, code } = split(d.question);
  const n = d.options.length;
  const [cur, setCur] = useState(0);
  const [hover, setHover] = useState(-1);
  const [picked, setPicked] = useState<number[]>([]);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [free, setFree] = useState(false);
  const root = useRef<HTMLElement>(null);
  // A call with a stored key takes only its options, and so does an idea's plan at its last change.
  const other = ask || whole.other || (!!onOther && !secret && !whole.id.startsWith("intake:"));
  const last = other ? n : n - 1;
  // A plan's question is its title and then what decides the yes.
  const [head, ...lines] = whole.detail ? title.split("\n") : [title];
  const box = !onOther && other && (free || !n);

  const send = async (a: string) => {
    if (!a.trim() || busy) return;
    if (qs) {
      const all = [...steps, a];
      setSteps(all);
      setCur(0);
      setPicked([]);
      if (all.length < qs.length) return setAt(at + 1);
      a = joinAnswers(qs, all);
    }
    setBusy(true);
    setErr(await decide(whole.id, a).catch((e) => String(e)));
    setBusy(false);
  };
  const pick = (i: number) => {
    if (i === n) return onOther ? onOther() : setFree(true);
    if (!d.multi) return send(d.options[i]);
    setPicked((p) => (p.includes(i) ? p.filter((x) => x !== i) : [...p, i]));
  };
  // skip passes over the open question: a stepped ask records "skipped" and goes on.
  const skip = () => {
    if (!qs) return onSkip?.();
    const all = [...steps, ""];
    setSteps(all);
    setCur(0);
    if (all.length < qs.length) setAt(at + 1);
    else void decide(whole.id, joinAnswers(qs, all));
  };
  useEffect(() => {
    typed?.(secret ? null : (t) => void send(t));
    return () => typed?.(null);
  });
  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement;
      const inside = !!root.current?.contains(el);
      if (el.closest("input, textarea, [contenteditable], summary, .plan")) return;
      if (solo && !inside && (el.closest(".askp") ?? document.querySelector(".askp")) !== root.current) return;
      if (e.metaKey || e.ctrlKey || e.altKey) return;
      const k = Number(e.key);
      if (e.key === "Escape") skip();
      else if (e.key === "ArrowDown") setCur((c) => Math.min(c + 1, last));
      else if (e.key === "ArrowUp") setCur((c) => Math.max(c - 1, 0));
      else if (e.key === "Enter" && d.multi && picked.length) void send(picked.map((i) => d.options[i]).join(", "));
      else if (e.key === "Enter") void pick(cur);
      else if (Number.isInteger(k) && k >= 1 && k <= last + 1) pick(k - 1);
      else return;
      e.preventDefault();
    };
    addEventListener("keydown", on);
    return () => removeEventListener("keydown", on);
  });

  // fit turns the peek above the panel when the column has no room beside it.
  const fit = (el: HTMLElement | null) => {
    if (!el) return;
    el.classList.remove("up");
    const row = root.current?.querySelectorAll<HTMLElement>(".opts .opt:not(.cmd)")[peek];
    el.style.top = row ? row.offsetTop - 8 + "px" : "";
    const edge = el.closest(".pane, .chill")?.getBoundingClientRect().right ?? innerWidth;
    if (el.getBoundingClientRect().right > Math.min(edge, innerWidth) - 8) {
      el.classList.add("up");
      el.style.top = "";
    }
  };
  const peekAt = hover >= 0 ? hover : cur;
  const peek = hasPreview(d) && peekAt < n && d.previews?.[peekAt]?.trim() ? peekAt : -1;
  const done = qs ? qs.slice(0, at).map((q, i) => [q.question, steps[i] ? option(steps[i]).label : "skipped"]) : [];
  return (
    <section
      ref={root}
      class={"askp" + (solo ? " solo" : "") + (glass ? " glass" : "")}
      role="group"
      aria-label={d.question}
      data-decision={whole.id}
    >
      {done.map(([q, a]) => (
        <p class="done-line">
          <span class="ck">✓</span>
          <span class="q">{q}</span>
          <span class="t3">·</span>
          <span>{a}</span>
        </p>
      ))}
      <header class="hd">
        <span class="mk" aria-hidden="true" />
        {from && (
          <a class="from" href={href({ name: "session", id: from.id })}>
            {originLabel(from)}
          </a>
        )}
        {!from && d.topic && <span class="chip">{d.topic}</span>}
        {qs && (
          <span class="steps" aria-hidden="true">
            {qs.map((_, i) => (
              <i class={i < at ? "d" : i === at ? "c" : ""} />
            ))}
          </span>
        )}
        {qs && (
          <span class="cnt">
            {at + 1}/{qs.length}
          </span>
        )}
        <span class="sp" />
        <button type="button" class="verb" onClick={skip}>
          Skip <kbd class="kb w">Esc</kbd>
        </button>
      </header>
      <p class="qt">{head}</p>
      {whole.detail && (
        <>
          <p class="pt">{lines.join("\n")}</p>
          <details class="plan">
            <summary>Whole plan</summary>
            <div class="txt" tabIndex={0} role="region" aria-label="Whole plan">
              <Preview text={whole.detail} sid="" dir="" />
            </div>
          </details>
        </>
      )}
      <div class="opts">
        {code && (
          <div class="opt cmd">
            <span class="dl">$</span>
            <span class="l">{code}</span>
          </div>
        )}
        {d.options.map((o, i) => {
          const p = ask ? option(o) : { label: label(o), desc: "", recommended: false };
          const desc = [p.recommended ? p.desc.replace(/\.$/, "") : p.desc, p.recommended && "recommended"]
            .filter(Boolean)
            .join(", ");
          return (
            <button
              type="button"
              aria-current={i === cur || undefined}
              class={"opt" + (i === cur ? " f" : "") + (picked.includes(i) ? " on" : "") + (o === "deny" ? " no" : "")}
              disabled={busy}
              onClick={() => pick(i)}
              onMouseEnter={() => setHover(i)}
              onMouseLeave={() => setHover(-1)}
              onFocus={() => setCur(i)}
            >
              <span class="kb">{i + 1}</span>
              <span class="l">{p.label}</span>
              {desc && <span class="h">{desc}</span>}
            </button>
          );
        })}
        {other && !box && (
          <button
            type="button"
            class={"opt other" + (cur === n ? " f" : "")}
            onClick={() => pick(n)}
            onFocus={() => setCur(n)}
          >
            <span class="kb">{n + 1}</span>
            <span class="l">Other…</span>
            <span class="h">
              {ask ? "type an answer" : whole.detail ? "type a change to the plan" : "tell smithy why below"}
            </span>
          </button>
        )}
        {box && (
          <textarea
            class="free"
            autoFocus={free}
            aria-label="Your answer"
            placeholder={whole.detail ? "Type a change to the plan, enter sends" : "Type an answer, enter sends"}
            disabled={busy}
            onKeyDown={(e) => {
              if (e.key !== "Enter" || e.shiftKey || e.isComposing) return;
              e.preventDefault();
              void send(e.currentTarget.value);
            }}
          />
        )}
      </div>
      {peek >= 0 && (
        <div class="peek" role="tooltip" ref={fit}>
          <div class="ph">Preview · {option(d.options[peek]).label}</div>
          <Preview text={d.previews![peek]} sid={d.session} dir={store.sessions[d.session]?.dir ?? ""} />
        </div>
      )}
      {secret && (
        <p class="note">
          To approve it, use the TUI on the machine that asks, a chat app connected there, or{" "}
          <code>smithy proxy approve {whole.id.slice(7)}</code> in your terminal. A browser can only deny it.
        </p>
      )}
      {err && <p class="err">{err}</p>}
    </section>
  );
}
