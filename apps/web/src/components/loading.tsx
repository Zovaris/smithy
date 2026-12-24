import { useEffect, useState } from "preact/hooks";
import "./loading.css";

// LOAD_DELAY is how long a load shows nothing: a faster one never flashes a loader.
export const LOAD_DELAY = 300;

// Loading is the one loading state of every view that reads data: nothing for LOAD_DELAY, then a
// quiet line where the content will be. page holds the whole page's place.
export function Loading({ label, page = true }: { label: string; page?: boolean }) {
  const [on, set] = useState(false);
  useEffect(() => {
    const t = setTimeout(() => set(true), LOAD_DELAY);
    return () => clearTimeout(t);
  }, []);
  const T = page ? "section" : "div";
  return (
    <T class={page ? "page" : undefined} role="status" aria-busy="true" aria-label={label}>
      {on && <p class="ld-q">{label}…</p>}
    </T>
  );
}
