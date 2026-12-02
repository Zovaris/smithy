import { h, render } from "preact";

// Toasts use Sephiro's ToastViewport (sonner), loaded on the first toast so the first load stays
// small. They stack bottom-right, lifted above the composer so the send button stays clear.
export const TOAST_MS = 5000;
export const TOAST_OFFSET = { bottom: 112, right: 16 };

export const undoToast = (onUndo: () => void) => ({ duration: TOAST_MS, action: { label: "Undo", onClick: onUndo } });

let ready: Promise<typeof import("@zovaris/sephiro/toast")> | undefined;

function load() {
  ready ??= Promise.all([import("@zovaris/sephiro/toast"), import("@zovaris/sephiro/css/toast.css")]).then(([m]) => {
    const host = document.body.appendChild(document.createElement("div"));
    render(h(m.ToastViewport, { position: "bottom-right", offset: TOAST_OFFSET, mobileOffset: TOAST_OFFSET, closeButton: false, visibleToasts: 3 }), host);
    return m;
  });
  return ready;
}

export const notify = async (title: string) => (await load()).toast(title);

export async function notifyUndo(title: string, onUndo: () => void) {
  const m = await load();
  m.toast(title, undoToast(onUndo));
}
