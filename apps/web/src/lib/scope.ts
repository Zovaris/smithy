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
