// The question over the composer: who asks, what, and its answers. One question at a time; what you
// type below is an answer too. The composer decides which question shows and brings back the skipped.
// On Decisions it stands alone (solo), under the row that says who asks and what, with a field of its own for what you type.
import { useEffect, useRef, useState } from "preact/hooks";
import Preview from "../../components/askpreview";
import { label, split } from "../../components/ui";
import { answerIcon, kindIcon } from "../../kit/decision";
import { Badge, Btn, I, Who } from "../../kit/kit";
import { enter } from "../../kit/move";
import { denyOnly, hasPreview, isAsk, joinAnswers, option, step, takesText } from "../../lib/askview";
import { openPR } from "../../lib/jump";
import { decide, useLive } from "../../lib/live";
import { origin, originLabel } from "../../lib/origin";
import { href } from "../../lib/router";
import { type Dec, primary } from "../../lib/store";
import "./ask.css";

type P = {
  d: Dec;
  later: () => void;
  // typed hands over what sends the text in the composer as the answer; null when it cannot be one.
  typed?: (send: ((t: string) => void) | null) => void;
  solo?: boolean;
  // own gives it a field for what you type, where there is no composer under it.
  own?: boolean;
};

/** plain is a question whose answers are only a few short buttons. */
const plain = (d: Dec) =>
  !d.multi && !hasPreview(d) && d.options.length <= 3 && d.options.every((o) => o.length <= 28 && !option(o).desc);

