// The System / Light / Dark choice of Settings > Appearance, kept apart from theme.ts so the first load
// stays small. System leaves data-mode unset: temper.css then follows prefers-color-scheme as the OS changes.
export type Choice = "system" | "light" | "dark";

const KEY = "smithy.mode";

export function choice(): Choice {
  const m = document.documentElement.dataset.mode;
  return m === "light" || m === "dark" ? m : "system";
}

export function setChoice(c: Choice): void {
  const root = document.documentElement;
  try {
    if (c === "system") localStorage.removeItem(KEY);
    else localStorage.setItem(KEY, c);
  } catch {
    /* the choice lasts for this page only */
  }
  if (c === "system") delete root.dataset.mode;
  else root.dataset.mode = c;
}
