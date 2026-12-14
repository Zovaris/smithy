import { Badge } from "@zovaris/sephiro/badge";
import { Button } from "@zovaris/sephiro/button";
import { Collapsible } from "@zovaris/sephiro/collapsible";
import { FilterSortMenu } from "@zovaris/sephiro/filter-sort-menu";
import { Notice } from "@zovaris/sephiro/notice";
import { SearchField } from "@zovaris/sephiro/search-field";
import { SegmentedControl } from "@zovaris/sephiro/segmented-control";
import "@zovaris/sephiro/css/badge.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/collapsible.css";
import "@zovaris/sephiro/css/filter-sort-menu.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/search-field.css";
import "@zovaris/sephiro/css/segmented-control.css";
import { useEffect, useState } from "preact/hooks";
import { watch } from "../lib/live";
import { projectOf, type ProjectList } from "../lib/projects";
import {
  loadSchedule,
  loadCron,
  removeTask,
  runNow,
  runTask,
  setSchedule,
  type ScheduleDetail,
  type CronList,
  type Draft,
  type TaskInfo,
  type Template,
  runBlock,
} from "../lib/workflows";
import { fromTask, fromTemplate, words } from "./newautomation";
import { Empty } from "../components/empty";
import { Spend } from "../components/spend";
import { Results, runHead } from "./workflows";
import { href } from "../lib/router";
import { navigate } from "wouter-preact/use-hash-location";
import { Loading } from "../components/loading";
import "./cron.css";

const when = (t?: string) =>
  t
    ? new Date(t).toLocaleString([], {
        weekday: "short",
        month: "short",
        day: "numeric",
        hour: "2-digit",
        minute: "2-digit",
      })
    : "";
const msg = (e: unknown) => String((e as Error)?.message ?? e);

// what is what an entry runs: its prompt, or its workflow.
const what = (t: TaskInfo) => t.task?.prompt ?? "→ workflow " + t.workflow;

function Status({ t, running }: { t: TaskInfo; running: boolean }) {
  if (running) return <Badge variant="accent">running</Badge>;
  if (t.error) return <Badge variant="danger">error</Badge>;
  if (t.changed) return <Badge variant="warning">changed</Badge>;
  return t.enabled ? <Badge variant="success">on</Badge> : <Badge>paused</Badge>;
}

