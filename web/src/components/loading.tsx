import { useEffect, useState } from "preact/hooks";
import "./loading.css";

// LOAD_DELAY is how long a load shows nothing: a faster one never flashes a loader.
export const LOAD_DELAY = 300;

// Loading is the one loading state of every view that reads data: a small blinking square,
// centered, after LOAD_DELAY. The wait is a timer, so it holds under reduced motion too, where
// only the blink stops. page wraps it as a whole page.
export function Loading({ label, page = true }: { label: string; page?: boolean }) {
  const [on, set] = useState(false);
  useEffect(() => {
    const t = setTimeout(() => set(true), LOAD_DELAY);
    return () => clearTimeout(t);
  }, []);
  const body = <div class="loading" role="status" aria-busy="true" aria-label={label}>{on && <span class="ld-mark" aria-hidden="true" />}</div>;
  return page ? <section class="page">{body}</section> : body;
}
