// Notices, one over another. The newest is in front and the ones behind show their edge; pointing at
// them (or a tap, or the keyboard) opens the pile into a list and stops the clocks. Everything moves
// with CSS transitions, so a notice that arrives, leaves or is caught half way turns from where it is.
import { createPortal } from "preact/compat";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { onToasts, type Toast, toasts, untoast } from "./notices";
import { still } from "./move";
import { Btn, I, Who } from "./kit";
const GAP = 10,
  PEEK = 11,
  SEEN = 3;
function One({
  t,
  i,
  y,
  h,
  open,
  hold,
  gone,
  end,
  size,
}: {
  t: Toast;
  i: number;
  y: number;
  h: number;
  open: boolean;
  hold: boolean;
  gone: boolean;
  end: () => void;
  size: (n: number) => void;
}) {
  const r = useRef<HTMLLIElement>(null),
    left = useRef(0),
    k = useRef(""),
    [on, setOn] = useState(still()),
    c = t.bot || t.agent;
  // where it comes from: the tile of who sends it
  const from = useRef(0);
  useLayoutEffect(() => {
    const e = r.current!,
      s = t.tile && document.querySelector(`.dock [data-tile="${CSS.escape(t.tile)}"]`)?.getBoundingClientRect();
    from.current = s ? (s.left + s.width / 2 - innerWidth / 2) * 0.55 : 0;
    e.style.setProperty("--fx", from.current + "px");
    void e.offsetWidth;
    setOn(true);
  }, []);
  useLayoutEffect(() => {
    const e = r.current!;
    size((e.firstElementChild as HTMLElement).offsetHeight);
  }, [t.t, t.d, t.k]);
  useEffect(() => {
    if (k.current !== t.k) {
      k.current = t.k;
      left.current = t.ms ?? 5200;
    }
    if (hold || gone || t.k === "load" || t.ms === 0) return;
    const a = performance.now(),
      id = setTimeout(end, left.current);
    return () => {
      clearTimeout(id);
      left.current = Math.max(900, left.current - (performance.now() - a));
    };
  }, [hold, gone, t.k]);
  // a flick up or to a side sends it away; down it only gives a little
  const drag = useRef<{ x: number; y: number; t: number; ax: "" | "x" | "y"; d: number } | null>(null);
  const down = (e: PointerEvent) => {
    if (e.button || (e.target as Element).closest("button") || (!open && i)) return;
    drag.current = { x: e.clientX, y: e.clientY, t: performance.now(), ax: "", d: 0 };
    r.current!.setPointerCapture(e.pointerId);
  };
  const move = (e: PointerEvent) => {
    const g = drag.current;
    if (!g) return;
    const dx = e.clientX - g.x,
      dy = e.clientY - g.y;
    if (!g.ax) {
      if (Math.hypot(dx, dy) < 5) return;
      g.ax = Math.abs(dx) > Math.abs(dy) ? "x" : "y";
      r.current!.dataset.drag = "1";
    }
    g.d = g.ax === "x" ? dx : dy < 0 ? dy : Math.sqrt(dy) * 1.6;
    r.current!.style.setProperty(g.ax === "x" ? "--dx" : "--dy", g.d + "px");
    r.current!.style.setProperty(
      "--fade",
      String(g.ax === "x" || dy < 0 ? Math.max(0.25, 1 - Math.abs(g.d) / 260) : 1),
    );
  };
  const up = () => {
    const g = drag.current,
      e = r.current!;
    drag.current = null;
    if (!g) return;
    delete e.dataset.drag;
    const v = Math.abs(g.d) / (performance.now() - g.t);
    if (g.ax && (g.ax === "x" || g.d < 0) && (Math.abs(g.d) > 56 || (v > 0.35 && Math.abs(g.d) > 14))) {
      e.dataset.flick = g.ax;
      e.style.setProperty(g.ax === "x" ? "--dx" : "--dy", (g.ax === "x" ? Math.sign(g.d) * 340 : -120) + "px");
      e.style.setProperty("--fade", "0");
      return end();
    }
    e.style.setProperty("--dx", "0px");
    e.style.setProperty("--dy", "0px");
    e.style.setProperty("--fade", "1");
  };
  const front = i === 0,
    st = open || front ? "" : " under";
  return (
    <li
      ref={r}
      class={`toast ${t.k}${st}`}
      data-on={on ? "1" : undefined}
      data-gone={gone ? "1" : undefined}
      inert={gone || undefined}
      style={{
        "--y": `${open ? y : i * PEEK}px`,
        "--s": open ? 1 : 1 - i * 0.05,
        "--h": h ? `${h}px` : "auto",
        zIndex: 20 - i,
        "--o": i < SEEN || open ? 1 : 0,
      }}
      onPointerDown={down}
      onPointerMove={move}
      onPointerUp={up}
      onPointerCancel={up}
    >
      <div class="tb">
        <span class="lead" key={c ? "who" : t.k}>
          {c ? (
            <Who bot={t.bot} agent={t.agent} z={34} />
          ) : t.k === "load" ? (
            <i class="spin" />
          ) : (
            <span class="ti">
              <I n={t.icon ?? (t.k === "ok" ? "check" : t.k === "news" ? "bell" : "warn")} z={16} />
            </span>
          )}
        </span>
        <div class="tx" key={t.t}>
          <b>{t.t}</b>
          {t.d && <span class="d">{t.d}</span>}
        </div>
        {t.act && (
          <Btn
            s
            on={() => {
              t.act![1]();
              end();
            }}
          >
            {t.act[0]}
          </Btn>
        )}
        <button type="button" class="ib s" aria-label={"Dismiss: " + t.t} title="Dismiss" onClick={end}>
          <I n="x" z={14} />
        </button>
      </div>
    </li>
  );
}
// They live in the page, or in the window that is open: a browser draws an open window over everything
// else and takes no key or touch outside it, so a notice left in the page would not be seen.
const home = typeof document === "undefined" ? null : document.createElement("div");
function rehome() {
  const to = [...document.querySelectorAll("dialog[open]")].at(-1) ?? document.body;
  if (!home || home.parentNode === to) return;
  // moveBefore keeps what is moving; append is for a browser without it, or a window already gone.
  if (home.isConnected && "moveBefore" in to)
    (to as ParentNode & { moveBefore: typeof to.insertBefore }).moveBefore(home, null);
  else to.append(home);
  if (to !== document.body) to.addEventListener("close", rehome, { once: true });
}
/** said is what a screen reader hears of the notices: each one once, and again when it turns into its result. */
export function said(seen: Map<number, string>, l: Toast[]): { say: string; now: string } {
  const fresh = l.filter((t) => seen.get(t.id) !== t.k);
  seen.clear();
  l.forEach((t) => seen.set(t.id, t.k));
  const words = (x: Toast[]) => x.map((t) => [t.t, t.d].filter(Boolean).join(". ")).join(". ");
  return { say: words(fresh.filter((t) => t.k !== "fail")), now: words(fresh.filter((t) => t.k === "fail")) };
}
export function Toasts() {
  const [, tick] = useState(0);
  useEffect(() => onToasts(() => tick((n) => n + 1)), []);
  useLayoutEffect(rehome, [toasts[0]?.id]);
  const seen = useRef(new Map<number, string>());
  const [words, setWords] = useState({ say: "", now: "" });
  useEffect(() => {
    const x = said(seen.current, toasts);
    if (x.say || x.now) setWords(x);
  }, [toasts.map((t) => t.id + t.k).join()]);
  const [open, setOpen] = useState(false),
    [gone, setGone] = useState<number[]>([]),
    [hs, setHs] = useState<Record<number, number>>({}),
    [away, setAway] = useState(document.hidden),
    r = useRef<HTMLOListElement>(null),
    at = useRef<Record<number, number>>({});
  const end = (id: number) => {
    if (still()) return untoast(id);
    setGone((g) => (g.includes(id) ? g : [...g, id]));
    setTimeout(() => {
      untoast(id);
      setGone((g) => g.filter((x) => x !== id));
    }, 320);
  };
  const live = toasts.filter((t) => !gone.includes(t.id)),
    wide = open && live.length > 1;
  useEffect(() => {
    const v = () => setAway(document.hidden),
      d = (e: Event) => {
        if (!r.current?.contains(e.target as Node)) setOpen(false);
      };
    document.addEventListener("visibilitychange", v);
    addEventListener("pointerdown", d, true);
    return () => {
      document.removeEventListener("visibilitychange", v);
      removeEventListener("pointerdown", d, true);
    };
  }, []);
  useEffect(() => {
    if (!live.length) setOpen(false);
  }, [live.length]);
  let y = 0;
  const top = live[0] ? (hs[live[0].id] ?? 0) : 0;
  const list = (
    <ol
      class={`toasts ${wide ? "wide" : ""}`}
      ref={r}
      onPointerEnter={(e) => e.pointerType === "mouse" && setOpen(true)}
      onPointerLeave={(e) => e.pointerType === "mouse" && setOpen(false)}
      onClick={(e) => {
        if (!(e.target as Element).closest("button")) setOpen(true);
      }}
      onFocusIn={(e) => (e.target as Element).matches(":focus-visible") && setOpen(true)}
      onFocusOut={(e) =>
        !r.current?.contains(e.relatedTarget as Node) && !r.current?.matches(":hover") && setOpen(false)
      }
    >
      {toasts.map((t) => {
        const out = gone.includes(t.id),
          i = out ? (at.current[t.id] ?? 0) : live.indexOf(t);
        at.current[t.id] = i;
        const me = y;
        if (!out) y += (hs[t.id] ?? 0) + GAP;
        return (
          <One
            key={t.id}
            t={t}
            i={i}
            y={me}
            h={wide || i === 0 ? (hs[t.id] ?? 0) : top}
            open={wide}
            hold={open || away}
            gone={out}
            end={() => end(t.id)}
            size={(n) => setHs((h) => (h[t.id] === n ? h : { ...h, [t.id]: n }))}
          />
        );
      })}
    </ol>
  );
  return createPortal(
    <>
      <p class="sr" role="status">
        {words.say}
      </p>
      <p class="sr" role="alert">
        {words.now}
      </p>
      {toasts.length > 0 && <section aria-label="Notices">{list}</section>}
    </>,
    home!,
  );
}
