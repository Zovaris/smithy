import { api } from "./auth";
import type { Ready } from "./setup";
import type { Sess } from "./store";

export type { Known, Project, ProjectList } from "./api.gen";
import type { Known, ProjectList } from "./api.gen";
export type DirList = { dir: string; parent?: string; dirs: string[] };

const RANK: Record<string, number> = { working: 0, needs_you: 1 };

// groupAgents is the Agents page: sessions (working first, then newest), ready CLIs, ready API
// agents, and the missing ones with the command that sets them up.
export function groupAgents(agents: Ready[], sessions: Sess[]) {
  const ss = [...sessions].sort(
    (a, b) => (RANK[a.status] ?? 2) - (RANK[b.status] ?? 2) || b.updated.localeCompare(a.updated),
  );
  return {
    sessions: ss,
    clis: agents.filter((a) => a.ready && a.kind === "cli"),
    apis: agents.filter((a) => a.ready && a.kind === "api"),
    missing: agents.filter((a) => !a.ready),
  };
}

export const projectOf = (l: ProjectList, dir: string) =>
  l.projects.find((p) => p.dir === dir)?.name ?? dir.split(/[\\/]/).filter(Boolean).pop() ?? dir;

export function startDir(l: ProjectList, remembered: string): string {
  if (remembered && [...l.projects, ...(l.known ?? [])].some((p) => p.dir === remembered)) return remembered;
  return l.default || l.projects[0]?.dir || "";
}

// nestKnown is /projects' rows: each top project in the daemon's order, its repos under it.
export const nestKnown = (ks: Known[]) =>
  ks
    .filter((k) => !k.parent)
    .flatMap((k) => [
      { k, nested: false },
      ...ks.filter((c) => c.parent === k.dir).map((c) => ({ k: c, nested: true })),
    ]);

const inside = (dir: string, root: string) => dir === root || dir.startsWith(root.replace(/\/$/, "") + "/");

// currentOf is the known project dir sits in, the deepest one; "" when none holds it.
export const currentOf = (ks: Known[], dir: string) =>
  ks.filter((k) => dir && inside(dir, k.dir)).sort((a, b) => b.dir.length - a.dir.length)[0]?.dir ?? "";

// PROJECT is where the web keeps the current project: new sessions start there.
export const PROJECT = "smithy.dir";

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const r = await api(
    path,
    body === undefined
      ? { method }
      : { method, headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) },
  );
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || "HTTP " + r.status);
  return j;
}

/** scratch is a folder made for a while, not a project: a temporary one, a worktree or one of smithy's own. */
export const scratch = (dir: string) =>
  /^\/(private\/)?(tmp|var\/folders)\/|\/\.smithy\/|\/worktrees\//.test(dir + "/");
export const loadProjects = () => call<ProjectList>("GET", "/v1/projects");
export const addProject = (dir: string, def = false) =>
  call<ProjectList>("POST", "/v1/projects", { dir, default: def });
export const removeProject = (dir: string) => call<ProjectList>("DELETE", "/v1/projects", { dir });
export const listDirs = (dir = "") => call<DirList>("GET", "/v1/fs" + (dir ? "?dir=" + encodeURIComponent(dir) : ""));
