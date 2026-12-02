import { Badge } from "@zovaris/sephiro/badge";
import { Button } from "@zovaris/sephiro/button";
import { Collapsible } from "@zovaris/sephiro/collapsible";
import { Drawer } from "@zovaris/sephiro/drawer";
import { EmptyState } from "@zovaris/sephiro/empty-state";
import { FilterSortMenu } from "@zovaris/sephiro/filter-sort-menu";
import { Notice } from "@zovaris/sephiro/notice";
import { SearchField } from "@zovaris/sephiro/search-field";
import { SegmentedControl } from "@zovaris/sephiro/segmented-control";
import { Select } from "@zovaris/sephiro/select";
import { TextField } from "@zovaris/sephiro/text-field";
import { Textarea } from "@zovaris/sephiro/textarea";
import "@zovaris/sephiro/css/badge.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/collapsible.css";
import "@zovaris/sephiro/css/drawer.css";
import "@zovaris/sephiro/css/empty-state.css";
import "@zovaris/sephiro/css/filter-sort-menu.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/search-field.css";
import "@zovaris/sephiro/css/segmented-control.css";
import "@zovaris/sephiro/css/select.css";
import "@zovaris/sephiro/css/text-field.css";
import "@zovaris/sephiro/css/textarea.css";
import { useEffect, useState } from "preact/hooks";
import { watch } from "../lib/live";
import { loadProjects, projectOf, type ProjectList } from "../lib/projects";
import {
  cronOf, loadSchedule, loadScheduled, loadSchedules, removeTask, runTask, saveTask, setSchedule, state, trigger, whenOf,
  type Schedule, type ScheduleDetail, type ScheduledList, type TaskBody, type TaskInfo, type Template, type When,
} from "../lib/workflows";
import { Results, runHead } from "./workflows";
import { Skeleton } from "../components/skeleton";
import "./scheduled.css";

const when = (t?: string) => (t ? new Date(t).toLocaleString([], { weekday: "short", month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }) : "");
const msg = (e: unknown) => String((e as Error)?.message ?? e);
const DAY: Record<string, string> = { sun: "Sundays", mon: "Mondays", tue: "Tuesdays", wed: "Wednesdays", thu: "Thursdays", fri: "Fridays", sat: "Saturdays" };

// words says a plain schedule the way the daemon's task list does.
function words(w: When, event?: string): string {
  if (event) return "when a PR merges";
  if (w.kind === "daily" || w.kind === "weekdays") return `${w.kind} at ${w.at}`;
  if (w.kind === "weekly") return `${DAY[w.day ?? ""] ?? w.day} at ${w.at}`;
  if (w.kind === "hours") return w.hours === 1 ? "every hour" : `every ${w.hours} hours`;
  if (w.kind === "minutes") return w.minutes === 1 ? "every minute" : `every ${w.minutes} minutes`;
  return "cron " + (w.cron ?? "");
}

type Form = { edit: boolean; name: string; prompt: string; agent: string; model: string; effort: string; dir: string; kind: string; when: When; repo: string; template?: string };

const KINDS = [["daily", "Daily at"], ["weekdays", "Weekdays at"], ["weekly", "Weekly on"], ["hours", "Every N hours"], ["minutes", "Every N minutes"], ["cron", "Cron line"], ["pr", "When a PR merges"]];

function fromTemplate(t: Template, dir: string): Form {
  return { edit: false, name: t.id, prompt: t.prompt, agent: "", model: "", effort: "", dir, kind: t.event ? "pr" : t.when.kind, when: t.when, repo: "", template: t.id };
}

function fromTask(t: TaskInfo): Form {
  const w = whenOf(t.cron);
  const pr = t.github?.event === "pr_merged";
  return { edit: true, name: t.name, prompt: t.task.prompt, agent: t.task.agent ?? "", model: t.task.model ?? "", effort: t.task.effort ?? "", dir: t.dir ?? "", kind: pr ? "pr" : w.kind, when: w, repo: t.github?.repo ?? "", template: t.task.template };
}

