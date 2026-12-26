// The controls every Settings page is made of: a row, a choice, a number, a text, a list of tags,
// and the one question asked before something that cannot be undone.
import type { ComponentChildren } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import { Btn, Dialog, I, Pop, Seg, Select } from "../../kit/kit";
import { notify, notifyError } from "../../lib/notify";
import { stepNum } from "../../lib/settingsnav";

export const why = (e: unknown) => String((e as Error)?.message ?? e);
/** say is a save's outcome: nothing when it just worked (the control shows it), else a notice. */
export const say = (m: string) => void (m && notify(m));
export const failed = (what: string) => (e: unknown) => void notifyError(what, e);

export const SRow = ({
  id,
  t,
  d,
  reset,
  resetTo,
  children,
  wide,
}: {
  id?: string;
  t: ComponentChildren;
  d?: ComponentChildren;
  reset?: () => void;
  resetTo?: string;
  children?: ComponentChildren;
  wide?: boolean;
}) => (
  <div class={"set2" + (wide ? " set-wide" : "")} id={id}>
    <div class="tx">
      <b>
        {t}
        {reset && (
          <button type="button" class="was" title={"Back to " + (resetTo || "the default")} onClick={reset}>
            <I n="undo" z={13} />
            Reset
          </button>
        )}
      </b>
      {d && <span class="d">{d}</span>}
    </div>
    {children}
  </div>
);

export type Option = [value: string, label: string];
/** Pick is one choice: segments when they are few and short, else a menu. */
export function Pick({
  v,
  of,
  set,
  label,
  menu,
}: {
  v: string;
  of: Option[];
  set: (v: string) => void;
  label: string;
  menu?: boolean;
}) {
  const shown = of.find((o) => o[0] === v)?.[1] ?? v;
  const to = (l: string) => set(of.find((o) => o[1] === l)?.[0] ?? l);
  if (!menu && of.length <= 3 && of.reduce((n, o) => n + o[1].length, 0) <= 30)
    return <Seg v={shown} of={of.map((o) => o[1])} set={to} />;
  return <Select v={shown || "Not set"} of={of.map((o) => o[1])} set={to} label={label} />;
}

/** Num is a number with its unit, stepped inside its limits; zero lets 0 stand below min ("no limit"). */
export function Num({
  v,
  set,
  label,
  placeholder,
  min = 0,
  max,
  zero,
  unit,
}: {
  v: string;
  set: (v: string) => void;
  label: string;
  placeholder?: string;
  min?: number;
  max?: number;
  zero?: boolean;
  unit?: string;
}) {
  const [draft, setDraft] = useState(v);
  const t = useRef(0);
  const pending = useRef<string | null>(null);
  const flush = () => {
    clearTimeout(t.current);
    const x = pending.current;
    pending.current = null;
    if (x !== null) set(x);
  };
  useEffect(() => setDraft(v), [v]);
  useEffect(() => flush, []);
  const step = (d: 1 | -1) => {
    const next = String(stepNum(Number(draft || placeholder) || 0, d, min, max || undefined, zero));
    setDraft(next);
    pending.current = next;
    clearTimeout(t.current);
    t.current = window.setTimeout(flush, 500);
  };
  const commit = () => {
    if (pending.current === null && draft !== v) pending.current = draft;
    flush();
  };
  return (
    <span class="num">
      <button type="button" aria-label={"Less: " + label} onClick={() => step(-1)}>
        −
      </button>
      <input
        aria-label={label + (unit ? ", " + unit : "")}
        inputMode="decimal"
        value={draft}
        placeholder={placeholder || "None"}
        onInput={(e) => {
          pending.current = null;
          setDraft(e.currentTarget.value.replace(/[^\d.]/g, ""));
        }}
        onBlur={commit}
        onKeyDown={(e) => e.key === "Enter" && commit()}
      />
      {unit && <i aria-hidden="true">{unit}</i>}
      <button type="button" aria-label={"More: " + label} onClick={() => step(1)}>
        +
      </button>
    </span>
  );
}