function History({ name }: { name: string }) {
  const [d, setD] = useState<ScheduleDetail | null>(null);
  useEffect(() => {
    const load = () =>
      loadSchedule(name)
        .then(setD)
        .catch(() => {});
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

function Yours({
  l,
  projects,
  onTemplates,
  onEdit,
  onErr,
}: {
  l: CronList;
  projects: ProjectList | null;
  onTemplates: () => void;
  onEdit: (f: Draft) => void;
  onErr: (e: string) => void;
}) {
  const [q, setQ] = useState("");
  const [sel, setSel] = useState<string[]>([]);
  const [sort, setSort] = useState("name");
  const [open, setOpen] = useState("");
  const running = new Set(l.running);
  const failed = (t: TaskInfo) => !!t.last && t.last.status !== "ok";
  const ql = q.toLowerCase();
  const shown = l.cron
    .filter((t) => !ql || (t.name + " " + what(t) + " " + t.every).toLowerCase().includes(ql))
    .filter(
      (t) =>
        !sel.length ||
        sel.some((s) => (s === "on" && t.enabled) || (s === "paused" && !t.enabled) || (s === "failed" && failed(t))),
    )
    .sort((a, b) =>
      sort === "next"
        ? (a.next ?? "~").localeCompare(b.next ?? "~")
        : sort === "last"
          ? (b.last?.started ?? "").localeCompare(a.last?.started ?? "")
          : a.name.localeCompare(b.name),
    );
  const act = (f: () => Promise<unknown>) => f().catch((e) => onErr(msg(e)));
  if (!l.cron.length)
    return (
      <Empty
        title="Nothing on cron yet"
        action="Start from a template"
        onAction={onTemplates}
        command={'smithy cron add nightly --workflow repo-health --when "weekdays at 9:00"'}
      >
        Prompts and workflows that run on their own: daily, on weekdays, weekly, every few hours, a cron line or when a
        PR merges. Start from a template, write your own with New automation, or put a workflow on cron from a terminal.
      </Empty>
    );
  return (
    <>
      <div class="sched-tools">
        <SearchField
          size="sm"
          placeholder="Search"
          value={q}
          onInput={(e) => setQ((e.target as HTMLInputElement).value)}
          onClear={() => setQ("")}
          results={shown.length}
        />
        <FilterSortMenu
          label="Filter and sort"
          selected={sel}
          onSelectedChange={setSel}
          sort={sort}
          onSortChange={setSort}
          groups={[
            {
              id: "state",
              label: "State",
              options: [
                { value: "on", label: "On", count: l.cron.filter((t) => t.enabled).length },
                { value: "paused", label: "Paused", count: l.cron.filter((t) => !t.enabled).length },
                { value: "failed", label: "Last run failed", count: l.cron.filter(failed).length },
              ],
            },
          ]}
          sortOptions={[
            { value: "name", label: "Name" },
            { value: "next", label: "Next run" },
            { value: "last", label: "Last run" },
          ]}
        />
      </div>
      {!shown.length && <p class="t3">No task matches.</p>}
      {shown.map((t) => (
        <div class="card sched-task">
          <div class="sched-head">
            <strong>{t.name}</strong>
            <Status t={t} running={running.has(t.name)} />
            <span class="t3">{t.every}</span>
            {t.next && t.enabled && <span class="t3">next {when(t.next)}</span>}
            {t.last && (
              <span class={t.last.status === "ok" ? "t3" : "err"}>
                last {t.last.status} {when(t.last.started)}
                {t.last.cost_usd ? ` · $${t.last.cost_usd.toFixed(2)}` : ""}
              </span>
            )}
            <span class="btns sched-btns">
              <Button
                size="sm"
                disabled={running.has(t.name) || !!t.error}
                title={runBlock(t, running.has(t.name)) || undefined}
                onClick={() => act(() => runTask(t.name))}
              >
                Run now
              </Button>
              <Button
                size="sm"
                variant="quiet"
                disabled={!!t.error}
                onClick={() => act(() => setSchedule(t.name, !t.enabled))}
              >
                {t.enabled ? "Pause" : "Resume"}
              </Button>
              {t.task ? (
                <Button size="sm" variant="quiet" onClick={() => onEdit(fromTask({ ...t, task: t.task! }))}>
                  Edit
                </Button>
              ) : (
                <a class="t3" href="#/automations/workflows">
                  edit the workflow
                </a>
              )}
              <Button
                size="sm"
                variant="quiet"
                onClick={() => setOpen(open === t.name ? "" : t.name)}
                aria-expanded={open === t.name}
              >
                {open === t.name ? "Close" : "History"}
              </Button>
            </span>
          </div>
          <p class="hint sched-prompt">{what(t)}</p>
          {t.task && (
            <p class="t3">
              {t.dir ? projectOf(projects ?? ({ projects: [], default: "" } as ProjectList), t.dir) : "default project"}
              {t.task.agent ? " · " + t.task.agent : ""}
              {t.task.model ? " · " + t.task.model : ""}
              {t.task.template ? " · from " + t.task.template : ""}
            </p>
          )}
          {t.error && <Notice variant="danger">{t.error}</Notice>}
          {open === t.name && (
            <>
              <History name={t.name} />
              <span class="btns">
                <Button
                  size="sm"
                  variant="quiet"
                  onClick={() => confirm(`Delete ${t.name}? Its runs stay on disk.`) && act(() => removeTask(t.name))}
                >
                  Delete
                </Button>
              </span>
            </>
          )}
        </div>
      ))}
    </>
  );
}

function Templates({ l, onUse, onRun }: { l: CronList; onUse: (t: Template) => void; onRun: (t: Template) => void }) {
  const [q, setQ] = useState("");
  const ql = q.toLowerCase();
  const shown = l.templates.filter((t) => !ql || (t.title + " " + t.description).toLowerCase().includes(ql));
  return (
    <>
      <div class="sched-tools">
        <SearchField
          size="sm"
          placeholder="Search templates"
          value={q}
          onInput={(e) => setQ((e.target as HTMLInputElement).value)}
          onClear={() => setQ("")}
          results={shown.length}
        />
      </div>
      <div class="sched-grid">
        {shown.map((t) => (
          <div class="card sched-tmpl">
            <strong>{t.title}</strong>
            <p class="hint">{t.description}</p>
            <span class="t3">{words(t.when, t.event)}</span>
            <span class="btns">
              <Button size="sm" onClick={() => onUse(t)}>
                Use template
              </Button>
              <Button size="sm" variant="quiet" onClick={() => onRun(t)}>
                Run once
              </Button>
            </span>
          </div>
        ))}
      </div>
    </>
  );
}

// Cron is the Automations page's Cron tab: every cron entry (a prompt or a workflow on a trigger)
// and the template gallery. New and edited entries open the page's one form (onEdit).
export default function Cron({
  projects,
  onEdit,
  all,
}: {
  projects: ProjectList | null;
  onEdit: (d: Draft) => void;
  all?: boolean;
}) {
  const [l, setL] = useState<CronList | null>(null);
  const [tab, setTab] = useState("yours");
  const [err, setErr] = useState("");
  const reload = () =>
    loadCron(all)
      .then(setL)
      .catch((e) => setErr(msg(e)));
  useEffect(() => {
    reload();
    return watch("workflows", reload);
  }, []);
  const def = projects?.default ?? "";
  if (!l) return err ? <Notice variant="danger">{err}</Notice> : <Loading label="Reading cron" />;
  const on = l.cron.filter((t) => t.enabled).length;
  return (
    <div class="auto-tab" aria-label="Cron">
      {!!l.cron.length && (
        <p class="hint">
          {`${on} of ${l.cron.length} on${l.running.length ? `, ${l.running.length} running` : ""}. `}
          <Spend />
        </p>
      )}
      <SegmentedControl
        ariaLabel="Show"
        value={tab}
        onValueChange={setTab}
        size="sm"
        options={[
          { value: "yours", label: `Yours${l.cron.length ? " " + l.cron.length : ""}` },
          { value: "templates", label: "Templates" },
        ]}
      />
      {err && <Notice variant="danger">{err}</Notice>}
      {tab === "yours" && (
        <Yours l={l} projects={projects} onTemplates={() => setTab("templates")} onEdit={onEdit} onErr={setErr} />
      )}
      {tab === "templates" && (
        <Templates
          l={l}
          onUse={(t) => onEdit(fromTemplate(t, def))}
          onRun={(t) =>
            runNow({ workflow: t.id, dir: def }).then(
              (r) => r.session && navigate(href({ name: "session", id: r.session })),
              (e) => setErr(msg(e)),
            )
          }
        />
      )}
    </div>
  );
}