function body(f: Form): TaskBody | string {
  if (!/^[a-z0-9][a-z0-9-]{0,42}$/.test(f.name)) return "Name: a-z, 0-9 and -, up to 43 characters.";
  if (!f.prompt.trim()) return "The task needs a prompt.";
  const task = { prompt: f.prompt.trim(), agent: f.agent.trim() || undefined, model: f.model.trim() || undefined, effort: f.effort || undefined, template: f.template };
  const b: TaskBody = { name: f.name, dir: f.dir || undefined, task };
  if (f.kind === "pr") {
    if (!/^[\w.-]+\/[\w.-]+$/.test(f.repo.trim())) return "Repo: owner/name.";
    return { ...b, github: { event: "pr_merged", repo: f.repo.trim() } };
  }
  const cron = cronOf({ ...f.when, kind: f.kind });
  return cron ? { ...b, cron } : "Pick a time (HH:MM), a number in range or a cron line.";
}

function TaskForm({ form, projects, onClose, onSaved }: { form: Form; projects: ProjectList | null; onClose: () => void; onSaved: (name: string) => void }) {
  const [f, setF] = useState(form);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const set = (p: Partial<Form>) => setF({ ...f, ...p });
  const setW = (p: Partial<When>) => setF({ ...f, when: { ...f.when, ...p } });
  const b = body(f);
  const save = async () => {
    if (typeof b === "string") return setErr(b);
    setBusy(true);
    try {
      await saveTask(b);
      onSaved(b.name);
    } catch (e) {
      setErr(msg(e));
    }
    setBusy(false);
  };
  const dirs = projects?.projects.map((p) => ({ value: p.dir, label: p.name })) ?? [];
  if (f.dir && !dirs.some((d) => d.value === f.dir)) dirs.unshift({ value: f.dir, label: f.dir });
  const n = f.kind === "hours" ? f.when.hours : f.when.minutes;
  return (
    <Drawer open onClose={onClose} side="right" size="md" title={f.edit ? "Edit " + f.name : "New task"}
      description="A prompt that opens a session on its schedule; you get a notification and the run lands in its history."
      footer={<span class="btns">
        <Button variant="primary" disabled={busy || typeof b === "string"} onClick={save}>{f.edit ? "Save" : "Create task"}</Button>
        <Button variant="quiet" onClick={onClose}>Cancel</Button>
      </span>}>
      <div class="sched-form">
        <TextField label="Name" value={f.name} disabled={f.edit} onInput={(e) => set({ name: (e.target as HTMLInputElement).value })} hint="a-z, 0-9 and -" />
        <label class="sched-label">Prompt
          <Textarea rows={8} value={f.prompt} onInput={(e) => set({ prompt: (e.target as HTMLTextAreaElement).value })} />
        </label>
        <div class="sched-row">
          <TextField label="Agent" value={f.agent} placeholder="default" onInput={(e) => set({ agent: (e.target as HTMLInputElement).value })} />
          <TextField label="Model" value={f.model} placeholder="default" onInput={(e) => set({ model: (e.target as HTMLInputElement).value })} />
          <label class="sched-label">Effort
            <Select value={f.effort} ariaLabel="Effort" placeholder="default" onValueChange={(v) => set({ effort: v })}
              options={[{ value: "", label: "default" }, { value: "low", label: "low" }, { value: "medium", label: "medium" }, { value: "high", label: "high" }]} />
          </label>
        </div>
        <label class="sched-label">Project
          <Select value={f.dir} ariaLabel="Project" placeholder="the default project" onValueChange={(v) => set({ dir: v })} options={[{ value: "", label: "the default project" }, ...dirs]} />
        </label>
        <label class="sched-label">Schedule
          <Select value={f.kind} ariaLabel="Schedule" onValueChange={(v) => set({ kind: v })} options={KINDS.map(([value, label]) => ({ value, label }))} />
        </label>
        <div class="sched-row">
          {(f.kind === "daily" || f.kind === "weekdays" || f.kind === "weekly") && <TextField label="At" type="time" value={f.when.at ?? ""} onInput={(e) => setW({ at: (e.target as HTMLInputElement).value })} />}
          {f.kind === "weekly" && <label class="sched-label">On
            <Select value={f.when.day ?? "mon"} ariaLabel="Day" onValueChange={(v) => setW({ day: v })} options={Object.entries(DAY).map(([value, label]) => ({ value, label }))} />
          </label>}
          {(f.kind === "hours" || f.kind === "minutes") && <TextField label={f.kind === "hours" ? "Hours" : "Minutes"} type="number" min={1} max={f.kind === "hours" ? 23 : 59} value={String(n ?? "")}
            onInput={(e) => setW(f.kind === "hours" ? { hours: +(e.target as HTMLInputElement).value } : { minutes: +(e.target as HTMLInputElement).value })} />}
          {f.kind === "cron" && <TextField label="Cron" value={f.when.cron ?? ""} placeholder="0 9 * * 1-5" onInput={(e) => setW({ cron: (e.target as HTMLInputElement).value })} hint="minute hour day month weekday, local time" />}
          {f.kind === "pr" && <TextField label="Repo" value={f.repo} placeholder="owner/name" onInput={(e) => set({ repo: (e.target as HTMLInputElement).value })} hint="Needs GitHub webhooks (webhooks.github_forward); the session gets the PR's URL." />}
        </div>
        {typeof b !== "string" && <p class="hint">Runs {b.github ? "when a PR merges in " + b.github.repo : words(whenOf(b.cron))}.</p>}
        {err && <Notice variant="danger">{err}</Notice>}
      </div>
    </Drawer>
  );
}

