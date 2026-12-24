// /chill's pure parts: how finished toasts fade, which sessions just finished and the one status line.

// toastFade is the opacity of finished toast i of n (oldest first): the newest is whole, the older
// ones fade.
export const toastFade = (i: number, n: number) => [1, 0.7, 0.45][n - 1 - i] ?? 0.45;

const busy = (s?: { status: string }) => s?.status === "working" || s?.status === "needs_you";

// finished is the ids that were working before and are not now.
export const finished = (
  before: Record<string, { status: string }>,
  after: Record<string, { status: string }>,
): string[] => Object.keys(before).filter((id) => busy(before[id]) && after[id] && !busy(after[id]));

const kTok = (n: number) => (n >= 1000 ? (n / 1000).toFixed(1) + "k" : String(n));

// status is "verb · 1m 15s · 3.8k tok · 40 tok/s · 2 running"; tokens and the rate (liveRate) only
// once known; with nothing running, "all quiet".
export function status(
  t: { verb: string; start?: string; out?: number; tps?: string; running: number },
  now: number,
): string {
  if (!t.running) return "all quiet · 0 running";
  const parts = [t.verb];
  const secs = t.start ? Math.max(0, Math.floor((now - Date.parse(t.start)) / 1000)) : 0;
  if (t.start) parts.push(`${Math.floor(secs / 60)}m ${String(secs % 60).padStart(2, "0")}s`);
  if (t.out) parts.push(kTok(t.out) + " tok");
  if (t.tps) parts.push(t.tps);
  parts.push(t.running + " running");
  return parts.join(" · ");
}

// isAsk is an agent's question (it takes a free answer); a warden decision, a guard or a
// permission is a decision, and so are a call with a stored key and what a bot asks to confirm.
export const isAsk = (d: { id: string }) => !confirms(d) && !/^(decide|guard|perm|secret):/.test(d.id);

// confirms is what a bot asks a person to change: the mode, the model, a merge or a routine. It takes a button only.
export const confirms = (d: { id: string }) => /^(mode|model|pr|routine):/.test(d.id);

// IDLE_MS is how long the pointer rests before full-screen /chill hides it.
export const IDLE_MS = 3000;

type FullDoc = { fullscreenElement: Element | null; exitFullscreen(): Promise<void> };

// toggleFull puts el in full screen, or leaves full screen when something already is.
export function toggleFull(el: { requestFullscreen(): Promise<void> } | null, doc: FullDoc): Promise<void> {
  if (doc.fullscreenElement) return doc.exitFullscreen();
  return el ? el.requestFullscreen().catch(() => {}) : Promise.resolve();
}

// chillKey is what a key does over /chill: "full" for F, "leave" for Esc (unless full screen
// takes it first, the browser's own way out), "reply" for ↑, else "". Typing keeps its keys.
export function chillKey(
  e: { key: string; ctrlKey?: boolean; metaKey?: boolean; altKey?: boolean },
  typing: boolean,
  full: boolean,
): "full" | "leave" | "reply" | "" {
  if (e.key === "Escape") return full ? "" : "leave";
  if (typing || e.ctrlKey || e.metaKey || e.altKey) return "";
  if (e.key === "f" || e.key === "F") return "full";
  return e.key === "ArrowUp" ? "reply" : "";
}
