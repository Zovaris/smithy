import { h, render } from "preact";

// Toasts use Sephiro's island (SpringToaster), loaded on the first toast so the first load stays
// small. One island at a time, top-center under the title strip: a new toast morphs it in place,
// the same text again counts up on it, and each kind has its icon. Errors, sync and Undo stay
// until closed or acted on.
export const TOAST_MS = 5000;
export const TOAST_POSITION = "top-center";
export const TOAST_OFFSET = 56;

export type Tone = "success" | "warning" | "error" | "loading";

// toneOf reads a plain message's kind from its words: a failure, a warning, a sync still running
// (ends with "…"), or else a success.
export function toneOf(title: string): Tone {
  if (/^(error:|could not|failed|cannot)/i.test(title)) return "error";
  if (/^warning/i.test(title)) return "warning";
  if (/(…|\.\.\.)$/.test(title) || /^sync/i.test(title)) return "loading";
  return "success";
}

export const undoToast = (onUndo: () => void) => ({
  duration: TOAST_MS,
  action: {
    label: "Undo",
    onClick: () => {
      onUndo();
      return { title: "Undone", tone: "success" as const, action: null };
    },
  },
});

// errorToast is a failure's island: the cause under the title.
export const errorToast = (description?: string) => ({ description });

let ready: Promise<typeof import("@zovaris/sephiro/toast")> | undefined;

function load() {
  ready ??= Promise.all([
    import("@zovaris/sephiro/toast"),
    import("@zovaris/sephiro/css/toast.css"),
    import("./island.css"),
  ]).then(([m]) => {
    const host = document.body.appendChild(document.createElement("div"));
    render(h(m.SpringToaster, { position: TOAST_POSITION, offset: TOAST_OFFSET }), host);
    return m;
  });
  return ready;
}

export const notify = async (title: string) => {
  if (document.querySelector(".chill")) return;
  const m = await load();
  m.springToast(title, { tone: toneOf(title), duration: TOAST_MS });
};

export async function notifyUndo(title: string, onUndo: () => void) {
  const m = await load();
  m.springToast.success(title, undoToast(onUndo));
}

// why is a caught failure's message.
export const why = (x: unknown) => (x instanceof Error ? x.message : String(x ?? ""));

// notifyError shows that something the user asked for failed; fails is its .catch for an action.
export async function notifyError(title: string, cause?: unknown) {
  const m = await load();
  m.springToast.error(title, errorToast(cause == null ? undefined : why(cause) || undefined));
}
export const fails = (title: string) => (x: unknown) => void notifyError(title, x);
