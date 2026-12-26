// The current project and the scope of the project views (Sessions, Board, Plans, Stats,
// Decisions, Memory, Automations): this project by default, every project when switched. The
// TUI keeps the same model; the daemon narrows a read with ?dir=<project>.
const DIR = "smithy.dir";
const ALL = "smithy.scope";

const read = (k: string) => {
  try {
    return localStorage.getItem(k) ?? "";
  } catch {
    return "";
  }
};
const write = (k: string, v: string) => {
  try {
    localStorage.setItem(k, v);
  } catch {
    /* kept for this page only */
  }
};

export const current = () => read(DIR);
export const setCurrent = (dir: string) => write(DIR, dir);
export const scopeAll = () => read(ALL) === "all";
export const setScopeAll = (all: boolean) => write(ALL, all ? "all" : "");

// scoped adds ?dir=<project> to a read unless every project is shown or none is current.
export function scoped(path: string, all = scopeAll()): string {
  const d = current();
  return all || !d ? path : path + (path.includes("?") ? "&" : "?") + "dir=" + encodeURIComponent(d);
}

export const inside = (dir: string, root: string) =>
  !!dir && !!root && (dir === root || dir.startsWith(root.replace(/\/$/, "") + "/"));

// decisionHere reports a decision of this project: its session works inside it, or it has no
// session (a warden or workflow question belongs everywhere).
export const decisionHere = (root: string, sessions: Record<string, { dir: string }>, session: string) =>
  !session || inside(sessions[session]?.dir ?? "", root);

export const projectName = (dir: string) => dir.split(/[\\/]/).filter(Boolean).pop() ?? dir;

/** byProject groups questions by the project of their session, the current one first and those of bots and tasks last. */
export function byProject<D extends { session: string }>(
  l: D[],
  sessions: Record<string, { dir: string; bot?: string }>,
  cur: string,
): [string, D[]][] {
  const out = new Map<string, D[]>();
  for (const d of l) {
    const s = sessions[d.session];
    const k = s && !s.bot ? projectName(s.dir) : "";
    out.set(k, [...(out.get(k) ?? []), d]);
  }
  const here = projectName(cur);
  const rank = (k: string) => (!k ? 2 : k === here ? 0 : 1);
  return [...out].sort(([a], [b]) => rank(a) - rank(b) || a.localeCompare(b));
}
