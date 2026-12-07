import { h, render } from "preact";

// Toasts use Sephiro's ToastViewport (sonner), loaded on the first toast so the first load stays
// small. They stack top-right under the header, three at most; the same text again counts up on
// the toast already showing instead of stacking a copy. An error stays until closed.
export const TOAST_MS = 5000;
export const TOAST_POSITION = "top-right";
export const TOAST_OFFSET = { top: 64, right: 16 };

const shown = new Map<string, { n: number; at: number }>();

// counted is the toast for title now: its id (the title) and its text, "×n" on a repeat within
// TOAST_MS of the last one.
export function counted(title: string, now = Date.now()): { id: string; text: string } {
  const was = shown.get(title);
  const n = was && now - was.at < TOAST_MS ? was.n + 1 : 1;
  shown.set(title, { n, at: now });
  return { id: title, text: n > 1 ? `${title} ×${n}` : title };
}

export const undoToast = (onUndo: () => void) => ({ duration: TOAST_MS, action: { label: "Undo", onClick: onUndo } });

let ready: Promise<typeof import("@zovaris/sephiro/toast")> | undefined;

function load() {
  ready ??= Promise.all([import("@zovaris/sephiro/toast"), import("@zovaris/sephiro/css/toast.css")]).then(([m]) => {
    const host = document.body.appendChild(document.createElement("div"));
    render(h(m.ToastViewport, { position: TOAST_POSITION, offset: TOAST_OFFSET, mobileOffset: TOAST_OFFSET, closeButton: false, visibleToasts: 3 }), host);
    return m;
  });
  return ready;
}

export const notify = async (title: string) => {
  const m = await load();
  const c = counted(title);
  m.toast(c.text, { id: c.id, duration: TOAST_MS });
};

export async function notifyUndo(title: string, onUndo: () => void) {
  const m = await load();
  m.toast(title, undoToast(onUndo));
}

// errorToast is a failure's toast: it stays until closed, with the cause under the title.
export const errorToast = (description?: string) => ({ duration: Infinity, closeButton: true, description });

// why is a caught failure's message.
export const why = (x: unknown) => (x instanceof Error ? x.message : String(x ?? ""));

// notifyError shows that something the user asked for failed; fails is its .catch for an action.
export async function notifyError(title: string, cause?: unknown) {
  const m = await load();
  m.toast.error(title, errorToast(cause == null ? undefined : why(cause) || undefined));
}
export const fails = (title: string) => (x: unknown) => void notifyError(title, x);
