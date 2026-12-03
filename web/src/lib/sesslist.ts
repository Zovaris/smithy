// The Sessions page's list: every session the live store holds, filtered by status, agent,
// project and text, newest first, a page at a time so thousands stay cheap to render.
import { filterSessions, place, type Sess } from "./store";

export const PAGE_SIZE = 50;

// Filter is the page's controls; "" is any. Status "archived" lists the archived sessions, every
// other value the active ones.
export type Filter = { q: string; status: string; agent: string; project: string };

const at = (s: Sess) => Date.parse(s.active || s.updated) || 0;

export function query(list: Sess[], f: Filter): Sess[] {
  const arch = f.status === "archived";
  const kept = list.filter((s) => !s.archived === !arch && (arch || !f.status || s.status === f.status) && (!f.agent || s.agent === f.agent) && (!f.project || place(s) === f.project));
  return filterSessions(kept, f.q).sort((a, b) => at(b) - at(a));
}

export type Page = { rows: Sess[]; page: number; pages: number; from: number; to: number; total: number };

export function pageOf(list: Sess[], page: number): Page {
  const pages = Math.max(1, Math.ceil(list.length / PAGE_SIZE));
  const p = Math.min(Math.max(0, page), pages - 1);
  const rows = list.slice(p * PAGE_SIZE, (p + 1) * PAGE_SIZE);
  return { rows, page: p, pages, from: rows.length ? p * PAGE_SIZE + 1 : 0, to: p * PAGE_SIZE + rows.length, total: list.length };
}

export function facets(list: Sess[]): { agents: string[]; projects: string[] } {
  const u = (xs: string[]) => [...new Set(xs.filter(Boolean))].sort();
  return { agents: u(list.map((s) => s.agent)), projects: u(list.map(place)) };
}
