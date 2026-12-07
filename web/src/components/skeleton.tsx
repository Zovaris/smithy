import { Skeleton as Sk } from "@zovaris/sephiro/skeleton";
import "@zovaris/sephiro/css/skeleton.css";
import { useEffect, useState } from "preact/hooks";
import "./skeleton.css";

// A loading view shows its own shape after SKELETON_DELAY: a load faster than that (the Doherty
// threshold) shows nothing at all. The wait is a timer, not CSS, so it holds under reduced motion
// too, where only the shimmer stops.
export const SKELETON_DELAY = 150;
export type Shape = "list" | "board" | "form";

function useWait(ms = SKELETON_DELAY) {
  const [on, set] = useState(false);
  useEffect(() => {
    const t = setTimeout(() => set(true), ms);
    return () => clearTimeout(t);
  }, []);
  return on;
}

// Skeleton is a whole page (or block) in the shape of what loads: a list, a board or a form.
export function Skeleton({ shape, label, page = true }: { shape: Shape; label: string; page?: boolean }) {
  const on = useWait();
  const body = on ? <Sk.Page shape={shape} label={label} delay={0} /> : <div class="sk-wait" aria-busy="true" />;
  return page ? <section class="page">{body}</section> : body;
}

// Rows is the small one: n placeholder rows where a list, a transcript or a panel section will be.
// "row" is a mark, a line and a short value (a session or log row); "text" is paragraph lines.
export function Rows({ n = 5, label, kind = "row" }: { n?: number; label: string; kind?: "row" | "text" }) {
  const on = useWait();
  if (!on) return <div class="sk-wait" aria-busy="true" />;
  return (
    <div class={"skr " + kind} role="status" aria-busy="true" aria-label={label}>
      {Array.from({ length: n }, (_, i) => (
        <div class="skr-r" key={i}>
          {kind === "row" && <Sk width={8} height={8} />}
          <Sk height={10} width={kind === "text" ? `${[92, 78, 86, 60, 70][i % 5]}%` : `${[58, 44, 66, 50, 38][i % 5]}%`} />
          {kind === "row" && <><span class="sp" /><Sk height={10} width={28} /></>}
        </div>
      ))}
    </div>
  );
}
