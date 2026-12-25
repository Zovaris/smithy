// Workflows (`smithy workflow`): listed, run, turned on or off, validated, edited and their runs
// read through the daemon.
import { scoped } from "./scope";
import { api } from "./auth";

export type Cond = {
  value?: string;
  step?: string;
  exit?: number;
  match?: string;
  equals?: string;
  path?: string;
  op?: string;
  to?: string;
};
export type Step = {
  id: string;
  kind: string;
  when?: Cond;
  run?: string;
  prompt?: string;
  answer?: string;
  if?: Cond;
  then?: string;
  else?: string;
  value?: string;
  vars?: Record<string, string>;
  from?: string;
  path?: string;
  items?: string;
  do?: Step[];
  question?: string;
  title?: string;
  message?: string;
  workflow?: string;
  subject?: string;
  criteria?: string[];
  until?: Cond;
  max?: number;
  task?: string;
  method?: string;
  url?: string;
  branches?: Step[][];
  for?: string;
  check?: string;
  action?: string;
  pr?: string;
  op?: string;
  code?: string;
};
export type StepResult = {
  id: string;
  kind: string;
  status: string;
  duration_ms: number;
  attempts?: number;
  input?: string;
  output?: string;
  exit: number;
  answer?: string;
  why?: string;
  branch?: string;
  error?: string;
  cost_usd?: number;
  steps?: StepResult[];
};
export type RunRecord = {
  workflow: string;
  trigger?: string;
  schedule?: string;
  inputs?: Record<string, string>;
  outputs?: Record<string, string>;
  started: string;
  ended?: string;
  status: string;
  error?: string;
  cost_usd?: number;
  steps: StepResult[];
};
export type Workflow = {
  name: string;
  description?: string;
  inputs?: Record<string, string>;
  steps: Step[];
  file: string;
  schedules?: string[];
  last?: RunRecord;
  error?: string;
};
export type Schedule = {
  name: string;
  description?: string;
  workflow: string;
  cron?: string;
  tz?: string;
  webhook?: boolean;
  github?: { event: string; label?: string; repo?: string };
  dir?: string;
  task?: Task;
  watch?: string;
  file: string;
  enabled: boolean;
  changed?: boolean;
  next?: string;
  last?: RunRecord;
  error?: string;
};
export type ScheduleDetail = { info: Schedule; source: string; history: RunRecord[]; hook?: string };
export type WorkflowList = { workflows: Workflow[]; running: string[] };
export type WorkflowDetail = {
  info: Workflow;
  source: string;
  history: RunRecord[];
  running: boolean;
  live?: RunRecord;
};

async function call<T>(path: string, init?: RequestInit): Promise<T> {
  const r = await api(path, init);
  const b = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(b.error || `HTTP ${r.status}`);
  return b as T;
}

const json = (method: string, body: string): RequestInit => ({
  method,
  headers: { "Content-Type": "application/json" },
  body,
});
const at = (name: string) => "/v1/workflows/" + encodeURIComponent(name);

export const loadWorkflows = (all?: boolean) => call<WorkflowList>(scoped("/v1/workflows", all));
export const loadWorkflow = (name: string) => call<WorkflowDetail>(at(name));
export const runWorkflow = (name: string, inputs: Record<string, string> = {}) =>
  call<{ status: string }>(at(name) + "/run", json("POST", JSON.stringify({ inputs })));
export const removeWorkflow = (name: string) => call<{ removed: string }>(at(name), { method: "DELETE" });

const sat = (name: string) => "/v1/schedules/" + encodeURIComponent(name);
export const loadSchedules = () => call<{ schedules: Schedule[] }>("/v1/schedules");
export const loadSchedule = (name: string) => call<ScheduleDetail>(sat(name));
export const setSchedule = (name: string, on: boolean) =>
  call<Schedule>(sat(name) + (on ? "/enable" : "/disable"), json("POST", "{}"));
export const saveWorkflow = (name: string, source: string) => call<Workflow>(at(name), json("PUT", source));
export const addExamples = () => call<{ added: string[] }>("/v1/workflows/examples", json("POST", "{}"));
export const validateWorkflow = (source: string) =>
  call<{ ok: boolean; error?: string }>("/v1/workflows/validate", json("POST", source));

// state is a schedule's one-word state, the way the TUI and `smithy cron list` name it.
export function state(s: Schedule): "error" | "changed" | "on" | "off" {
  if (s.error) return "error";
  if (s.changed) return "changed";
  return s.enabled ? "on" : "off";
}

