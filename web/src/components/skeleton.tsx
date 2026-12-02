import { Skeleton as Sk } from "@zovaris/sephiro/skeleton";
import "@zovaris/sephiro/css/skeleton.css";

// A loading page shows its own shape after SKELETON_DELAY: a load faster than that (the Doherty
// threshold) shows nothing at all. Sephiro's Skeleton.Page draws the shape and waits in CSS.
export const SKELETON_DELAY = 150;
export type Shape = "list" | "board" | "form";

export function Skeleton({ shape, label, page = true }: { shape: Shape; label: string; page?: boolean }) {
  const body = <Sk.Page shape={shape} label={label} delay={SKELETON_DELAY} />;
  return page ? <section class="page">{body}</section> : body;
}
