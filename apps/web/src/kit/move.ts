// Motion helpers. Everything starts from where the thing is now, so a click in the middle of a
// movement turns it around instead of making it jump, and nothing on the screen stops answering.
const spring = (d: number) => {
  const out: string[] = [];
  for (let i = 0; i <= 40; i++) {
    const t = i / 40,
      w = 9;
    out.push(
      (
        1 -
        Math.exp(-w * d * t) *
          (Math.cos(w * Math.sqrt(1 - d * d) * t) + (d / Math.sqrt(1 - d * d)) * Math.sin(w * Math.sqrt(1 - d * d) * t))
      ).toFixed(4),
    );
  }
  out[40] = "1";
  return `linear(${out.join(",")})`;
};
export const SPRING = spring(0.86),
  OUT = "cubic-bezier(.2,.8,.2,1)";
export const still = () =>
  matchMedia("(prefers-reduced-motion: reduce)").matches || document.documentElement.dataset.still === "1";
const rects = new Map<string, DOMRect>();
export const keep = (k: string, el?: Element | null) => {
  if (el) rects.set(k, el.getBoundingClientRect());
  else rects.delete(k);
};
export const kept = (k: string) => rects.get(k);
// moveFrom plays el from an earlier place to the one it has now.
export function moveFrom(el: HTMLElement | null, from?: DOMRect, ms = 520, scale = false) {
  if (!el || !from || still()) return;
  el.getAnimations()
    .filter((a) => a.id === "move")
    .forEach((a) => a.cancel());
  const to = el.getBoundingClientRect();
  if (!to.width) return;
  const s = scale ? from.width / to.width : 1,
    x = scale ? from.left - to.left : from.left + from.width / 2 - to.left - to.width / 2,
    y = from.top - to.top;
  if (Math.abs(x) < 1 && Math.abs(y) < 1 && Math.abs(s - 1) < 0.01) return;
  el.animate(
    [
      { transformOrigin: "0 0", transform: `translate(${x}px,${y}px) scale(${s})` },
      { transformOrigin: "0 0", transform: "none" },
    ],
    { duration: ms, easing: SPRING, id: "move" },
  );
}
export function enter(el: Element | null, x = 0, y = 10, delay = 0, ms = 300) {
  if (!el || still()) return;
  el.animate(
    !x && !y
      ? [{ opacity: 0 }, { opacity: 1 }]
      : [
          { opacity: 0, transform: `translate(${x}px,${y}px)` },
          { opacity: 1, transform: "none" },
        ],
    { duration: ms, delay, easing: OUT, fill: "backwards" },
  );
}
// leave fades a copy of what was there, over what comes: the page itself has already changed.
export function leave(view: HTMLElement | null, host: HTMLElement | null) {
  if (!view || !host || still()) return;
  host.querySelectorAll(".ghost").forEach((g) => g.remove());
  const tops = [...view.querySelectorAll<HTMLElement>("[data-scroll]")].map(
      (e) => [e.dataset.scroll, e.scrollTop] as const,
    ),
    real = view.querySelector<HTMLElement>(".slot");
  const g = view.cloneNode(true) as HTMLElement;
  g.querySelectorAll<HTMLElement>(".slot").forEach((n) => {
    n.style.height = `${real?.offsetHeight ?? 0}px`;
    n.replaceChildren();
  });
  g.classList.add("ghost");
  g.classList.remove("view");
  g.inert = true;
  g.setAttribute("aria-hidden", "true");
  host.append(g);
  for (const [k, t] of tops) {
    const e = g.querySelector<HTMLElement>(`[data-scroll="${k}"]`);
    if (e) e.scrollTop = t;
  }
  g.animate([{ opacity: 1 }, { opacity: 0 }], { duration: 110, easing: "ease-out", fill: "forwards" }).finished.finally(
    () => g.remove(),
  );
}

if (typeof document !== "undefined") document.documentElement.style.setProperty("--spring", SPRING);

/** depart is called while the old view is still there: it remembers where the things that travel are, and fades a copy of it. */
export function depart(view: HTMLElement | null, host: HTMLElement | null): void {
  view?.querySelectorAll<HTMLElement>("[data-fly]").forEach((e) => keep(e.dataset.fly!, e));
  leave(view, host);
}
/** arrive brings a view in: what is marked data-in rises in order, and what is marked data-fly comes from where it was. */
export function arrive(root: HTMLElement | null): void {
  if (!root) return;
  const all = [...(root.matches("[data-in]") ? [root] : []), ...root.querySelectorAll<HTMLElement>("[data-in]")];
  for (const e of all) enter(e, 0, 8, 30 + Number(e.dataset.in) * 24, 260);
  root.querySelectorAll<HTMLElement>("[data-fly]").forEach((e) => {
    const k = e.dataset.fly!;
    moveFrom(e, kept(k), k === "hero" ? 560 : 520, k === "hero");
    keep(k);
  });
}
