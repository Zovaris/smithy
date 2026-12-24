// The Sessions page's list: one page at a time from GET /v1/sessions?limit=&cursor=&status=&agent=
// &project=&q=&background=0 (the daemon filters and pages, newest first), so thousands of sessions
// stay cheap. Background runs are left out: runsOf lists them from the store.
import { background, filterSessions, type Sess } from "./store";

export const PAGE_SIZE = 50;

// Filter is the page's controls; "" is any. Status "archived" lists the archived sessions, every
// other value the active ones. project is a project folder.
export type Filter = { q: string; status: string; agent: string; project: string };

export function pageURL(f: Filter, cursor = ""): string {
  const p = new URLSearchParams({ limit: String(PAGE_SIZE), background: "0" });
  if (cursor) p.set("cursor", cursor);
  for (const k of ["status", "agent", "project"] as const) if (f[k]) p.set(k, f[k]);
  if (f.q.trim()) p.set("q", f.q.trim());
  return "/v1/sessions?" + p;
}

// Pages keeps the cursors of the pages already seen, so Previous goes back without a second
// cursor kind: cursors[i] opens page i ("" is the first).
export type Pages = { cursors: string[]; at: number };
export const firstPage = (): Pages => ({ cursors: [""], at: 0 });
export const nextPage = (p: Pages, next: string): Pages => ({
  cursors: [...p.cursors.slice(0, p.at + 1), next],
  at: p.at + 1,
});
export const prevPage = (p: Pages): Pages => ({ ...p, at: Math.max(0, p.at - 1) });

// ageShort is "now", "6m", "2h" or "3d": a session row's age in a few characters, so it never wraps.
export function ageShort(iso: string, now = Date.now()): string {
  const t = Date.parse(iso);
  if (isNaN(t)) return "";
  const s = Math.max(0, Math.round((now - t) / 1000));
  return s < 45
    ? "now"
    : s < 3600
      ? Math.round(s / 60) + "m"
      : s < 86400
        ? Math.round(s / 3600) + "h"
        : Math.round(s / 86400) + "d";
}

/** runsOf is the background runs the filter keeps: they have a list of their own. */
export const runsOf = (ss: Sess[], f: Filter): Sess[] =>
  filterSessions(ss, f.q).filter(
    (s) =>
      background(s) &&
      !!s.archived === (f.status === "archived") &&
      (!f.status || f.status === "archived" || s.status === f.status) &&
      (!f.agent || s.agent === f.agent) &&
      (!f.project || s.dir === f.project),
  );