export default function Ask({ d: whole, later, typed, solo, own: field }: P) {
  const { store } = useLive();
  const qs = whole.questions && whole.questions.length > 1 ? whole.questions : null;
  const [at, setAt] = useState(0);
  const [steps, setSteps] = useState<string[]>([]);
  const d = denyOnly(step(whole, at));
  const ask = isAsk(d);
  const opts = d.options.map((o) => (ask ? option(o) : { label: label(o), desc: "", recommended: false }));
  const first = Math.max(
    0,
    opts.findIndex((o) => o.recommended),
  );
  const [cur, setCur] = useState(first);
  const [many, setMany] = useState<number[]>([]);
  const [busy, setBusy] = useState("");
  const [err, setErr] = useState("");
  const [own, setOwn] = useState("");
  const root = useRef<HTMLElement>(null);
  const s = store.sessions[whole.session];
  const from = origin(d, store.sessions, whole.session);
  const { title, code } = split(d.question);
  const [head, ...rest] = title.split("\n").filter((l) => l.trim());
  const secret = whole.id.startsWith("secret:");
  const simple = plain(d);
  const c = store.changes?.[whole.session];
  const work = ["merge", "commit"].includes(kindIcon(d)) && c?.branch ? c : undefined;

  const send = async (a: string) => {
    if (!a.trim() || busy) return;
    let whole_ = a;
    if (qs) {
      const all = [...steps, a];
      if (all.length < qs.length) return next(all);
      whole_ = joinAnswers(qs, all);
    }
    setBusy(a);
    setErr(await decide(whole.id, whole_).catch((e) => String(e)));
    setBusy("");
  };
  const next = (all: string[]) => {
    setSteps(all);
    setAt(all.length);
    setMany([]);
    const q = qs![all.length].options ?? [];
    setCur(
      Math.max(
        0,
        q.findIndex((o) => option(o).recommended),
      ),
    );
  };
  const skip = () => {
    if (!qs) return later();
    const all = [...steps, ""];
    if (all.length < qs.length) next(all);
    // Nothing answered in any step is the same as leaving the question for later.
    else if (!all.some((x) => x.trim())) later();
    else void decide(whole.id, joinAnswers(qs, all));
  };
  const flip = (i: number) =>
    d.multi ? setMany((m) => (m.includes(i) ? m.filter((x) => x !== i) : [...m, i])) : setCur(i);
  const done = () =>
    void send(
      d.multi
        ? [...many]
            .sort((a, b) => a - b)
            .map((i) => d.options[i])
            .join(", ")
        : (d.options[cur] ?? ""),
    );

  useEffect(() => {
    typed?.(takesText(whole) ? (t) => void send(t) : null);
    return () => typed?.(null);
  });
  useEffect(() => (solo ? undefined : enter(root.current, 0, 10, 0, 260)), []);
  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement;
      const r = root.current;
      if (!r || e.metaKey || e.ctrlKey || e.altKey || r.closest(".panes > section:not(.act)")) return;
      if (!r.contains(el) && (solo || el !== document.body)) return;
      if (el.closest("input")) return;
      if (document.querySelector("dialog[open], .calm, .review")) return;
      const k = Number(e.key);
      const n = d.options.length;
      if (e.key === "Escape") later();
      else if (Number.isInteger(k) && k >= 1 && k <= n) simple ? void send(d.options[k - 1]) : flip(k - 1);
      else if (!simple && /^Arrow(Up|Down)$/.test(e.key)) {
        const to = (cur + (e.key === "ArrowDown" ? 1 : n - 1)) % n;
        setCur(to);
        r.querySelectorAll<HTMLElement>(".ro")[to]?.focus();
      } else if (!simple && e.key === "Enter" && !el.closest(".ans") && (!d.multi || many.length)) done();
      else return;
      e.preventDefault();
    };
    addEventListener("keydown", on);
    return () => removeEventListener("keydown", on);
  });

  // Yes and no are only a guess for an open question: neither is put forward.
  const main = d.free && ask ? undefined : primary(d);
  const pre = !simple && hasPreview(d) ? d.previews?.[cur]?.trim() : "";
  const under = [d.topic, ...rest.filter((l) => !/^https?:\S+$/.test(l.trim()))].filter(Boolean).join(" · ");
  return (
    <section
      ref={root}
      class={`dec card ${solo ? "solo" : ""}`}
      role="group"
      aria-label={d.question}
      data-decision={whole.id}
    >
      {!!at && qs && (
        <div class="ask-done">
          {qs.slice(0, at).map((q, i) => (
            <p>
              <I n={steps[i] ? "check" : "fwd"} z={14} />
              <span class="cut">{q.question}</span>
              <b class="cut">{steps[i] ? option(steps[i]).label : "skipped"}</b>
            </p>
          ))}
        </div>
      )}
      {(!solo || qs) && (
        <div class="hd">
          {!solo && (
            <span class="em2">
              <Who bot={s?.bot || (s ? undefined : "smithy")} agent={s?.agent} z={40} />
              <i>
                <I n={kindIcon(d)} z={12} />
              </i>
            </span>
          )}
          <div class="tx">
            <b>{head}</b>
            {(under || from) && (
              <span class="d">
                {from && <a href={href({ name: "session", id: from.id })}>{originLabel(from)}</a>}
                {from && under ? " · " : ""}
                {under}
              </span>
            )}
          </div>
          {qs && (
            <span class="ask-n" aria-label={`Question ${at + 1} of ${qs.length}`}>
              {at + 1} of {qs.length}
            </span>
          )}
        </div>
      )}
      {code && <pre class="ask-code">{code}</pre>}
      {work && (
        <div class="facts">
          <span>
            <I n="branch" z={14} />
            {work.branch}
          </span>
          {work.added || work.removed ? (
            <span class="ask-c">
              <em>+{work.added ?? 0}</em>
              <s>−{work.removed ?? 0}</s>
            </span>
          ) : null}
          <button type="button" onClick={() => openPR(whole.session)}>
            <I n="eye" z={14} />
            See the change
          </button>
        </div>
      )}
      {!simple && !!opts.length && (
        <div class={`rich ${pre ? "two" : ""}`}>
          <div role={d.multi ? "group" : "radiogroup"} aria-label="Answers">
            {opts.map((o, i) => {
              const on = d.multi ? many.includes(i) : i === cur;
              return (
                <button
                  type="button"
                  key={at + ":" + i}
                  class="ro"
                  role={d.multi ? "checkbox" : "radio"}
                  aria-checked={on}
                  tabIndex={d.multi || i === cur ? 0 : -1}
                  disabled={!!busy}
                  onClick={() => (flip(i), setCur(i))}
                  onDblClick={() => !d.multi && void send(d.options[i])}
                  onFocus={() => d.multi && setCur(i)}
                >
                  <i>{d.multi && on && <I n="check" z={13} />}</i>
                  <span class="tx">
                    <b>
                      {o.label}
                      {o.recommended && <Badge>recommended</Badge>}
                    </b>
                    {o.desc && <span class="d">{o.desc}</span>}
                  </span>
                </button>
              );
            })}
          </div>
          {pre && (
            <div class="ask-pre" key={at + ":" + cur}>
              <Preview text={pre} sid={d.session} dir={s?.dir ?? ""} />
            </div>
          )}
        </div>
      )}
      {secret && (
        <p class="ask-note">
          A browser can only deny it. To approve it, use the terminal app on the machine that asks, a chat app connected
          there, or run <code>smithy proxy approve {whole.id.slice(7)}</code>
        </p>
      )}
      {(solo || field) && takesText(whole) && (
        <form class="ask-own" onSubmit={(e) => (e.preventDefault(), void send(own).then(() => setOwn("")))}>
          <input
            aria-label="Your answer"
            placeholder={opts.length ? "Or answer in your own words" : "Your answer"}
            value={own}
            onInput={(e) => setOwn(e.currentTarget.value)}
          />
          {own.trim() && (
            <button type="submit" class="btn" disabled={!!busy}>
              <I n="up" z={16} />
              Send
            </button>
          )}
        </form>
      )}
      <div class="ans">
        {simple
          ? [...d.options]
              .map((o, i) => ({ o, i }))
              .sort((a, b) => Number(b.o === main) - Number(a.o === main))
              .map(({ o, i }) => (
                <Btn
                  key={at + ":" + i}
                  k={o === main ? "p" : ""}
                  i={answerIcon(o, o === main)}
                  load={busy === o}
                  off={!!busy && busy !== o}
                  on={() => void send(o)}
                >
                  {opts[i].label}
                </Btn>
              ))
          : !!opts.length && (
              <Btn k="p" i="check" load={!!busy} off={d.multi && !many.length} on={done}>
                {d.multi ? `Send ${many.length || ""}`.trim() : "Choose this one"}
              </Btn>
            )}
        {(!solo || qs) && (
          <Btn k="g" i={qs ? "fwd" : "clock"} off={!!busy} on={skip}>
            {qs ? "Skip this one" : "Later"}
          </Btn>
        )}
      </div>
      {err && (
        <p class="ask-err" role="alert">
          {err.replace(/^./, (x) => x.toUpperCase())}
        </p>
      )}
    </section>
  );
}
