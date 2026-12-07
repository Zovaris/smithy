import { PageHead } from "../components/pagehead";
import { Scope, useScope } from "../components/scope";
import { Table } from "@zovaris/sephiro/table";
import "@zovaris/sephiro/css/table.css";
import { useEffect, useState } from "preact/hooks";
import { useHashLocation } from "wouter-preact/use-hash-location";
import { Md } from "../components/md";
import { LoadError } from "../components/loaderr";
import { Empty } from "../components/empty";
import { FileSk, PlanSk, PlansSk } from "../components/pagehead";
import { IconButton } from "@zovaris/sephiro/icon-button";
import "@zovaris/sephiro/css/icon-button.css";
import { LogTable } from "../components/logtable";
import { go } from "../lib/router";
import { openPR, prSession } from "../lib/jump";
import { live } from "../lib/live";
import { ago, fieldOf, fileHref, fileOf, fileParts, loadPlan, loadPlanFile, loadPlans, planHref, plansAt, PLANS_HREF, prLabel, statusOf, type At, type Plan, type PlanFile, type PlanInfo, type PlanList, type TaskCard } from "../lib/plans";
import "./plans.css";
import { safeHref } from "../lib/href";

const ADD = 'smithy tasks add "<title>"';

// Plans is every plan smelt keeps in ~/.smithy/plans/<repo>/<plan>, read-only: the list, then a
// plan's tasks (status, PR) and spec, then one file. The address names what is open, so a plan or
// a task file is a link to share; the TUI's /plans reads the same data from the daemon.
export default function Plans() {
  const at = plansAt(useHashLocation()[0]);
  if (at.repo && at.plan && at.file) return <FilePage at={at as Required<At>} />;
  if (at.repo && at.plan) return <PlanPage repo={at.repo} plan={at.plan} />;
  return <ListPage />;
}

// useLoad runs load whenever key changes and keeps its result or error.
function useLoad<T>(key: string, load: () => Promise<T>): { v: T | null; err: string; retry: () => void } {
  const [n, setN] = useState(0);
  const [st, setSt] = useState<{ key: string; v: T | null; err: string }>({ key: "", v: null, err: "" });
  useEffect(() => {
    let live = true;
    load().then((v) => live && setSt({ key, v, err: "" }), (e) => live && setSt({ key, v: null, err: String(e?.message ?? e) }));
    return () => void (live = false);
  }, [key, n]);
  const retry = () => setN(n + 1);
  return st.key === key ? { ...st, retry } : { v: null, err: "", retry };
}

// Crumbs is a plan page's way back: a back button to the level above (Esc does the same, unless
// a field or dialog has it) and the path, each level above a link.
function Crumbs({ items }: { items: { label: string; href?: string }[] }) {
  const up = [...items].reverse().find((c) => c.href)?.href ?? PLANS_HREF;
  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || e.defaultPrevented) return;
      const a = document.activeElement;
      if (a?.closest("input, textarea, select, [contenteditable], dialog, [role=dialog], [role=menu], [role=listbox]") || document.querySelector("dialog[open], [role=dialog]")) return;
      location.hash = up;
    };
    addEventListener("keydown", on);
    return () => removeEventListener("keydown", on);
  }, [up]);
  return (
    <div class="pl-top">
      <IconButton size="sm" className="pl-back" label={"Back to " + ([...items].reverse().find((c) => c.href)?.label ?? "Plans")} title="Back (Esc)" onClick={() => (location.hash = up)} icon={<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M19 12H5M11 18l-6-6 6-6" /></svg>} />
      <nav class="pl-crumbs" aria-label="Breadcrumb">
        {items.map((c, i) => (
          <span key={i}>{i > 0 && <span class="pl-sep" aria-hidden="true">/</span>}{c.href ? <a href={c.href}>{c.label}</a> : <span aria-current="page">{c.label}</span>}</span>
        ))}
      </nav>
    </div>
  );
}

