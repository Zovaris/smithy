// What the Home panel lists under its composer: the decisions waiting on you and the sessions last
// touched, a few of each (the pages hold the rest).
import { short } from "./shellbar";
import { origin, originLabel } from "./origin";
import { ago, type Dec, type Sess } from "./store";

export const HOME_ROWS = 3;

const project = (dir: string) => dir.split(/[\\/]/).filter(Boolean).pop() ?? dir;

export type NeedRow = { id: string; question: string; where: string; age: string; href: string };

// needsYou is the open decisions, newest first: each with its session's title, project and short id, and where it is
// answered (its session, else the Decisions page).
export function needsYou(
  decisions: Dec[],
  sessions: Record<string, Sess>,
  now = Date.now(),
  limit = HOME_ROWS,
): NeedRow[] {
  return decisions
    .filter((d) => d.answer == null)
    .sort((a, b) => b.asked.localeCompare(a.asked))
    .slice(0, limit)
    .map((d) => {
      const s = sessions[d.session];
      const o = origin(d, sessions);
      return {
        id: d.id,
        question: d.question,
        where: o ? originLabel(o) : "",
        age: short(ago(d.asked, now)),
        href: s ? "#/s/" + encodeURIComponent(s.id) : "#/decisions",
      };
    });
}

export type RecentRow = {
  id: string;
  title: string;
  status: Sess["status"];
  project: string;
  age: string;
  href: string;
};

// recentSessions is the sessions last touched, newest first, without the archived ones.
export function recentSessions(ss: Sess[], now = Date.now(), limit = HOME_ROWS): RecentRow[] {
  return ss
    .filter((s) => !s.archived)
    .sort((a, b) => (b.active || b.updated).localeCompare(a.active || a.updated))
    .slice(0, limit)
    .map((s) => ({
      id: s.id,
      title: s.title,
      status: s.status,
      project: project(s.dir),
      age: short(ago(s.active || s.updated, now)),
      href: "#/s/" + encodeURIComponent(s.id),
    }));
}