function Status({ t, running }: { t: TaskInfo; running: boolean }) {
  if (running) return <Badge variant="accent">running</Badge>;
  if (t.error) return <Badge variant="danger">error</Badge>;
  if (t.changed) return <Badge variant="warning">changed</Badge>;
  return t.enabled ? <Badge variant="success">on</Badge> : <Badge>paused</Badge>;
}

function History({ name }: { name: string }) {
  const [d, setD] = useState<ScheduleDetail | null>(null);
  useEffect(() => {
    const load = () => loadSchedule(name).then(setD).catch(() => {});
    load();
    return watch("workflows", load);
  }, [name]);
  if (!d) return <p class="t3">Reading the runs…</p>;
  if (!d.history.length) return <p class="t3">No runs yet.</p>;
  return (
    <div class="sched-hist">
      {d.history.map((r) => (
        <Collapsible trigger={runHead(r)}>
          <Results steps={r.steps ?? []} />
        </Collapsible>
      ))}
    </div>
  );
}

function Yours({ l, projects, onEdit, onErr }: { l: ScheduledList; projects: ProjectList | null; onEdit: (f: Form) => void; onErr: (e: string) => void }) {
  const [q, setQ] = useState("");
  const [sel, setSel] = useState<string[]>([]);
  const [sort, setSort] = useState("name");
  const [open, setOpen] = useState("");
  const running = new Set(l.running);
  const failed = (t: TaskInfo) => !!t.last && t.last.status !== "ok";
  const ql = q.toLowerCase();
  const shown = l.tasks
    .filter((t) => !ql || (t.name + " " + t.task.prompt + " " + t.every).toLowerCase().includes(ql))
    .filter((t) => !sel.length || sel.some((s) => (s === "on" && t.enabled) || (s === "paused" && !t.enabled) || (s === "failed" && failed(t))))
    .sort((a, b) =>
      sort === "next" ? (a.next ?? "~").localeCompare(b.next ?? "~") :
      sort === "last" ? (b.last?.started ?? "").localeCompare(a.last?.started ?? "") :
      a.name.localeCompare(b.name));
  const act = (f: () => Promise<unknown>) => f().catch((e) => onErr(msg(e)));
  if (!l.tasks.length) return <EmptyState className="card" compact title="No scheduled tasks yet" description="Start from a template, or write a prompt and pick when it runs: daily, on weekdays, weekly, every few hours, a cron line or when a PR merges." />;
  return (
    <>
      <div class="sched-tools">
        <SearchField size="sm" placeholder="Search tasks" value={q} onInput={(e) => setQ((e.target as HTMLInputElement).value)} onClear={() => setQ("")} results={shown.length} />
        <FilterSortMenu label="Filter and sort" selected={sel} onSelectedChange={setSel} sort={sort} onSortChange={setSort}
          groups={[{ id: "state", label: "State", options: [
            { value: "on", label: "On", count: l.tasks.filter((t) => t.enabled).length },
            { value: "paused", label: "Paused", count: l.tasks.filter((t) => !t.enabled).length },
            { value: "failed", label: "Last run failed", count: l.tasks.filter(failed).length }] }]}
          sortOptions={[{ value: "name", label: "Name" }, { value: "next", label: "Next run" }, { value: "last", label: "Last run" }]} />
      </div>
      {!shown.length && <p class="t3">No task matches.</p>}
      {shown.map((t) => (
        <div class="card sched-task">
          <div class="sched-head">
            <strong>{t.name}</strong>
            <Status t={t} running={running.has(t.name)} />
            <span class="t3">{t.every}</span>
            {t.next && t.enabled && <span class="t3">next {when(t.next)}</span>}
            {t.last && <span class={t.last.status === "ok" ? "t3" : "err"}>last {t.last.status} {when(t.last.started)}{t.last.cost_usd ? ` · $${t.last.cost_usd.toFixed(2)}` : ""}</span>}
            <span class="btns sched-btns">
              <Button size="sm" disabled={running.has(t.name) || !!t.error} onClick={() => act(() => runTask(t.name))}>Run now</Button>
              <Button size="sm" variant="quiet" disabled={!!t.error} onClick={() => act(() => setSchedule(t.name, !t.enabled))}>{t.enabled ? "Pause" : "Resume"}</Button>
              <Button size="sm" variant="quiet" onClick={() => onEdit(fromTask(t))}>Edit</Button>
              <Button size="sm" variant="quiet" onClick={() => setOpen(open === t.name ? "" : t.name)} aria-expanded={open === t.name}>{open === t.name ? "Close" : "History"}</Button>
            </span>
          </div>
          <p class="hint sched-prompt">{t.task.prompt}</p>
          <p class="t3">{t.dir ? projectOf(projects ?? { projects: [], default: "" } as ProjectList, t.dir) : "default project"}{t.task.agent ? " · " + t.task.agent : ""}{t.task.model ? " · " + t.task.model : ""}{t.task.template ? " · from " + t.task.template : ""}</p>
          {t.error && <Notice variant="danger">{t.error}</Notice>}
          {open === t.name && (
            <>
              <History name={t.name} />
              <span class="btns"><Button size="sm" variant="quiet" onClick={() => confirm(`Delete ${t.name}? Its runs stay on disk.`) && act(() => removeTask(t.name))}>Delete task</Button></span>
            </>
          )}
        </div>
      ))}
    </>
  );
}