function Status({ t }: { t: Pick<TaskCard, "status" | "blocked"> }) {
  const s = statusOf(t);
  return <span class={"pl-status" + (s.tone ? " tone-" + s.tone : "")}>{s.label}</span>;
}

function PR({ t }: { t: TaskCard }) {
  if (!t.pr) return <span class="t3">-</span>;
  const u = t.pr_url;
  if (!u) return <span>{t.pr}</span>;
  // The session working on the PR opens it in /pr; otherwise the link goes to GitHub.
  const open = (e: MouseEvent) => {
    const id = prSession(live().store.changes, u);
    if (id && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.button) { e.preventDefault(); openPR(id); }
  };
  return <a href={safeHref(u)} target="_blank" rel="noopener noreferrer" onClick={open}>{prLabel(t.pr)}</a>;
}

type LR = Record<string, unknown> & { id: string; p: PlanInfo };

function ListPage() {
  const [all, setAll] = useScope();
  const { v: l, err, retry } = useLoad<PlanList>("list" + all, () => loadPlans(all));
  if (!l) return err ? <section class="page"><PageHead title="Plans" /><LoadError what="plans" err={err} onRetry={retry} /></section> : <PlansSk />;
  const rows: LR[] = l.plans.map((p) => ({ id: p.repo + "/" + p.name, p }));
  const n = (p: PlanInfo, s: string) => p.counts[s] ?? 0;
  return (
    <section class="page pl" aria-label="Plans">
      <PageHead title="Plans" sub={l.plans.length ? `${l.plans.length} plan${l.plans.length === 1 ? "" : "s"} in ${l.home}` : `No plans in ${l.home} yet.`}>
        <Scope all={all} onChange={setAll} />
      </PageHead>
      {l.plans.length === 0 ? (
        <Empty title="No plans yet" action="New session" onAction={() => go({ name: "new" })} command={ADD}>
          smelt writes a plan, a spec and its task files, to <code>{l.home}/&lt;repo&gt;/&lt;plan&gt;</code> when it plans work.
        </Empty>
      ) : (
        <div class="card scrollx">
          <Table density="compact" rowKey="id" rows={rows} emptyMessage="No plans yet." columns={[
            { key: "plan", label: "Plan", render: (r: LR) => <a class="pl-name" href={planHref(r.p.repo, r.p.name)}><span class="t3">{r.p.repo}/</span>{r.p.name}</a> },
            { key: "title", label: "Title", render: (r: LR) => <span class="pl-title">{r.p.title || <span class="t3">no spec</span>}</span> },
            { key: "done", label: "Done", align: "end", render: (r: LR) => <Progress done={n(r.p, "done")} total={r.p.total} /> },
            { key: "doing", label: "Doing", align: "end", render: (r: LR) => <span class={n(r.p, "doing") ? "tone-warn" : "t3"}>{n(r.p, "doing")}</span> },
            { key: "todo", label: "Todo", align: "end", render: (r: LR) => <span class="t3">{n(r.p, "todo") - r.p.blocked}</span> },
            { key: "blocked", label: "Blocked", align: "end", render: (r: LR) => <span class={r.p.blocked ? "tone-err" : "t3"}>{r.p.blocked}</span> },
            { key: "changed", label: "Changed", align: "end", render: (r: LR) => <span class="t3">{ago(r.p.updated)}</span> },
          ]} />
        </div>
      )}
    </section>
  );
}

function Progress({ done, total }: { done: number; total: number }) {
  const full = total > 0 && done === total;
  return (
    <span class={"pl-prog" + (full ? " tone-ok" : "")}>
      <span class="pl-bar" aria-hidden="true"><span style={{ width: total ? `${(100 * done) / total}%` : "0" }} /></span>
      {done}/{total}
    </span>
  );
}

type TR = Record<string, unknown> & { id: string; t: TaskCard };

