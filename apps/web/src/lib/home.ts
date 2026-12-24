// What the Home panel lists under its composer: the decisions waiting on you and the sessions last
// touched, a few of each (the pages hold the rest).
import { short } from "./shellbar";
import { split } from "../components/ui";
import { origin, originLabel } from "./origin";
import { talkTitle } from "./bots";
import { ago, type Dec, type Sess } from "./store";

export const HOME_ROWS = 3;
export const RECENT_ROWS = 5;

const project = (dir: string) => dir.split(/[\\/]/).filter(Boolean).pop() ?? dir;

export type NeedRow = {
  id: string;
  question: string;
  title: string;
  more: string;
  age: string;
  href: string;
  bot?: string;
  agent?: string;
  options: string[];
};

// quick is the options a row can show as buttons: two short ones. Anything longer, or with more to it, is
// answered where it can be read whole.
const quick = (d: Dec) =>
  d.options.length === 2 && !d.multi && !d.questions?.length && d.options.every((o) => o.length <= 18) ? d.options : [];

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
      const { title, code } = split(d.question);
      const [first, ...rest] = title.split("\n").map((l) => l.trim());
      return {
        id: d.id,
        question: d.question,
        title: first,
        more: [s?.bot || (o ? originLabel(o) : ""), code, ...rest.filter((l) => !/^https?:\S+$/.test(l))]
          .filter(Boolean)
          .join(" · "),
        bot: s?.bot,
        agent: s?.agent,
        options: quick(d),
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
  bot?: string;
  agent: string;
};

// recentSessions is the sessions last touched, newest first, without the archived ones.
export function recentSessions(ss: Sess[], now = Date.now(), limit = RECENT_ROWS): RecentRow[] {
  return ss
    .filter((s) => !s.archived)
    .sort((a, b) => (b.active || b.updated).localeCompare(a.active || a.updated))
    .slice(0, limit)
    .map((s) => ({
      id: s.id,
      title: talkTitle(s),
      bot: s.bot,
      agent: s.agent,
      status: s.status,
      project: project(s.dir),
      age: short(ago(s.active || s.updated, now)),
      href: "#/s/" + encodeURIComponent(s.id),
    }));
}
