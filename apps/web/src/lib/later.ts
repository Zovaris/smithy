// later holds back something that cannot be taken back for as long as its Undo is on screen. It
// still happens when the page closes first.
const waiting = new Set<() => void>();
let bound = false;

export function later(run: () => void, ms = 7000): () => void {
  if (!bound && typeof addEventListener === "function") {
    bound = true;
    addEventListener("pagehide", () => [...waiting].forEach((f) => f()));
  }
  const now = () => {
    clearTimeout(t);
    waiting.delete(now);
    run();
  };
  const t = setTimeout(now, ms);
  waiting.add(now);
  return () => {
    clearTimeout(t);
    waiting.delete(now);
  };
}