function Templates({ l, onUse }: { l: ScheduledList; onUse: (t: Template) => void }) {
  const [q, setQ] = useState("");
  const ql = q.toLowerCase();
  const shown = l.templates.filter((t) => !ql || (t.title + " " + t.description).toLowerCase().includes(ql));
  return (
    <>
      <div class="sched-tools">
        <SearchField size="sm" placeholder="Search templates" value={q} onInput={(e) => setQ((e.target as HTMLInputElement).value)} onClear={() => setQ("")} results={shown.length} />
      </div>
      <div class="sched-grid">
        {shown.map((t) => (
          <div class="card sched-tmpl">
            <strong>{t.title}</strong>
            <p class="hint">{t.description}</p>
            <span class="t3">{words(t.when, t.event)}</span>
            <span class="btns"><Button size="sm" onClick={() => onUse(t)}>Use template</Button></span>
          </div>
        ))}
      </div>
    </>
  );
}

// WorkflowSchedules is every schedule (tasks included) as the workflows know them: turn one on
// or off and read the runs it started.
function WorkflowSchedules() {
  const [l, setL] = useState<Schedule[] | null>(null);
  const [open, setOpen] = useState("");
  const [err, setErr] = useState("");
  const reload = () => loadSchedules().then((r) => setL(r.schedules)).catch((e) => setErr(msg(e)));
  useEffect(() => {
    reload();
    return watch("workflows", reload);
  }, []);
  if (!l) return err ? <Notice variant="danger">{err}</Notice> : <Skeleton shape="list" label="Reading the schedules" />;
  if (!l.length) return <EmptyState className="card" compact title="No schedules yet" description={<>A schedule starts a workflow on a cron line, a webhook, a GitHub event or a file change: <code>smithy schedule add nightly --workflow repo-health --cron "0 9 * * 1-5"</code>.</>} />;
  return (
    <>
      {err && <Notice variant="danger">{err}</Notice>}
      {l.map((s) => (
        <div class="card sched-task">
          <div class="sched-head">
            <strong>{s.name}</strong>
            <span class={state(s) === "error" ? "err" : "t3"}>{state(s)}</span>
            <code>{trigger(s)}</code>
            <a class="t3" href="#/workflows">→ {s.workflow}</a>
            {s.next && <span class="t3">next {when(s.next)}</span>}
            <span class="btns sched-btns">
              <Button size="sm" disabled={!!s.error} onClick={() => setSchedule(s.name, !s.enabled).catch((e) => setErr(msg(e)))}>{s.enabled ? "Turn off" : "Turn on"}</Button>
              <Button variant="quiet" size="sm" onClick={() => setOpen(open === s.name ? "" : s.name)} aria-expanded={open === s.name}>{open === s.name ? "Close" : "History"}</Button>
            </span>
          </div>
          {s.error && <Notice variant="danger">{s.error}</Notice>}
          {s.changed && <p class="hint">Its file or its workflow changed since it was turned on; turn it on again to let it fire.</p>}
          {open === s.name && <History name={s.name} />}
        </div>
      ))}
    </>
  );
}

