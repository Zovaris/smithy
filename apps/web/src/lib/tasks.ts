// The Board's data: a project's local task files (`smithy tasks`), read and moved through the
// daemon. A card's column is its Status line; moving it rewrites that line in the file.
import { api } from "./auth";

export type { TaskBoard, TaskCard, TaskList } from "./api.gen";
import type { TaskBoard, TaskCard, TaskList } from "./api.gen";

export const COLUMNS = [
  { id: "todo", label: "Todo", empty: "Nothing to start." },
  { id: "doing", label: "Doing", empty: "Nothing in progress." },
  { id: "done", label: "Done", empty: "Nothing finished yet." },
  { id: "dropped", label: "Dropped", empty: "Nothing dropped." },
];

export async function loadTasks(project = ""): Promise<TaskBoard> {
  const r = await api(
    "/v1/tasks" + (project === "*" ? "?all=1" : project ? "?project=" + encodeURIComponent(project) : ""),
  );
  if (!r.ok) throw new Error(`tasks: HTTP ${r.status}`);
  return r.json();
}

export async function moveTask(file: string, status: string): Promise<TaskCard> {
  const r = await api("/v1/tasks/status", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ file, status }),
  });
  const b = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(b.error || `HTTP ${r.status}`);
  return b;
}

// moved is the board with one card in a new column, shown at once while the daemon writes the file.
export function moved(b: TaskBoard, file: string, status: string): TaskBoard {
  return {
    ...b,
    lists: b.lists.map((l) => ({ ...l, tasks: l.tasks.map((t) => (t.file === file ? { ...t, status } : t)) })),
  };
}

// waits says why a todo task cannot start yet: the tasks before it that are not done or dropped. ""
// when it can, or when it started already.
export function waits(l: Pick<TaskList, "tasks">, t: TaskCard): string {
  if (t.status !== "todo") return "";
  const of = (n: string) => l.tasks.find((x) => Number(x.nn) === Number(n));
  const open = t.blockers.filter((n) => !/^(done|dropped)$/.test(of(n)?.status ?? ""));
  if (!open.length) return "";
  if (open.length > 1) return `Waits for tasks ${open.slice(0, -1).join(", ")} and ${open.at(-1)}`;
  const one = of(open[0]);
  return `Waits for task ${open[0]}, ` + (one ? one.title : "which is not in this list");
}

// rel is a task file's path from its project folder, how the card names its file.
export const rel = (file: string, project: string) =>
  project && file.startsWith(project + "/") ? file.slice(project.length + 1) : file;

// next is the column one step left (-1) or right (+1) of status, or "" past the edge.
export function next(status: string, step: number): string {
  const i = COLUMNS.findIndex((c) => c.id === status);
  return COLUMNS[i + step]?.id ?? "";
}

// latest is the list the Board opens on: the most recently changed one that still has open work
// (todo or doing), else the most recently changed one.
export function latest(lists: TaskList[]): string {
  const t = (l: TaskList) => Date.parse(l.updated) || 0;
  const open = (l: TaskList) => l.tasks.some((x) => x.status === "todo" || x.status === "doing");
  const by = [...lists].sort((a, b) => Number(open(b)) - Number(open(a)) || t(b) - t(a));
  return by[0]?.dir ?? "";
}
