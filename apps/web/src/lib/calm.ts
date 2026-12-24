// What the calm view needs to know besides who works: who just finished, and its keys.
const busy = (s?: { status: string }) => s?.status === "working" || s?.status === "needs_you";

/** finished is the ids that were working before and are not now. */
export const finished = (
  before: Record<string, { status: string }>,
  after: Record<string, { status: string }>,
): string[] => Object.keys(before).filter((id) => busy(before[id]) && after[id] && !busy(after[id]));

type FullDoc = { fullscreenElement: Element | null; exitFullscreen(): Promise<void> };
/** toggleFull fills the screen with el, or leaves it when something already does. */
export function toggleFull(el: { requestFullscreen(): Promise<void> } | null, doc: FullDoc): Promise<void> {
  if (doc.fullscreenElement) return doc.exitFullscreen();
  return el ? el.requestFullscreen().catch(() => {}) : Promise.resolve();
}

/** calmKey is what a key does there. While it fills the screen Escape is the browser's own way out. */
export function calmKey(
  e: { key: string; ctrlKey?: boolean; metaKey?: boolean; altKey?: boolean },
  typing: boolean,
  full: boolean,
): "full" | "leave" | "reply" | "" {
  if (e.key === "Escape") return full ? "" : "leave";
  if (typing || e.ctrlKey || e.metaKey || e.altKey) return "";
  if (e.key === "f" || e.key === "F") return "full";
  return e.key === "ArrowUp" ? "reply" : "";
}
