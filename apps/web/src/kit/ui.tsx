// The basic pieces of the interface (docs/design/web.md): icons, the mark that slides, menus, folds and rows.
import type { ComponentChildren } from "preact";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { CORE } from "./icons.gen";
import { BRANDS, REST } from "./icons2.gen";
import { OUT, SPRING, still } from "./move";

export type Icon = keyof typeof CORE | keyof typeof REST;
const ICONS = { ...CORE, ...REST } as Record<string, string>;
/** I draws one Lucide icon. */
export const I = ({ n, z = 18 }: { n: Icon; z?: number }) => (
  <svg
    class="i"
    viewBox="0 0 24 24"
    style={{ width: z, height: z }}
    aria-hidden="true"
    dangerouslySetInnerHTML={{ __html: ICONS[n] }}
  />
);
/** Brand is the mark of another product, or a neutral icon when it has none. */
export const Brand = ({ n, z = 18 }: { n: string; z?: number }) => {
  const d = BRANDS[n.toLowerCase().replace(/[^a-z]/g, "")];
  return d ? (
    <svg viewBox="0 0 24 24" width={z} height={z} fill="currentColor" aria-hidden="true">
      <path d={d} />
    </svg>
  ) : (
    <I n="plug" z={z} />
  );
};
// Fold opens and closes what is inside with its height.
export function Fold({ open, children }: { open: boolean; children: ComponentChildren }) {
  const r = useRef<HTMLDivElement>(null),
    [show, setShow] = useState(open),
    was = useRef(open),
    kept = useRef<ComponentChildren>(children);
  if (open) kept.current = children;
  useLayoutEffect(() => {
    if (open && !show) setShow(true);
  }, [open]);
  useLayoutEffect(() => {
    const e = r.current;
    if (!e || was.current === open) return;
    if (open && !show) return;
    was.current = open;
    if (still()) {
      if (!open) setShow(false);
      return;
    }
    const h = e.scrollHeight,
      a = e.animate(
        open
          ? [
              { height: "0px", opacity: 0 },
              { height: h + "px", opacity: 1 },
            ]
          : [
              { height: h + "px", opacity: 1 },
              { height: "0px", opacity: 0 },
            ],
        { duration: open ? 280 : 200, easing: OUT, fill: open ? "none" : "forwards" },
      );
    if (!open) a.finished.then(() => setShow(false)).catch(() => {});
    return () => a.cancel();
  }, [open, show]);
  return show ? (
    <div class="fold" ref={r}>
      {open ? children : kept.current}
    </div>
  ) : null;
}
/** noTap drops the press that a touch is about to become: what closed a menu must not also press what was under it. */
function noTap() {
  const stop = (e: Event) => (e.preventDefault(), e.stopPropagation());
  const done = () => setTimeout(() => removeEventListener("click", stop, true), 60);
  addEventListener("click", stop, { capture: true, once: true });
  addEventListener("pointerup", done, { capture: true, once: true });
  addEventListener("pointercancel", done, { capture: true, once: true });
}
/** roam moves the focus through a menu's options with the arrows, Home and End; on its closed button it opens it. */
export function roam(e: KeyboardEvent, open: () => void) {
  const l = [...(e.currentTarget as HTMLElement).querySelectorAll<HTMLElement>(".opt")];
  const n = l.indexOf(document.activeElement as HTMLElement);
  const at = n < 0 ? l.findIndex((x) => x.getAttribute("aria-selected") === "true") : n;
  const to = { ArrowDown: n < 0 && at >= 0 ? at : at + 1, ArrowUp: at > 0 ? at - 1 : l.length - 1, Home: 0, End: -1 }[
    e.key
  ];
  if (to === undefined || e.altKey || e.ctrlKey || e.metaKey) return;
  if (!l.length && !/^Arrow/.test(e.key)) return;
  e.preventDefault();
  if (l.length) l.at(to % l.length)?.focus();
  else open();
}
/** fit is where a menu of height h opens from a button between top and bottom, inside from..to: under it, or
 * over it when it does not fit there and there is more room above. max is the height left when it fits nowhere. */
