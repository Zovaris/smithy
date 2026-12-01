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
}
