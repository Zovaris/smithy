// The pieces every page is made of. A change here is a change everywhere.
import { createPortal } from "preact/compat";
import type { ComponentChildren } from "preact";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { arrive } from "./move";
import { I, type Icon, Pop, roam } from "./ui";
import { Face } from "./face";
export * from "./ui";
export { Face, Harness, useFaces, Who } from "./face";
export const Btn = ({
  children,
  i,
  k = "",
  on,
  load,
  off,
  label,
  s,
}: {
  children?: ComponentChildren;
  i?: Icon;
  k?: "" | "p" | "g" | "d";
  on?: (e: MouseEvent) => void;
  load?: boolean;
  off?: boolean;
  label?: string;
  s?: boolean;
}) => (
  <button
    type="button"
    class={`btn ${k} ${s ? "sm" : ""} ${children ? "" : "sq"} ${load ? "load" : ""}`}
    aria-label={label}
    title={children ? undefined : label}
    disabled={off}
    aria-busy={load || undefined}
    onClick={(e) => !load && on?.(e)}
  >
    {load ? <i class="spin" /> : i && <I n={i} z={s ? 15 : 16} />}
    {children}
  </button>
);
export const Key = ({ children }: any) => <kbd>{children}</kbd>;
export const Badge = ({ children, k = "" }: { children: any; k?: "" | "ok" | "wait" | "fail" | "ember" }) => (
  <span class={`badge ${k}`}>{children}</span>
);
export const Check = ({ on, set, children, one }: { on: boolean; set: () => void; children: any; one?: boolean }) => (
  <button
    type="button"
    class={`ck ${one ? "one" : ""}`}
    role={one ? "radio" : "checkbox"}
    aria-checked={on}
    onClick={set}
  >
    <i>{on && !one && <I n="check" z={13} />}</i>
    {children}
  </button>
);
export function Select({
  v,
  of,
  set,
  label,
  w = 220,
  i,
}: {
  v: string;
  of: (string | [string, string])[];
  set?: (x: string) => void;
  label: string;
  w?: number;
  i?: Icon;
}) {
  const [o, setO] = useState(false),
    [s, setS] = useState(v),
    cur = set ? v : s,
    btn = useRef<HTMLButtonElement>(null),
    l = of.map((x) => (typeof x === "string" ? [x, ""] : x));
  return (
    <span class="an" onKeyDown={(e) => roam(e, () => setO(true))}>
      <button
        type="button"
        class="sel"
        ref={btn}
        aria-label={`${label}: ${cur}`}
        aria-haspopup="listbox"
        aria-expanded={o}
        onClick={() => setO(!o)}
      >
        {i && <I n={i} z={15} />}
        <span class="cut">{cur}</span>
        <I n="chev" z={14} />
      </button>
      <Pop open={o} close={() => setO(false)} at="end" w={w} cls="menu" list={label}>
        {l.map(([t, d]) => (
          <button
            type="button"
            class="opt"
            role="option"
            aria-selected={t === cur}
            onClick={() => {
              btn.current?.focus({ preventScroll: true });
              (set ?? setS)(t);
              setO(false);
            }}
          >
            <span class="tx">
              <b>{t}</b>
              {d && <span class="d">{d}</span>}
            </span>
            {t === cur && <I n="check" z={15} />}
          </button>
        ))}
      </Pop>
    </span>
  );
}
export const Menu = ({
  of,
  label = "More",
  i = "more" as Icon,
}: {
  of: [Icon, string, () => void, boolean?][];
  label?: string;
  i?: Icon;
}) => {
  const [o, setO] = useState(false);
  const btn = useRef<HTMLButtonElement>(null);
  return (
    <span class="an" onKeyDown={(e) => roam(e, () => setO(true))}>
      <button type="button" class="ib s" ref={btn} aria-label={label} aria-expanded={o} onClick={() => setO(!o)}>
        <I n={i} z={17} />
      </button>
      <Pop open={o} close={() => setO(false)} at="end" w={220} cls="menu">
        {of.map(([n, t, f, bad]) => (
          <button
            type="button"
            class={`opt ${bad ? "bad" : ""}`}
            onClick={() => {
              // Before the option goes: a window it opens gives the focus back here.
              btn.current?.focus({ preventScroll: true });
              setO(false);
              f();
            }}
          >
            <I n={n} z={16} />
            <b>{t}</b>
          </button>
        ))}
      </Pop>
    </span>
  );
};
const FIELD = ".in :is(input:not([type=checkbox],[type=radio],[type=file]),textarea):not(:disabled)";
export function Dialog({
  open,
  close,
  t,
  children,
  foot,
  w = 480,
}: {
  open: boolean;
  close: () => void;
  t: string;
  children: any;
  foot?: any;
  w?: number;
}) {
  const r = useRef<HTMLDialogElement>(null);
  const out = useRef(false);
  useEffect(() => {
    const d = r.current!;
    if (open && !d.open) {
      d.showModal();
      // Its first field takes the focus where there is a keyboard; else the window itself, so that no
      // button looks chosen.
      if (document.activeElement?.hasAttribute("autofocus")) return;
      const field = matchMedia("(pointer: fine)").matches && d.querySelector<HTMLElement>(FIELD);
      (field || d).focus({ preventScroll: true });
    } else if (!open && d.open) d.close();
  }, [open]);
  return createPortal(
    <dialog
      ref={r}
      class="dlg"
      tabIndex={-1}
      style={{ width: w }}
      aria-label={t}
      onClose={close}
      // Only a press that began outside: text selected past the edge of the window must not close it.
      onPointerDown={(e) => (out.current = e.target === r.current)}
      onClick={(e) => out.current && e.target === r.current && close()}
    >
      <div>
        <header>
          <h2>{t}</h2>
          <button type="button" class="ib s" aria-label="Close" onClick={close}>
            <I n="x" z={16} />
          </button>
        </header>
        <div class="in">{children}</div>
        {foot && <footer>{foot}</footer>}
      </div>
    </dialog>,
    document.body,
  );
}
export const Empty = ({
  n,
  i,
  t,
  d,
  children,
}: {
  n?: string;
  i?: Icon;
  t: string;
  d?: ComponentChildren;
  children?: ComponentChildren;
}) => (
  <div class="none">
    {n ? (
      <Face n={n} z={84} cls="in" />
    ) : (
      <span class="em">
        <I n={i ?? "spark"} z={26} />
      </span>
    )}
    <b>{t}</b>
    {d && <p>{d}</p>}
    {children && <div class="na">{children}</div>}
  </div>
);

