import { api } from "./auth";

// Memory mode (TK-115): what agents and you keep across sessions, user-wide or per project.
export type Memory = {
  id: number;
  scope: "user" | "project";
  project?: string;
  topic_key?: string;
  body: string;
  tags?: string;
  status: string;
  source_agent?: string;
  source_session?: string;
  created_at: string;
  updated_at: string;
  last_used_at?: string;
  use_count: number;
  pinned?: boolean;
};
export type MemoryProject = { id: string; dir: string };
export type MemoryView = {
  memories: Memory[] | null;
  proposals: Memory[] | null;
  projects: MemoryProject[] | null;
  pinned_over?: boolean;
};
export type Filter = { project: string; scope: "" | "user" | "project"; q: string; dir?: string };

async function call<T>(path: string, init?: RequestInit): Promise<T> {
  const r = await api(path, init);
  const b = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(b.error || `HTTP ${r.status}`);
  return b as T;
}

const json = (method: string, body: unknown): RequestInit => ({
  method,
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});
const at = (id: number) => "/v1/memory/" + id;

// listPath is the GET for a filter; an empty field is left out, so "all" asks for everything.
export function listPath(f: Filter): string {
  const p = new URLSearchParams();
  if (f.project) p.set("project", f.project);
  else if (f.dir) p.set("dir", f.dir);
  if (f.scope) p.set("scope", f.scope);
  if (f.q.trim()) p.set("q", f.q.trim());
  const s = p.toString();
  return "/v1/memory" + (s ? "?" + s : "");
}

export async function loadMemory(
  f: Filter,
): Promise<{ memories: Memory[]; proposals: Memory[]; projects: MemoryProject[]; pinnedOver: boolean }> {
  const v = await call<MemoryView>(listPath(f));
  return {
    memories: v.memories ?? [],
    proposals: v.proposals ?? [],
    projects: v.projects ?? [],
    pinnedOver: !!v.pinned_over,
  };
}

export const addMemory = (m: { scope: string; project?: string; topic_key: string; body: string; tags: string }) =>
  call<Memory>("/v1/memory", json("POST", m));
export const editMemory = (id: number, body: string, tags: string) => call<Memory>(at(id), json("PUT", { body, tags }));
export const forgetMemory = (id: number) => call<unknown>(at(id), { method: "DELETE" });
export const approveMemory = (id: number) => call<Memory>(at(id) + "/approve", json("POST", {}));
export const pinMemory = (id: number, pin: boolean) =>
  call<Memory>(at(id) + (pin ? "/pin" : "/unpin"), json("POST", {}));
export const rejectMemory = (id: number) => call<unknown>(at(id) + "/reject", json("POST", {}));
// restoreMemory takes back a forget (the memory is kept again) or a reject (it waits again).
export const restoreMemory = (id: number, proposed: boolean) =>
  call<unknown>(at(id) + (proposed ? "/unreject" : "/restore"), json("POST", {}));
export const importMemory = (markdown: string, project: string) =>
  call<{ added: number; updated: number; skipped: number }>(
    "/v1/memory/import",
    json("POST", project ? { markdown, project } : { markdown }),
  );

// exportMemory fetches the markdown with the token and saves it as user.md or project.md.
export async function exportMemory(scope: "user" | "project"): Promise<void> {
  const r = await api("/v1/memory/export?scope=" + scope);
  if (!r.ok) throw new Error(`HTTP ${r.status}`);
  const url = URL.createObjectURL(await r.blob());
  const a = document.createElement("a");
  a.href = url;
  a.download = scope + ".md";
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

// tagList splits stored tags ("a, b c") into words.
export const tagList = (t?: string) => (t ?? "").split(/[\s,]+/).filter(Boolean);

// projectName is the folder's last part, the way the session list names projects.
export const projectName = (dir: string) => dir.replace(/\/+$/, "").split("/").pop() || dir;

// ago is a short relative time ("3m", "2h", "5d"); never-used memories read "never".
export function ago(t: string | undefined, now = Date.now()): string {
  if (!t) return "never";
  const s = Math.max(0, (now - new Date(t).getTime()) / 1000);
  if (s < 60) return "just now";
  if (s < 3600) return Math.floor(s / 60) + "m ago";
  if (s < 86400) return Math.floor(s / 3600) + "h ago";
  return Math.floor(s / 86400) + "d ago";
}

// used is a kept memory's use, in words.
export const used = (m: Pick<Memory, "use_count" | "last_used_at">, now = Date.now()) =>
  m.use_count
    ? `Used ${m.use_count === 1 ? "once" : m.use_count + " times"}, ${ago(m.last_used_at, now)}`
    : "Not used yet";

// bare is a page with nothing to filter yet: the empty state's action is then the only add.
export const bare = (n: number, proposals: number, f: Filter) =>
  !n && !proposals && !f.project && !f.scope && !f.q.trim();