function PlanPage({ repo, plan }: { repo: string; plan: string }) {
  const { v: p, err, retry } = useLoad<Plan>(repo + "/" + plan, () => loadPlan(repo, plan));
  const crumbs = [{ label: "Plans", href: PLANS_HREF }, { label: `${repo}/${plan}` }];
  if (!p) return err ? <section class="page pl"><Crumbs items={crumbs} /><LoadError what="the plan" err={err} onRetry={retry} /></section> : <PlanSk crumbs={<Crumbs items={crumbs} />} />;
  const rows: TR[] = p.tasks.map((t) => ({ id: t.file, t }));
  const done = p.tasks.filter((t) => t.status === "done").length;
  return (
    <section class="page pl" aria-label={`Plan ${repo}/${plan}`}>
      <header>
        <Crumbs items={crumbs} />
        <h2>{p.info.title || plan}</h2>
        <p>{repo}/{plan} · {done} of {p.tasks.length} done{p.info.blocked ? ` · ${p.info.blocked} blocked` : ""} · changed {ago(p.info.updated)}</p>
      </header>
      <section aria-label="Tasks" class="pl-sec">
        <h3>Tasks</h3>
        <LogTable label="Tasks" noun="task" empty="No task files in this plan." cols={["#", "status", "PR", "task"]} rows={rows.map((r) => ({
          key: r.id,
          level: statusOf(r.t).tone === "err" ? "err" : r.t.blocked ? "warn" : "",
          cells: [r.t.nn, <Status t={r.t} />, <PR t={r.t} />, <a class="pl-task" href={fileHref(repo, plan, fileOf(r.t))}>{r.t.title || fileOf(r.t)}</a>],
          detail: r.t.blockers.length ? "blocked by " + r.t.blockers.join(", ") + "\n" + fileOf(r.t) : undefined,
        }))} />
      </section>
      <section aria-label="Spec" class="pl-sec">
        <h3>Spec {p.spec && <a class="pl-file" href={fileHref(repo, plan, "spec.md")}>spec.md</a>}</h3>
        <div class="card pl-doc">{p.spec ? <Md text={p.spec} /> : <p class="t3">This plan has no spec.md.</p>}</div>
      </section>
    </section>
  );
}

function FilePage({ at }: { at: Required<At> }) {
  const key = `${at.repo}/${at.plan}/${at.file}`;
  const { v: f, err, retry } = useLoad<PlanFile>(key, () => loadPlanFile(at.repo, at.plan, at.file));
  const { v: p } = useLoad<Plan>(at.repo + "/" + at.plan, () => loadPlan(at.repo, at.plan));
  const t = p?.tasks.find((x) => fileOf(x) === at.file);
  const crumbs = [{ label: "Plans", href: PLANS_HREF }, { label: `${at.repo}/${at.plan}`, href: planHref(at.repo, at.plan) }, { label: at.file }];
  if (!f) return err ? <section class="page pl"><Crumbs items={crumbs} /><LoadError what="the file" err={err} onRetry={retry} /></section> : <FileSk crumbs={<Crumbs items={crumbs} />} />;
  const parts = fileParts(f);
  return (
    <section class="page pl pl-file-page" aria-label={at.file}>
      <header>
        <Crumbs items={crumbs} />
        <h2>{t ? `${t.nn} · ${t.title}` : parts.title || at.file}</h2>
        {parts.fields.length === 0 && t && <p class="pl-meta"><Status t={t} />{t.pr && <> · PR <PR t={t} /></>}{t.blockers.length > 0 && <> · after {t.blockers.join(", ")}</>}</p>}
      </header>
      {parts.fields.length > 0 && (
        <dl class="card pl-fields" aria-label="Header">
          {parts.fields.map(([k, v], i) => {
            const x = fieldOf(k, v);
            return <div key={i}><dt>{k}</dt><dd class={x.tone ? "tone-" + x.tone : ""}>{x.href ? <a href={safeHref(x.href)} target="_blank" rel="noopener noreferrer">{x.label}</a> : x.label || "-"}</dd></div>;
          })}
        </dl>
      )}
      {parts.md.trim() && <div class="card pl-doc"><Md text={parts.md} /></div>}
    </section>
  );
}
