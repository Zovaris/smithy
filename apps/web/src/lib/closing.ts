import { useEffect } from "preact/hooks";

// closeWarning is the header badge while this tab is a client of an attached daemon with work
// running: closing the tab does not stop the work, the daemon exits once it ends. "" otherwise.
export function closeWarning(mode: string | undefined, working: number): string {
  if (mode !== "attached" || working <= 0) return "";
  if (working === 1) return "closing this tab will not stop 1 running session; the daemon exits after it finishes";
  return `closing this tab will not stop ${working} running sessions; the daemon exits after they finish`;
}

// useCloseGuard asks the browser's leave-page confirm only while warn is set.
export function useCloseGuard(warn: string) {
  useEffect(() => {
    if (!warn) return;
    const f = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = warn;
    };
    addEventListener("beforeunload", f);
    return () => removeEventListener("beforeunload", f);
  }, [warn]);
}
