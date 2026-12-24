import { PageHead } from "../components/pagehead";
import { Scope, useScope } from "../components/scope";
import { Meter, Mk } from "../components/ledger";
import { useEffect, useState } from "preact/hooks";
import { useHashLocation } from "wouter-preact/use-hash-location";
import { Md } from "../components/md";
import { LoadError } from "../components/loaderr";
import { Empty } from "../components/empty";
import { Loading } from "../components/loading";
import { IconButton } from "@zovaris/sephiro/icon-button";
import "@zovaris/sephiro/css/icon-button.css";
import { go } from "../lib/router";
import { openPR, prSession } from "../lib/jump";
import { live } from "../lib/live";
import {
  ago,
  fieldOf,
  fileHref,
  fileOf,
  fileParts,
  loadPlan,
  loadPlanFile,
  loadPlans,
  planHref,
  plansAt,
  PLANS_HREF,
  prLabel,
  statusOf,
  type At,
  type Plan,
  type PlanFile,
  type PlanInfo,
  type PlanList,
  type TaskCard,
} from "../lib/plans";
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
    load().then(
      (v) => live && setSt({ key, v, err: "" }),
      (e) => live && setSt({ key, v: null, err: String(e?.message ?? e) }),
    );
    return () => void (live = false);
  }, [key, n]);
  const retry = () => setN(n + 1);
  return st.key === key ? { ...st, retry } : { v: null, err: "", retry };
}

// Crumbs is a plan page's way back: a back button to the level above (Esc does the same, unless
// a field or dialog has it) and the path, each level above a link.
function useEscUp(up: string) {
  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || e.defaultPrevented) return;
      const a = document.activeElement;
      if (
        a?.closest("input, textarea, select, [contenteditable], dialog, [role=dialog], [role=menu], [role=listbox]") ||
        document.querySelector("dialog[open], [role=dialog]")
      )
        return;
      location.hash = up;
    };
    addEventListener("keydown", on);
    return () => removeEventListener("keydown", on);
  }, [up]);
}

function Crumbs({ items }: { items: { label: string; href?: string }[] }) {
  const up = [...items].reverse().find((c) => c.href)?.href ?? PLANS_HREF;
  useEscUp(up);
  return (
    <div class="pl-top">
      <IconButton
        size="sm"
        className="pl-back"
        label={"Back to " + ([...items].reverse().find((c) => c.href)?.label ?? "Plans")}
        title="Back (Esc)"
        onClick={() => (location.hash = up)}
        icon={
          <svg
            viewBox="0 0 24 24"
            width="16"
            height="16"
            fill="none"
            stroke="currentColor"
            stroke-width="1.75"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="M19 12H5M11 18l-6-6 6-6" />
          </svg>
        }
      />
      <nav class="pl-crumbs" aria-label="Breadcrumb">
        {items.map((c, i) => (
          <span key={i}>
            {i > 0 && (
              <span class="pl-sep" aria-hidden="true">
                /
              </span>
            )}
            {c.href ? <a href={c.href}>{c.label}</a> : <span aria-current="page">{c.label}</span>}
          </span>
        ))}
      </nav>
    </div>
  );
}

// MK is the square a task's state wears: doing ember (working), done green, blocked red.
const MK: Record<string, string> = { doing: "run", done: "done", blocked: "fail" };
const word = (s: string) => (s === "doing" ? "working" : s);

function Status({ t }: { t: Pick<TaskCard, "status" | "blocked"> }) {
  const s = statusOf(t);
  return <span class={"pl-status lg-w " + (MK[s.label] ?? "")}>{word(s.label)}</span>;
}

function PR({ t }: { t: TaskCard }) {
  if (!t.pr) return <span class="t3">-</span>;
  const u = t.pr_url;
  if (!u) return <span>{t.pr}</span>;
  // The session working on the PR opens it in /pr; otherwise the link goes to GitHub.
  const open = (e: MouseEvent) => {
    const id = prSession(live().store.changes, u);
    if (id && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.button) {
      e.preventDefault();
      openPR(id);
    }
  };
  return (
    <a href={safeHref(u)} target="_blank" rel="noopener noreferrer" onClick={open}>
      {prLabel(t.pr)}
    </a>
  );
}

