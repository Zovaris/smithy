import { useEffect, useState } from "preact/hooks";

// Per-browser layout choices (side panel, sidebar mode) in localStorage; a private window or
// blocked storage just gets the default.
type S = Pick<Storage, "getItem" | "setItem">;
const ls = (): S | undefined => (typeof localStorage === "undefined" ? undefined : localStorage);

export function pref(k: string, fallback: string, s: S | undefined = ls()): string {
  try {
    return s?.getItem("smithy." + k) ?? fallback;
  } catch {
    return fallback;
  }
}

export function setPref(k: string, v: string, s: S | undefined = ls()): void {
  try {
    s?.setItem("smithy." + k, v);
  } catch {
    // storage blocked: the choice lasts this page only
  }
  if (typeof dispatchEvent === "function") dispatchEvent(new CustomEvent("smithy-pref", { detail: k }));
}

export type SidebarMode = "compact" | "full";
export const sidebarMode = (v: string | null): SidebarMode => (v === "full" ? "full" : "compact");

// usePref follows a pref, also when another part of the page (Settings) changes it.
export function usePref(k: string, fallback: string): string {
  const [v, set] = useState(() => pref(k, fallback));
  useEffect(() => {
    const on = () => set(pref(k, fallback));
    addEventListener("smithy-pref", on);
    return () => removeEventListener("smithy-pref", on);
  }, [k, fallback]);
  return v;
}
