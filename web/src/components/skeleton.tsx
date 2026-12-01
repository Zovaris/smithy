import { useEffect, useState } from "preact/hooks";
import "./skeleton.css";

// A loading page shows its own shape, grey and still, after SKELETON_DELAY: a load faster than
// that (the Doherty threshold) shows nothing at all. The CSS lays the cards out per shape.
export const SKELETON_DELAY = 150;
export type Shape = "list" | "board" | "form";

export const skeleton = (s: Shape) => ({ cols: s === "board" ? 4 : 0, rows: s === "list" ? 5 : s === "board" ? 3 : 0, fields: s === "form" ? 4 : 0 });

export function Skeleton({ shape, label, page = true }: { shape: Shape; label: string; page?: boolean }) {
  const [on, set] = useState(false);
  useEffect(() => {
    const t = setTimeout(() => set(true), SKELETON_DELAY);
    return () => clearTimeout(t);
  }, []);
  if (!on) return null;
  const k = skeleton(shape);
  const body = (
    <div class={"skel-wrap " + shape} role="status" aria-busy="true" aria-label={label}>
      {Array.from({ length: k.rows * (k.cols || 1) + k.fields }, () => <i><b /><b /></i>)}
    </div>
  );
  return page ? <section class={"page" + (shape === "board" ? " wide" : "")}><i class="skel-h" />{body}</section> : body;
}