export function fit(h: number, top: number, bottom: number, from: number, to: number): { up: boolean; max?: number } {
  const under = to - bottom - 20;
  const over = top - from - 20;
  const up = h > under && over > under;
  const room = up ? over : under;
  return h > room ? { up, max: Math.max(160, room) } : { up };
}
// The part of the window where e can be seen: what scrolls or cuts around it ends it sooner.
function seen(e: HTMLElement): [number, number] {
  let [a, z] = [0, innerHeight];
  for (let x = e.parentElement; x && x !== document.body; x = x.parentElement) {
    if (getComputedStyle(x).overflowY === "visible") continue;
    const r = x.getBoundingClientRect();
    [a, z] = [Math.max(a, r.top), Math.min(z, r.bottom)];
  }
  return [a, z];
}
export function Pop({
  open,
  close,
  at,
  children,
  w = 320,
  cls = "",
  list,
}: {
  open: boolean;
  close: () => void;
  at: "start" | "center" | "end";
  children: ComponentChildren;
  w?: number;
  cls?: string;
  /** list names it as a list of options to choose one from. */
  list?: string;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const [show, setShow] = useState(open);
  useEffect(() => {
    if (open) setShow(true);
    else if (show) {
      const e = ref.current;
      if (!e || still()) return setShow(false);
      const a = e.animate(
        { opacity: [1, 0], scale: [1, 0.96], translate: ["0 0", "0 -4px"] },
        { duration: 120, easing: "ease-in", fill: "forwards" },
      );
      a.finished.then(() => setShow(false)).catch(() => {});
      return () => a.cancel();
    }
  }, [open]);
  useEffect(() => {
    if (!open) return;
    const from = document.activeElement as HTMLElement | null;
    const inside = (e: EventTarget | null) => !!ref.current?.parentElement?.contains(e as Node);
    const d = (e: PointerEvent) => {
        const t = e.target as Element;
        if (inside(t)) return;
        close();
        // Another menu's button, a notice or a window over it still answers the same touch.
        if (e.pointerType === "touch" && !t.closest?.("[aria-expanded],.toasts,dialog:not(:has(.pop))")) noTap();
      },
      k = (e: KeyboardEvent) => {
        // Tab past its end closes it, or it would stay over what has the focus now.
        if (e.key === "Tab")
          requestAnimationFrame(() => {
            const a = document.activeElement;
            if (a && a !== document.body && !inside(a)) close();
          });
        if (e.key !== "Escape") return;
        e.stopPropagation();
        e.preventDefault(); // or a window around it would close too
        close();
        // A field inside may have taken the focus already, and Safari gives none to a button you click.
        const box = ref.current;
        const lost = !from?.isConnected || from === document.body || box?.contains(from);
        (lost ? box?.parentElement?.querySelector<HTMLElement>("button") : from)?.focus();
      };
    addEventListener("pointerdown", d, true);
    addEventListener("keydown", k, true);
    return () => {
      removeEventListener("pointerdown", d, true);
      removeEventListener("keydown", k, true);
    };
  }, [open]);
  useLayoutEffect(() => {
    const e = ref.current;
    if (!show || !e) return;
    const r = e.getBoundingClientRect(),
      over = r.right > innerWidth - 12 ? innerWidth - 12 - r.right : r.left < 12 ? 12 - r.left : 0;
    if (over) e.style.marginLeft = `${over}px`;
    const b = e.parentElement!.getBoundingClientRect();
    // A sheet on a phone, and a menu whose page opens it upwards, have their place already.
    if (getComputedStyle(e).position === "absolute" && r.top >= b.bottom) {
      const f = fit(r.height, b.top, b.bottom, ...seen(e));
      if (f.up) e.dataset.up = "1";
      if (f.max) e.style.maxHeight = `${f.max}px`;
    }
    if (!still())
      e.animate({ opacity: [0, 1], scale: [0.92, 1], translate: ["0 -8px", "0 0"] }, { duration: 340, easing: SPRING });
  }, [show]);
  return show ? (
    <div
      ref={ref}
      class={`pop ${at} ${cls}`}
      style={{ width: w }}
      role={list ? "listbox" : undefined}
      aria-label={list}
    >
      {children}
    </div>
  ) : null;
}
// Glide is a group with one mark behind the chosen item; the mark slides there instead of jumping.
export function Glide({
  cls = "",
  label,
  children,
  nav,
}: {
  cls?: string;
  label?: string;
  children: ComponentChildren;
  nav?: boolean;
}) {
  const box = useRef<HTMLElement>(null),
    mark = useRef<HTMLElement>(null),
    seen = useRef(false);
  const place = (jump: boolean) => {
    const m = mark.current,
      a = box.current?.querySelector<HTMLElement>(
        ":scope>[aria-pressed=true],:scope>[aria-current=true],:scope>[aria-current=page]",
      );
    if (!m) return;
    if (!a) {
      m.style.opacity = "0";
      seen.current = false;
      return;
    }
    if (jump || !seen.current) m.style.transition = "none";
    m.style.opacity = "1";
    m.style.width = a.offsetWidth + "px";
    m.style.height = a.offsetHeight + "px";
    m.style.transform = `translate(${a.offsetLeft}px,${a.offsetTop}px)`;
    void m.offsetWidth;
    m.style.transition = "";
    seen.current = true;
  };
  useLayoutEffect(() => place(false));
  useEffect(() => {
    let first = true;
    const q = new ResizeObserver(() => {
      if (first) return void (first = false);
      place(true);
    });
    q.observe(box.current!);
    return () => q.disconnect();
  }, []);
  const T = (nav ? "nav" : "span") as "span";
  return (
    <T class={`glide ${cls}`} role={nav ? undefined : "group"} aria-label={label} ref={box}>
      <i class="mk" ref={mark} />
      {children}
    </T>
  );
}
export const Seg = ({ v, of, set }: { v: string; of: string[]; set?: (x: string) => void }) => {
  const [s, x] = useState(v);
  const cur = set ? v : s;
  return (
    <Glide cls="seg">
      {of.map((o) => (
        <button type="button" aria-pressed={o === cur} onClick={() => (set ?? x)(o)}>
          {o}
        </button>
      ))}
    </Glide>
  );
};
export const Switch = ({ on, set, label }: { on: boolean; set?: (x: boolean) => void; label: string }) => {
  const [s, x] = useState(on);
  const cur = set ? on : s;
  return (
    <button
      type="button"
      class="sw"
      role="switch"
      aria-checked={cur}
      aria-label={label}
      onClick={() => (set ?? x)(!cur)}
    >
      <i />
    </button>
  );
};

/** Row is one line of a list: a picture, a name with a line under it, and its values at the right. href or on make it open something. */
export const Row = ({
  lead,
  t,
  d,
  right,
  on,
  href,
  cls = "",
}: {
  lead?: ComponentChildren;
  t: ComponentChildren;
  d?: ComponentChildren;
  right?: ComponentChildren;
  on?: () => void;
  href?: string;
  cls?: string;
}) => {
  const b = (
    <>
      <b class="cut">{t}</b>
      {d && <span class="d cut">{d}</span>}
    </>
  );
  return (
    <div class={`row ${on || href ? "go" : ""} ${cls}`}>
      {lead}
      {href ? (
        <a class="tx" href={href} onClick={on}>
          {b}
        </a>
      ) : on ? (
        <button type="button" class="tx" onClick={on}>
          {b}
        </button>
      ) : (
        <div class="tx">{b}</div>
      )}
      {right && <span class="rt">{right}</span>}
    </div>
  );
};
