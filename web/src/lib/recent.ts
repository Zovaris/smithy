import type { Sess } from "./store";

const last = (s: Sess) => Date.parse(s.active || s.created) || 0;

// recent is the home list: up to five sessions, last active first, this project's before the
// others'; archived sessions stay out.
export function recent(l: Sess[], project: string, n = 5): Sess[] {
  const by = (a: Sess, b: Sess) => last(b) - last(a);
  const live = l.filter((s) => !s.archived);
  return [...live.filter((s) => s.dir === project).sort(by), ...live.filter((s) => s.dir !== project).sort(by)].slice(0, n);
}