// trigger names what starts a schedule.
export const trigger = (s: Schedule) =>
  s.cron ||
  (s.webhook
    ? "webhook"
    : s.github
      ? `github ${s.github.event}${s.github.label ? " " + s.github.label : ""}`
      : `watch ${s.watch ?? ""}`);

const one = (t = "", n = 90) => {
  const x = t.split(/\s+/).filter(Boolean).join(" ");
  return x.length > n ? x.slice(0, n) + "…" : x;
};

// summary is a step in one line, like the TUI's steps list.
export function summary(s: Step): string {
  const c = (x?: Cond) =>
    x
      ? `${x.value || x.step} ${x.exit != null ? "exit " + x.exit : x.match ? "~ /" + x.match + "/" : x.equals != null ? "== " + x.equals : `.${x.path} ${x.op || "eq"} ${x.to ?? ""}`}`
      : "";
  const by: Record<string, string> = {
    run: s.run ?? "",
    agent: (s.answer ? `(${s.answer}) ` : "") + (s.prompt ?? ""),
    if: `${c(s.if)} → ${s.then || "next"}, else ${s.else || "next"}`,
    switch: s.value ?? "",
    set: Object.keys(s.vars ?? {}).join(", "),
    json: [s.path, s.from].filter(Boolean).join(" of "),
    foreach: `${s.items}: ${s.do?.length ?? 0} steps`,
    ask: s.question ?? "",
    notify: `${s.title ?? ""}: ${s.message ?? ""}`,
    call: s.workflow ?? "",
    judge: `${s.subject} against ${s.criteria?.length ?? 0} criteria`,
    loop: `${s.do?.length ?? 0} steps until ${c(s.until)}`,
    session: s.prompt ?? "",
    smelt: s.task ?? "",
    warden: s.task ?? "",
    http: `${(s.method || "GET").toUpperCase()} ${s.url}`,
    parallel: `${s.branches?.length ?? 0} branches`,
    wait: s.for || s.check || "",
    github: `${s.action} ${s.pr ?? ""}`.trim(),
    file: `${s.op} ${s.path}`,
    code: s.code ?? "",
  };
  if (s.kind === "agent" && s.items) by.agent = `each of ${s.items}: ${by.agent}`;
  return one((by[s.kind] ?? "") + (s.when ? ` (when ${c(s.when)})` : ""), 100);
}

// result is one step result as a line: skipped, its error, branch, answer or exit code and output.
export function result(s: StepResult): string {
  if (s.status === "skipped") return "skipped";
  if (s.error) return "error: " + one(s.error);
  if (s.branch) return "→ " + s.branch;
  if (s.answer) return one(s.answer + " " + (s.why ?? ""));
  if (s.kind === "run") return `exit ${s.exit} · ${one(s.output)}`;
  return one(s.output);
}

// opensSession says whether a step's output is the id of the chat session it started.
export const opensSession = (s: StepResult) =>
  ["session", "smelt", "warden"].includes(s.kind) && !!s.output && !s.error;

// ms is a step's duration, short.
export const ms = (n: number) =>
  n < 1000 ? `${n}ms` : n < 60000 ? `${(n / 1000).toFixed(1)}s` : `${Math.round(n / 60000)}m`;

// A scheduled task: a schedule whose workflow is one session step (smithy writes both).
export type Task = {
  prompt: string;
  agent?: string;
  model?: string;
  effort?: string;
  template?: string;
  channel?: string;
  bot?: string;
};
export type When = { kind: string; at?: string; day?: string; hours?: number; minutes?: number; cron?: string };
export type Template = { id: string; title: string; description: string; prompt: string; when: When; event?: string };
export type TaskInfo = Schedule & { every: string };
export type CronList = { cron: TaskInfo[]; templates: Template[]; running: string[] };
export type TaskBody = {
  name: string;
  dir?: string;
  cron?: string;
  tz?: string;
  github?: { event: string; repo: string };
  task: Task;
};

const tat = (name: string) => "/v1/cron/" + encodeURIComponent(name);
export const loadCron = (all?: boolean) => call<CronList>(scoped("/v1/cron", all));
export const saveTask = (t: TaskBody) => call<Schedule>(tat(t.name), json("PUT", JSON.stringify(t)));
export const runTask = (name: string) => call<{ status: string }>(tat(name) + "/run", json("POST", "{}"));
export type RunRequest = {
  workflow?: string;
  prompt?: string;
  save?: string;
  dir?: string;
  inputs?: Record<string, string>;
};
export const runNow = (r: RunRequest) =>
  call<{ workflow?: string; session?: string }>("/v1/run", json("POST", JSON.stringify(r)));