function ListPage() {
  const [all, setAll] = useScope();
  const { v: l, err, retry } = useLoad<PlanList>("list" + all, () => loadPlans(all));
  if (!l)
    return err ? (
      <section class="page">
        <PageHead title="Plans" />
        <LoadError what="plans" err={err} onRetry={retry} />
      </section>
    ) : (
      <Loading label="Reading the plans" />
    );
  const n = (p: PlanInfo, s: string) => p.counts[s] ?? 0;
  return (
    <section class="page narrow pl" aria-label="Plans">
      <PageHead
        title="Plans"
        sub={
          l.plans.length
            ? `${l.plans.length} plan${l.plans.length === 1 ? "" : "s"} in ${l.home}`
            : `No plans in ${l.home} yet.`
        }
      >
        <Scope all={all} onChange={setAll} />
      </PageHead>
      {l.plans.length === 0 ? (
        <Empty title="No plans yet" action="New session" onAction={() => go({ name: "new" })} command={ADD}>
          smelt writes a plan, a spec and its task files, to <code>{l.home}/&lt;repo&gt;/&lt;plan&gt;</code> when it
          plans work.
        </Empty>
      ) : (
        <div class={"pl-list" + (l.plans.some((p) => p.title && p.title !== p.name) ? "" : " notitle")}>
          <div class="lg-h pl-row" aria-hidden="true">
            <span class="pl-c1">Plan</span>
            <span class="pl-c2">Title</span>
            <span class="pl-c3">Done</span>
            <span class="pl-c4">Open</span>
            <span class="pl-c5">Changed</span>
          </div>
          {l.plans.map((p) => (
            <a class="lg-r pl-row pl-name" href={planHref(p.repo, p.name)} key={p.repo + "/" + p.name}>
              <span class="pl-c1">
                <span class="lg-dim">{p.repo}/</span>
                {p.name}
              </span>
              <span class="pl-c2 c">{p.title && p.title !== p.name ? p.title : ""}</span>
              <span class="pl-c3 c">
                <Progress done={n(p, "done")} total={p.total} />
              </span>
              <span class="pl-c4 c">
                {!!n(p, "doing") && (
                  <span class="pl-st">
                    <Mk c="run" />
                    {n(p, "doing")} working
                  </span>
                )}
                {!!p.blocked && (
                  <span class="pl-st">
                    <Mk c="fail" />
                    {p.blocked} blocked
                  </span>
                )}
                {!!(n(p, "todo") - p.blocked) && (
                  <span class="pl-st">
                    <Mk c="idle" />
                    {n(p, "todo") - p.blocked} todo
                  </span>
                )}
              </span>
              <span class="pl-c5 c">{ago(p.updated)}</span>
            </a>
          ))}
        </div>
      )}
    </section>
  );
}

// Progress is a plan's done tasks as a dot meter, one dot a task, then "2 of 4".
function Progress({ done, total }: { done: number; total: number }) {
  return (
    <span class="pl-prog">
      <Meter
        v={total ? done / total : 0}
        n={Math.min(Math.max(total, 1), 16)}
        tall
        tone={total > 0 && done === total ? "done" : ""}
      />
      {done} of {total}
    </span>
  );
}

// PlanPage is one plan: its name in the head with its progress, then its tasks as two-line ledger
// rows (number, title, state, PR) beside the spec, read as a document.
function PlanPage({ repo, plan }: { repo: string; plan: string }) {
  const { v: p, err, retry } = useLoad<Plan>(repo + "/" + plan, () => loadPlan(repo, plan));
  const crumbs = [{ label: "Plans", href: PLANS_HREF }, { label: `${repo}/${plan}` }];
  if (!p)
    return err ? (
      <section class="page pl">
        <Crumbs items={crumbs} />
        <LoadError what="the plan" err={err} onRetry={retry} />
      </section>
    ) : (
      <section class="page pl">
        <Crumbs items={crumbs} />
        <Loading page={false} label="Reading the plan" />
      </section>
    );
  return <PlanBody p={p} repo={repo} plan={plan} />;
}

