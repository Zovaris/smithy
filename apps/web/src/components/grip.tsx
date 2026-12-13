import { setPref } from "../lib/prefs";
import "./grip.css";

// A panel's width limits: the sidebar's and the side panel's (px). Dragging under shut collapses it.
export const SIZES = {
  side: { def: 248, min: 200, max: 360, shut: 160 },
  rail: { def: 348, min: 280, max: 520, shut: 200 },
} as const;
export type Edge = keyof typeof SIZES;

export const clamp = (e: Edge, w: number) => Math.round(Math.min(SIZES[e].max, Math.max(SIZES[e].min, w)));
export const width = (e: Edge, saved: string) =>
  Number.isFinite(+saved) && +saved > 0 ? clamp(e, +saved) : SIZES[e].def;

// Grip is the drag handle on a panel's inner edge: a separator the pointer drags and the arrow keys
// move (16px, Home and End to the ends); a double click or Enter puts the default back. The width
// is kept per browser; dragging the sidebar past its minimum folds it away.
export default function Grip({
  edge,
  w: saved,
  onW,
  onShut,
}: {
  edge: Edge;
  w: number;
  onW: (w: number) => void;
  onShut: () => void;
}) {
  const z = SIZES[edge],
    w = saved || z.def,
    dir = edge === "side" ? 1 : -1;
  const set = (n: number) => (onW(n), setPref(edge + "-w", String(n)));
  const down = (e: PointerEvent) => {
    if (e.button) return;
    e.preventDefault();
    const el = e.currentTarget as HTMLElement,
      x0 = e.clientX,
      w0 = w,
      app = el.closest(".app");
    el.setPointerCapture(e.pointerId);
    app?.classList.add("resizing");
    let last = w0;
    const move = (m: PointerEvent) => {
      const raw = w0 + (m.clientX - x0) * dir;
      last = raw;
      onW(clamp(edge, raw));
    };
    const up = () => {
      el.removeEventListener("pointermove", move);
      app?.classList.remove("resizing");
      if (last >= z.shut) return set(clamp(edge, last));
      onW(w0);
      onShut();
    };
    el.addEventListener("pointermove", move);
    el.addEventListener("pointerup", up, { once: true });
    el.addEventListener("pointercancel", up, { once: true });
  };
  const key = (e: KeyboardEvent) => {
    const step = e.key === "ArrowRight" ? 16 * dir : e.key === "ArrowLeft" ? -16 * dir : 0;
    const to = step
      ? clamp(edge, w + step)
      : e.key === "Home"
        ? z.min
        : e.key === "End"
          ? z.max
          : e.key === "Enter"
            ? z.def
            : 0;
    if (!to) return;
    e.preventDefault();
    set(to);
  };
  return (
    <div
      class={"grip grip-" + edge}
      role="separator"
      tabIndex={0}
      aria-orientation="vertical"
      aria-label={edge === "side" ? "Resize sidebar" : "Resize side panel"}
      aria-valuemin={z.min}
      aria-valuemax={z.max}
      aria-valuenow={w}
      title="Drag to resize, double-click to reset"
      onPointerDown={down}
      onKeyDown={key}
      onDblClick={() => set(z.def)}
    />
  );
}
