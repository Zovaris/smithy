// What the app tells you about something that happened. The notices themselves pile at the top
// (kit/toasts.tsx), loaded with the frame. A failure and an Undo stay long enough to act on them.
import { swap, toast, type Toast } from "../kit/notices";

export const TOAST_MS = 5200;
export type Tone = "ok" | "warn" | "fail" | "load";

// toneOf reads a plain message's kind from its words: a failure, a warning, something still running
// (ends with "…"), or else a success.
export function toneOf(title: string): Tone {
  if (/^(error:|could not|failed|cannot)/i.test(title)) return "fail";
  if (/^warning/i.test(title)) return "warn";
  if (/(…|\.\.\.)$/.test(title) || /^sync/i.test(title)) return "load";
  return "ok";
}

// One thing in progress at a time: its result takes its place.
let busy = 0;
const show = (x: Omit<Toast, "id">) => {
  if (x.k !== "load" && busy) {
    swap(busy, x);
    busy = 0;
  } else {
    const id = toast(x);
    if (x.k === "load") busy = id;
  }
};

export const notify = async (title: string) => {
  if (document.querySelector(".calm")) return;
  const k = toneOf(title);
  show({
    k,
    t: title.replace(/^error: /, "").replace(/^./, (c) => c.toUpperCase()),
    ms: k === "load" ? 0 : k === "ok" ? TOAST_MS : 9000,
  });
};
/** tell is a notice about someone: a bot or a session, whose tile it comes out of. */
export const tell = (x: Omit<Toast, "id">) => void toast(x);

export async function notifyUndo(title: string, onUndo: () => void) {
  toast({ k: "ok", t: title, ms: 7000, act: ["Undo", onUndo] });
}

// why is a caught failure's message.
export const why = (x: unknown) => (x instanceof Error ? x.message : String(x ?? ""));

// notifyError shows that something the user asked for failed; fails is its .catch for an action.
export async function notifyError(title: string, cause?: unknown) {
  show({ k: "fail", t: title, d: cause == null ? undefined : why(cause) || undefined, ms: 9000 });
}
export const fails = (title: string) => (x: unknown) => void notifyError(title, x);
