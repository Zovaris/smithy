// How you like to be talked to: a card for each way, with the same answer as it would sound.
import { useRef } from "preact/hooks";
import type { Talk } from "../../lib/you";
import "./you.css";

export function TalkPick({ of, v, set, label }: { of: Talk[]; v: string; set: (v: string) => void; label: string }) {
  const root = useRef<HTMLDivElement>(null);
  const at = of.findIndex((t) => t.v === v);
  const key = (e: KeyboardEvent) => {
    const n = Number(e.key);
    const by = { ArrowDown: 1, ArrowRight: 1, ArrowUp: -1, ArrowLeft: -1 }[e.key] ?? 0;
    const to =
      n >= 1 && n <= of.length ? n - 1 : by ? (Math.max(at, by > 0 ? -1 : 0) + by + of.length) % of.length : -1;
    if (to < 0 || e.metaKey || e.ctrlKey || e.altKey) return;
    e.preventDefault();
    set(of[to].v);
    root.current?.querySelectorAll("button")[to]?.focus();
  };
  return (
    <div class="talks" role="radiogroup" aria-label={label} ref={root} onKeyDown={key}>
      {of.map((t, i) => (
        <button
          type="button"
          key={t.v}
          class="ro"
          role="radio"
          aria-checked={i === at}
          tabIndex={i === Math.max(at, 0) ? 0 : -1}
          onClick={() => set(t.v)}
        >
          <i />
          <span class="tx">
            <b>{t.t}</b>
            <q>{t.says}</q>
          </span>
        </button>
      ))}
    </div>
  );
}
