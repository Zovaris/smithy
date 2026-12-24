// What the home lists under its composer: the sessions last touched. What waits on you is the kit's DecisionRow.
import type { Sess } from "./store";

export const HOME_ROWS = 3;
export const RECENT_ROWS = 5;
const moved = (s: Sess) => s.active || s.updated;

/** recentSessions is the sessions last touched, newest first, without the archived ones. */
export const recentSessions = (ss: Sess[], limit = RECENT_ROWS): Sess[] =>
  ss
    .filter((s) => !s.archived)
    .sort((a, b) => moved(b).localeCompare(moved(a)))
    .slice(0, limit);
