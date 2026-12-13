// The Plans page's data: every plan in ~/.smithy/plans/<repo>/<plan>, one plan's spec and tasks,
// and one file of it, read-only through the daemon (the same data /plans shows in the TUI). The
// page's address names what is open: #/plans, #/plans/<repo>/<plan>, #/plans/<repo>/<plan>/<file>.
import { scoped } from "./scope";
import { getJSON } from "./client";
import { safeHref } from "./href";
import type { Plan, PlanFile, PlanList, TaskCard } from "./api.gen";

// fileParts is what the file page shows: a task file's title and header lines (Status, Blocked by,
// PR…) as fields above its body; a file without header lines is all markdown.
export function fileParts(f: PlanFile): { title: string; fields: [string, string][]; md: string } {
  return f.fields.length
    ? { title: f.title, fields: f.fields as [string, string][], md: f.body }
    : { title: "", fields: [], md: f.text };
}

// fieldOf is how one header line's value shows: a status in its tone, a web link as a link (a pull
// request as #N), anything else as written.
export function fieldOf(key: string, value: string): { label: string; href: string; tone: string } {
  if (key.toLowerCase() === "status")
    return { label: value, href: "", tone: statusOf({ status: value.toLowerCase() }).tone };
  const href = /^https?:/i.test(value.trim()) ? safeHref(value) : "";
  return { label: href ? prLabel(value) : value, href, tone: "" };
}

export type { Plan, PlanFile, PlanInfo, PlanList, TaskCard } from "./api.gen";

const e = encodeURIComponent;

export const loadPlans = (all?: boolean) => getJSON<PlanList>(scoped("/v1/plans", all));
export const loadPlan = (repo: string, plan: string) => getJSON<Plan>(`/v1/plans/${e(repo)}/${e(plan)}`);
export const loadPlanFile = (repo: string, plan: string, file: string) =>
  getJSON<PlanFile>(`/v1/plans/${e(repo)}/${e(plan)}/${e(file)}`);

export type At = { repo?: string; plan?: string; file?: string };

// plansAt is what a location opens: nothing (the list), a plan, or one of its files.
export function plansAt(loc: string): At {
  const [head, repo, plan, file] = loc
    .replace(/^#?\/?/, "")
    .split("?")[0]
    .split("/");
  if (head !== "plans" || !repo || !plan) return {};
  const d = (s: string) => {
    try {
      return decodeURIComponent(s);
    } catch {
      return s;
    }
  };
  return file ? { repo: d(repo), plan: d(plan), file: d(file) } : { repo: d(repo), plan: d(plan) };
}

export const PLANS_HREF = "#/plans";
export const planHref = (repo: string, plan: string) => `#/plans/${e(repo)}/${e(plan)}`;
export const fileHref = (repo: string, plan: string, file: string) => `${planHref(repo, plan)}/${e(file)}`;

// fileOf is a task's file name inside its plan.
export const fileOf = (t: Pick<TaskCard, "file">) => t.file.split(/[\\/]/).pop() ?? t.file;

// prLabel is how a task's PR shows: #N for a pull request link, else as written.
export function prLabel(pr?: string): string {
  const m = /\/pull\/(\d+)\/?$/.exec(pr ?? "");
  return m ? "#" + m[1] : (pr ?? "");
}

// statusOf is a task's status word and tone; a todo task waiting on a blocker shows blocked.
export function statusOf(t: Pick<TaskCard, "status" | "blocked">): { label: string; tone: string } {
  if (t.blocked) return { label: "blocked", tone: "err" };
  const tone: Record<string, string> = { done: "ok", doing: "warn", dropped: "muted" };
  return { label: t.status, tone: tone[t.status] ?? "" };
}

// ago is how long ago a time was, in one unit, the way the TUI says it.
export function ago(iso: string, now = Date.now()): string {
  const t = Date.parse(iso);
  if (!Number.isFinite(t) || t <= 0) return "-";
  const s = (now - t) / 1000;
  if (s < 60) return "just now";
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 48 * 3600) return `${Math.floor(s / 3600)}h ago`;
  return `${Math.floor(s / 86400)}d ago`;
}