/** Txt keeps what is typed until it is saved (Enter or Save); Escape puts the old value back. */
export function Txt({
  v,
  set,
  label,
  placeholder,
}: {
  v: string;
  set: (v: string) => void;
  label: string;
  placeholder?: string;
}) {
  const [draft, setDraft] = useState(v);
  useEffect(() => setDraft(v), [v]);
  return (
    <form
      class="set-txt"
      onSubmit={(e) => {
        e.preventDefault();
        if (draft !== v) set(draft.trim());
      }}
    >
      <input
        class="inp"
        aria-label={label}
        placeholder={placeholder || "Not set"}
        value={draft}
        spellcheck={false}
        onInput={(e) => setDraft(e.currentTarget.value)}
        onKeyDown={(e) => e.key === "Escape" && draft !== v && (e.stopPropagation(), setDraft(v))}
      />
      {draft !== v && (
        <button type="submit" class="btn p">
          Save
        </button>
      )}
    </form>
  );
}

/** Tags is a list of names: a chip each, and a field to add one, or a menu when the names are fixed. */
export function Tags({
  v,
  set,
  label,
  options,
  placeholder,
  word = (x) => x,
  keep,
}: {
  v: string[];
  set: (v: string[]) => void;
  label: string;
  options?: string[];
  placeholder?: string;
  word?: (x: string) => string;
  /** The last one stays: an empty list would mean the default again, not none. */
  keep?: boolean;
}) {
  const [t, setT] = useState("");
  const [open, setOpen] = useState(false);
  const add = () => {
    const x = t.trim();
    setT("");
    if (x && !v.includes(x)) set([...v, x]);
  };
  const rest = options?.filter((o) => !v.includes(o)) ?? [];
  return (
    <span class="tags" role="group" aria-label={label}>
      {v.map((x) => (
        <span key={x}>
          {word(x)}
          {!(keep && v.length === 1) && (
            <button
              type="button"
              aria-label={`Remove ${word(x)} from ${label}`}
              onClick={() => set(v.filter((y) => y !== x))}
            >
              <I n="x" z={11} />
            </button>
          )}
        </span>
      ))}
      {!options ? (
        <input
          aria-label={"Add to " + label}
          placeholder={v.length ? "Add" : placeholder || "Add"}
          value={t}
          spellcheck={false}
          onInput={(e) => setT(e.currentTarget.value)}
          onKeyDown={(e) => (e.key === "Enter" || e.key === ",") && (e.preventDefault(), add())}
          onBlur={add}
        />
      ) : (
        !!rest.length && (
          <div class="an">
            <button
              type="button"
              class="set-addtag"
              aria-label={"Add to " + label}
              aria-expanded={open}
              onClick={() => setOpen(!open)}
            >
              <I n="plus" z={13} />
              Add
            </button>
            <Pop open={open} close={() => setOpen(false)} at="end" w={220} cls="menu">
              {rest.map((o) => (
                <button type="button" class="opt" key={o} onClick={() => set([...v, o])}>
                  <b>{word(o)}</b>
                </button>
              ))}
            </Pop>
          </div>
        )
      )}
    </span>
  );
}

/** Modal is a Dialog that exists only while it is open, and gives the focus back after. */
export function Modal(p: {
  close: () => void;
  t: string;
  children: ComponentChildren;
  foot?: ComponentChildren;
  w?: number;
}) {
  const [from] = useState(() => document.activeElement as HTMLElement | null);
  useEffect(() => () => void setTimeout(() => from?.isConnected && from.focus()), []);
  return (
    <Dialog open {...p}>
      {p.children}
    </Dialog>
  );
}

export type Question = { t: string; d: string; verb: string; yes: () => unknown };
/** Ask is the question before something that cannot be undone. */
export function Ask({ q, close }: { q: Question | null; close: () => void }) {
  const [busy, setBusy] = useState(false);
  if (!q) return null;
  const yes = async () => {
    setBusy(true);
    await q.yes();
    setBusy(false);
    close();
  };
  return (
    <Modal
      t={q.t}
      close={close}
      foot={
        <>
          <Btn k="g" on={close}>
            Keep
          </Btn>
          <Btn k="d" load={busy} on={yes}>
            {q.verb}
          </Btn>
        </>
      }
    >
      <p>{q.d}</p>
    </Modal>
  );
}

/** Field is a labelled control in a dialog. */
export const Field = ({
  t,
  hint,
  bad,
  children,
}: {
  t: string;
  hint?: string;
  bad?: string;
  children: ComponentChildren;
}) => (
  <label class={"lab" + (bad ? " bad" : "")}>
    {t}
    {children}
    {(bad || hint) && <small class={bad ? "" : "set-hint"}>{bad || hint}</small>}
  </label>
);

export const copy = (text: string, done: string) =>
  navigator.clipboard.writeText(text).then(() => say(done), failed("Could not copy"));