// Scheduled is the scheduled tasks (a prompt that opens a session on its schedule), the
// template gallery and every workflow schedule.
export default function Scheduled() {
  const [l, setL] = useState<ScheduledList | null>(null);
  const [tab, setTab] = useState("yours");
  const [form, setForm] = useState<Form | null>(null);
  const [projects, setProjects] = useState<ProjectList | null>(null);
  const [err, setErr] = useState("");
  const reload = () => loadScheduled().then(setL).catch((e) => setErr(msg(e)));
  useEffect(() => {
    reload();
    loadProjects().then(setProjects).catch(() => {});
    return watch("workflows", reload);
  }, []);
  const def = projects?.default ?? "";
  if (!l) return err ? <section class="page"><Notice variant="danger">{err}</Notice></section> : <Skeleton shape="list" label="Reading the scheduled tasks" />;
  const on = l.tasks.filter((t) => t.enabled).length;
  return (
    <section class="page" aria-label="Scheduled">
      <header class="sched-top">
        <div>
          <h2>Scheduled</h2>
          <p>{l.tasks.length ? `${on} of ${l.tasks.length} tasks on${l.running.length ? `, ${l.running.length} running` : ""}.` : "Prompts that run on their own."}</p>
        </div>
        <Button variant="primary" onClick={() => setForm(fromTemplate({ id: "", title: "", description: "", prompt: "", when: { kind: "daily", at: "09:00" } }, def))}>New task</Button>
      </header>
      <SegmentedControl ariaLabel="Show" value={tab} onValueChange={setTab} size="sm"
        options={[{ value: "yours", label: `Yours${l.tasks.length ? " " + l.tasks.length : ""}` }, { value: "templates", label: "Templates" }, { value: "schedules", label: "Workflow schedules" }]} />
      {err && <Notice variant="danger">{err}</Notice>}
      {tab === "yours" && <Yours l={l} projects={projects} onEdit={setForm} onErr={setErr} />}
      {tab === "templates" && <Templates l={l} onUse={(t) => setForm(fromTemplate(t, def))} />}
      {tab === "schedules" && <WorkflowSchedules />}
      {form && <TaskForm form={form} projects={projects} onClose={() => setForm(null)} onSaved={() => { setForm(null); setTab("yours"); reload(); }} />}
    </section>
  );
}
