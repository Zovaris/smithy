// The layer the big views of a session open in: its change, its history and its files. The same bar
// on the three, so one leads to the other.
import type { ComponentChildren } from "preact";
import { useEffect, useLayoutEffect, useRef } from "preact/hooks";
import { I, Seg } from "../../kit/kit";
import { enter } from "../../kit/move";
import { openCommits, openFiles, openPR, type Tool } from "../../lib/jump";
import "./layer.css";

const OF: [string, Tool["kind"], (id: string) => void][] = [
  ["Changes", "pr", openPR],
  ["Commits", "commits", openCommits],
  ["Files", "files", (id) => openFiles(id)],
];
type P = {
  id: string;
  kind: Tool["kind"];
  t: ComponentChildren;
  sub?: ComponentChildren;
  acts?: ComponentChildren;
  keys: [string, string][];
  close: () => void;
  children: ComponentChildren;
};
export function Layer({ id, kind, t, sub, acts, keys, close, children }: P) {
  const r = useRef<HTMLDialogElement>(null);
  useLayoutEffect(() => {
    const d = r.current!;
    const from = document.activeElement as HTMLElement | null;
    d.showModal();
    d.focus({ preventScroll: true });
    enter(d, 0, 24, 0, 320);
    return () => {
      d.close();
      from?.isConnected && from.focus({ preventScroll: true });
    };
  }, []);
  const shut = useRef(close);
  shut.current = close;
  useEffect(() => {
    const d = r.current!;
    // The view decides what Escape leaves: a search first, then itself.
    const on = (e: Event) => (e.preventDefault(), shut.current());
    d.addEventListener("cancel", on);
    return () => d.removeEventListener("cancel", on);
  }, []);
  const now = OF.find((x) => x[1] === kind)!;
  return (
    <dialog class="review ly" ref={r} tabIndex={-1} aria-label={now[0]}>
      <div class="ph">
        <Seg v={now[0]} of={OF.map((x) => x[0])} set={(v) => v !== now[0] && OF.find((x) => x[0] === v)![2](id)} />
        <div class="ly-t">
          <b class="cut">{t}</b>
          {sub && <span class="t3 cut">{sub}</span>}
        </div>
        <span class="sp" />
        {acts}
        <button type="button" class="ib ly-x" aria-label="Close" title="Close" onClick={close}>
          <I n="x" />
        </button>
      </div>
      {children}
      <div class="ly-keys" aria-hidden="true">
        {keys.map(([k, w]) => (
          <span>
            <kbd>{k}</kbd>
            {w}
          </span>
        ))}
      </div>
    </dialog>
  );
}