// PlanBody is a loaded plan; the head's "Plans" is the link back (main.tsx) and Esc goes back too.
function PlanBody({ p, repo, plan }: { p: Plan; repo: string; plan: string }) {
  useEscUp(PLANS_HREF);
  const done = p.tasks.filter((t) => t.status === "done").length;
  return (
    <section class="page pl pl-plan" aria-label={`Plan ${repo}/${plan}`}>
      <PageHead
        title="Plans"
        sub={
          <span class="pl-head">
            <span class="pl-sep" aria-hidden="true">
              /
            </span>
            <b>{plan}</b>
            <Meter
              v={p.tasks.length ? done / p.tasks.length : 0}
              n={Math.min(Math.max(p.tasks.length, 1), 16)}
              tall
              tone="done"
            />
            {done} of {p.tasks.length} done{p.info.blocked ? ` · ${p.info.blocked} blocked` : ""} · changed{" "}
            {ago(p.info.updated)} · {repo}
          </span>
        }
      >
        {p.spec && (
          <a class="pl-spec lg-mono" href={fileHref(repo, plan, "spec.md")}>
            spec.md
          </a>
        )}
      </PageHead>
      <div class="pl-split">
        <section aria-label="Tasks" class="pl-sec">
          <h3 class="lg-h">
            Tasks <span class="n">{p.tasks.length}</span>
          </h3>
          {p.tasks.length === 0 && <p class="pl-none">No task files in this plan.</p>}
          {p.tasks.map((t) => (
            <div class="lg-r two pl-trow" key={t.file} data-sel={t.status === "doing" ? "" : undefined}>
              <span class="lg-mono lg-dim">{t.nn}</span>
              <span class="t">
                <a class="pl-task" href={fileHref(repo, plan, fileOf(t))}>
                  {t.title || fileOf(t)}
                </a>
                <br />
                <span class="c">
                  <Status t={t} />
                  {t.blockers.length > 0 && t.status === "todo" && <> · blocked by {t.blockers.join(", ")}</>}
                </span>
              </span>
              {t.pr && (
                <span class="lg-chip">
                  <PR t={t} />
                </span>
              )}
              {t.status === "doing" && <Mk c="run" />}
            </div>
          ))}
          {p.spec && (
            <>
              <h3 class="lg-h pl-gap">Files</h3>
              <a class="lg-r" href={fileHref(repo, plan, "spec.md")}>
                <span class="t lg-mono">spec.md</span>
                <span class="c">{ago(p.info.updated)}</span>
              </a>
            </>
          )}
        </section>
        <article aria-label="Spec" class="pl-doc">
          {p.spec ? <Md text={p.spec} /> : <p class="t3">This plan has no spec.md.</p>}
        </article>
      </div>
    </section>
  );
}

function FilePage({ at }: { at: Required<At> }) {
  const key = `${at.repo}/${at.plan}/${at.file}`;
  const { v: f, err, retry } = useLoad<PlanFile>(key, () => loadPlanFile(at.repo, at.plan, at.file));
  const { v: p } = useLoad<Plan>(at.repo + "/" + at.plan, () => loadPlan(at.repo, at.plan));
  const t = p?.tasks.find((x) => fileOf(x) === at.file);
  const crumbs = [
    { label: "Plans", href: PLANS_HREF },
    { label: `${at.repo}/${at.plan}`, href: planHref(at.repo, at.plan) },
    { label: at.file },
  ];
  if (!f)
    return err ? (
      <section class="page pl">
        <Crumbs items={crumbs} />
        <LoadError what="the file" err={err} onRetry={retry} />
      </section>
    ) : (
      <section class="page pl">
        <Crumbs items={crumbs} />
        <Loading page={false} label="Reading the file" />
      </section>
    );
  const parts = fileParts(f);
  return (
    <section class="page pl pl-file-page" aria-label={at.file}>
      <header>
        <Crumbs items={crumbs} />
        <h2>{t ? `${t.nn} · ${t.title}` : parts.title || at.file}</h2>
        {parts.fields.length === 0 && t && (
          <p class="pl-meta">
            <Status t={t} />
            {t.pr && (
              <>
                {" "}
                · PR <PR t={t} />
              </>
            )}
            {t.blockers.length > 0 && <> · after {t.blockers.join(", ")}</>}
          </p>
        )}
      </header>
      {parts.fields.length > 0 && (
        <dl class="pl-fields" aria-label="Header">
          {parts.fields.map(([k, v], i) => {
            const x = fieldOf(k, v);
            return (
              <div key={i}>
                <dt>{k}</dt>
                <dd class={x.tone ? "tone-" + x.tone : ""}>
                  {x.href ? (
                    <a href={safeHref(x.href)} target="_blank" rel="noopener noreferrer">
                      {x.label}
                    </a>
                  ) : (
                    x.label || "-"
                  )}
                </dd>
              </div>
            );
          })}
        </dl>
      )}
      {parts.md.trim() && (
        <div class="pl-doc">
          <Md text={parts.md} />
        </div>
      )}
    </section>
  );
}