export const removeTask = (name: string) => call<{ removed: string }>(sat(name), { method: "DELETE" });

const DAYS = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"];

// cronOf is a plain schedule as a cron line, as the daemon reads it (workflow.When); "" when
// it doesn't hold.
export function cronOf(w: When): string {
  const m = /^([01]?\d|2[0-3]):([0-5]\d)$/.exec(w.at ?? "");
  const hm = m ? `${+m[2]} ${+m[1]}` : "";
  const n = w.kind === "hours" ? (w.hours ?? 0) : (w.minutes ?? 0);
  switch (w.kind) {
    case "daily":
      return hm && hm + " * * *";
    case "weekdays":
      return hm && hm + " * * 1-5";
    case "weekly":
      return hm && DAYS.includes(w.day ?? "") ? `${hm} * * ${DAYS.indexOf(w.day ?? "")}` : "";
    case "hours":
      return n >= 1 && n <= 23 ? (n === 1 ? "0 * * * *" : `0 */${n} * * *`) : "";
    case "minutes":
      return n >= 1 && n <= 59 ? (n === 1 ? "* * * * *" : `*/${n} * * * *`) : "";
  }
  return (w.cron ?? "").trim();
}

// whenOf reads a cron line back into a plain schedule (kind cron when it is none of them).
export function whenOf(c = ""): When {
  const f = c.trim().split(/\s+/);
  const at =
    f.length === 5 && /^\d+$/.test(f[0]) && /^\d+$/.test(f[1])
      ? `${f[1].padStart(2, "0")}:${f[0].padStart(2, "0")}`
      : "";
  if (f.length === 5 && f[2] === "*" && f[3] === "*") {
    if (at && f[4] === "*") return { kind: "daily", at };
    if (at && f[4] === "1-5") return { kind: "weekdays", at };
    if (at && /^[0-6]$/.test(f[4])) return { kind: "weekly", at, day: DAYS[+f[4]] };
    if (f[0] === "0" && f[4] === "*" && (f[1] === "*" || f[1].startsWith("*/")))
      return { kind: "hours", hours: f[1] === "*" ? 1 : +f[1].slice(2) };
    if (f[1] === "*" && f[4] === "*" && (f[0] === "*" || f[0].startsWith("*/")))
      return { kind: "minutes", minutes: f[0] === "*" ? 1 : +f[0].slice(2) };
  }
  return { kind: "cron", cron: c };
}

// runBlock is why a workflow's Run button is off, "" when it can run.
export function runBlock(w: Pick<Workflow, "name" | "error">, running: boolean): string {
  if (running) return "Running now; it can run again when this run ends.";
  if (w.error) return "Its file has an error; fix it with Edit.";
  return "";
}

// A Draft is the one New automation form: a prompt that runs now (kept as a workflow when it has
// a name) or on a schedule (a cron entry).
export type Draft = {
  edit: boolean;
  name: string;
  prompt: string;
  agent: string;
  model: string;
  effort: string;
  dir: string;
  kind: string;
  when: When;
  repo: string;
  template?: string;
  // of a routine a bot has: the form keeps them
  tz?: string;
  channel?: string;
  bot?: string;
};

// draftOf is what the form sends, or why it cannot be sent yet.
export function draftOf(f: Draft): { run: RunRequest } | { task: TaskBody } | string {
  if (!f.prompt.trim()) return "Write a prompt first.";
  if (f.name && !/^[a-z0-9][a-z0-9-]{0,42}$/.test(f.name)) return "Name: a-z, 0-9 and -, up to 43 characters.";
  const dir = f.dir || undefined;
  if (f.kind === "now") return { run: { prompt: f.prompt.trim(), dir, save: f.name || undefined } };
  if (!f.name) return "Give it a name.";
  const task = {
    prompt: f.prompt.trim(),
    agent: f.agent.trim() || undefined,
    model: f.model.trim() || undefined,
    effort: f.effort || undefined,
    template: f.template,
    channel: f.channel,
    bot: f.bot,
  };
  const b: TaskBody = { name: f.name, dir, task };
  if (f.kind === "pr") {
    if (!/^[\w.-]+\/[\w.-]+$/.test(f.repo.trim())) return "Repo: owner/name.";
    return { task: { ...b, github: { event: "pr_merged", repo: f.repo.trim() } } };
  }
  const cron = cronOf({ ...f.when, kind: f.kind });
  return cron ? { task: { ...b, cron, tz: f.tz } } : "Pick a time (HH:MM), a number in range or a cron line.";
}
