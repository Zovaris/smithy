// What the home lists under its composer: the sessions last touched. What waits on you is the kit's DecisionRow.
import { resultLine } from "./agenttree";
import { background, type Sess, type Store } from "./store";
import { failure } from "./turnmeta";

export const HOME_ROWS = 3;
export const RECENT_ROWS = 5;
const moved = (s: Sess) => s.active || s.updated;

/** recentSessions is the sessions last touched, newest first: one for each bot, and no archived ones or background runs. */
export function recentSessions(ss: Sess[], limit = RECENT_ROWS): Sess[] {
  const bots = new Set<string>();
  return ss
    .filter((s) => !s.archived && !background(s))
    .sort((a, b) => moved(b).localeCompare(moved(a)))
    .filter((s) => !s.bot || (!bots.has(s.bot) && bots.add(s.bot)))
    .slice(0, limit);
}

/** lastSaid is the last thing said in a session, or its result, as one plain line. */
export function lastSaid(st: Store, s: Sess): string {
  if (s.status === "failed" && s.detail) return failure(s.detail).text;
  const l = resultLine(st, s.id)
    .replace(/^(?:(?:#+|[>*-])\s+)+/, "")
    .replace(/\*\*|`/g, "")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1");
  return /^NO_REPLY\b/.test(l) ? "Nothing to tell." : l;
}