/** Box is a list or a card with its title: the same on every page. */
export const Box = ({
  t,
  r,
  children,
  pad,
}: {
  t?: ComponentChildren;
  r?: ComponentChildren;
  children: ComponentChildren;
  pad?: boolean;
}) => (
  <section class="box">
    {t && (
      <h2>
        {t}
        <span class="sp" />
        {r}
      </h2>
    )}
    <div class={pad ? "pad" : ""}>{children}</div>
  </section>
);
/** Grp is a Box inside a panel. */
export const Grp = ({ t, r, children }: { t: string; r?: ComponentChildren; children: ComponentChildren }) => (
  <section class="grp">
    <h3>
      {t}
      <span class="sp" />
      {r}
    </h3>
    <div>{children}</div>
  </section>
);
/** Page is a page: its title, always at the same place, what goes beside it (search, tabs, one action) and its body. */
export function Page({
  t,
  up,
  tools,
  children,
}: {
  t: ComponentChildren;
  up?: string;
  tools?: ComponentChildren;
  children: ComponentChildren;
}) {
  const r = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    arrive(r.current);
    r.current?.querySelector<HTMLElement>("h1")?.focus({ preventScroll: true });
  }, []);
  return (
    <div class="page" ref={r} data-in="0">
      <header>
        {up && (
          <a class="ib" aria-label="Back" href={up}>
            <I n="back" />
          </a>
        )}
        <h1 tabIndex={-1}>{t}</h1>
        {tools}
      </header>
      {children}
    </div>
  );
}
/** Search is a page's search field. */
export const Search = ({ v, set, label = "Search" }: { v: string; set: (s: string) => void; label?: string }) => (
  <label class="srch">
    <I n="search" z={16} />
    <input type="search" placeholder={label} aria-label={label} value={v} onInput={(e) => set(e.currentTarget.value)} />
  </label>
);
/** Dial is a limit as a ring around who it belongs to. */
export const Dial = ({ v, z = 32, children }: { v: number; z?: number; children: ComponentChildren }) => (
  <span class={`dial ${v >= 90 ? "bad" : v >= 75 ? "warn" : ""}`} style={{ width: z, height: z }}>
    <svg viewBox="0 0 36 36" aria-hidden="true">
      <circle cx="18" cy="18" r="16" />
      {v >= 0 && (
        <circle cx="18" cy="18" r="16" pathLength="100" stroke-dasharray={`${v} 100`} transform="rotate(-90 18 18)" />
      )}
    </svg>
    {children}
  </span>
);
