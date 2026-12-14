import { useEffect, useState } from "preact/hooks";
import { Spinner } from "@zovaris/sephiro/spinner";
import "@zovaris/sephiro/css/spinner.css";
import "./loading.css";

// LOAD_DELAY is how long a load shows nothing: a faster one never flashes a loader.
export const LOAD_DELAY = 300;

// Loading is the one loading state of every view that reads data, shown after LOAD_DELAY. A whole
// page draws a 2px line sliding under the head and leaves the content empty; a section draws one
// muted row at its left edge, a small spinner and the label. Under reduced motion only the text stays.
export function Loading({ label, page = true }: { label: string; page?: boolean }) {
  const [on, set] = useState(false);
  useEffect(() => {
    const t = setTimeout(() => set(true), LOAD_DELAY);
    return () => clearTimeout(t);
  }, []);
  if (page)
    return (
      <section class="page" role="status" aria-busy="true" aria-label={label}>
        {on && (
          <>
            <div class="ld-line" aria-hidden="true" />
            <p class="ld-still">{label}…</p>
          </>
        )}
      </section>
    );
  return (
    <div class="ld-row" role="status" aria-busy="true" aria-label={label}>
      {on && (
        <>
          <Spinner size="md" className="ld-spin" />
          {label}…
        </>
      )}
    </div>
  );
}
