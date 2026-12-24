// What leaves takes its place with it: a row that goes folds and the ones below come up; one that
// arrives opens its room first. And Stay keeps a layer on screen until its way out has played.
import type { ComponentChildren } from "preact";
import { useLayoutEffect, useRef, useState } from "preact/hooks";
import { OUT, still } from "./move";
const LISTS = ".box>div,.grp>div,.home section,.home section>div,.zone,.pop .ls,.srv,.sks",
  ROWS = ".row,.dec.row1,.zone article,.srv>section,.sk";
export function settle() {
  new MutationObserver((ms) => {
    if (still()) return;
    const by = new Map<Element, { add: HTMLElement[]; cut: [HTMLElement, Node | null][] }>();
    for (const m of ms) {
      const box = m.target as Element;
      if (!(box instanceof HTMLElement) || !box.isConnected || !box.matches(LISTS)) continue;
      const e = by.get(box) ?? { add: [], cut: [] };
      by.set(box, e);
      m.addedNodes.forEach(
        (n) => n instanceof HTMLElement && n.matches(ROWS) && !n.classList.contains("going") && e.add.push(n),
      );
      m.removedNodes.forEach(
        (n) =>
          n instanceof HTMLElement &&
          n.matches(ROWS) &&
          !n.classList.contains("going") &&
          !n.isConnected &&
          e.cut.push([n, m.nextSibling]),
      );
    }
    for (const [box, { add, cut }] of by) {
      const fresh = add.filter((n) => n.isConnected && !cut.some(([c]) => c === n));
      if (fresh.length + cut.length > 2 || !fresh.length === !cut.length) continue;
      for (const n of fresh) fold(n, true);
      for (const [n, next] of cut) {
        const g = n.cloneNode(true) as HTMLElement;
        g.classList.add("going");
        g.inert = true;
        g.setAttribute("aria-hidden", "true");
        box.insertBefore(g, next?.parentNode === box ? next : box.querySelector(":scope>.hov"));
        fold(g, false).finished.finally(() => g.remove());
      }
    }
  }).observe(document.body, { childList: true, subtree: true });
}
function fold(e: HTMLElement, open: boolean) {
  const s = getComputedStyle(e),
    full = {
      height: e.offsetHeight + "px",
      paddingTop: s.paddingTop,
      paddingBottom: s.paddingBottom,
      opacity: 1,
      overflow: "clip",
    },
    none = { height: "0px", paddingTop: "0px", paddingBottom: "0px", opacity: 0, overflow: "clip" };
  e.style.minHeight = "0";
  const a = e.animate(open ? [none, full] : [full, { ...none, opacity: 0, offset: 1 }], {
    duration: open ? 300 : 260,
    easing: OUT,
    fill: open ? "none" : "forwards",
  });
  if (open) a.finished.finally(() => (e.style.minHeight = ""));
  return a;
}
export function Stay({
  on,
  children,
  out,
  ms = 160,
}: {
  on: boolean;
  children: ComponentChildren;
  out: Keyframe[];
  ms?: number;
}) {
  const r = useRef<HTMLDivElement>(null),
    [show, setShow] = useState(on),
    last = useRef(children);
  if (on) last.current = children;
  useLayoutEffect(() => {
    if (on) return setShow(true);
    const e = r.current?.firstElementChild as HTMLElement | null;
    if (!e || still()) return setShow(false);
    e.inert = true;
    const a = e.animate(out, { duration: ms, easing: "cubic-bezier(.4,0,1,1)", fill: "forwards" });
    a.finished.then(() => setShow(false)).catch(() => {});
    return () => {
      a.cancel();
      e.inert = false;
    };
  }, [on]);
  return on || show ? (
    <div style={{ display: "contents" }} ref={r}>
      {on ? children : last.current}
    </div>
  ) : null;
}
