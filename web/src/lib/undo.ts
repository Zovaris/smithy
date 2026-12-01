// undoable shows one value (the session just archived) for UNDO_MS, then clears it; a new value
// restarts the clock.
export const UNDO_MS = 5000;

export function undoable<T>(set: (v: T | null) => void, ms = UNDO_MS) {
  let t: ReturnType<typeof setTimeout> | undefined;
  return {
    show(v: T) {
      clearTimeout(t);
      set(v);
      t = setTimeout(() => set(null), ms);
    },
    clear() {
      clearTimeout(t);
      set(null);
    },
  };
}
