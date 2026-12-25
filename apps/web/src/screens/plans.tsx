import { useEffect, useState } from "preact/hooks";
import { useHashLocation } from "wouter-preact/use-hash-location";
import { Loading } from "../components/loading";
import { Md } from "../components/md";
import { ProjScope, useScope } from "../components/projscope";
import { Start } from "../components/start";
import { Badge, Box, Btn, Empty, Glide, I, Page, Row, Who } from "../kit/kit";
import { safeHref } from "../lib/href";
import { openPR, prSession } from "../lib/jump";
import { live, useLive } from "../lib/live";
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
import { go, href } from "../lib/router";
import { waits } from "../lib/tasks";
import "./plans.css";

const ADD = 'smithy tasks add "<title>"';

// Plans is every plan smelt keeps in ~/.smithy/plans/<repo>/<plan>, read-only: the list, then a
// plan's tasks and spec, then one file. The address names what is open, so a plan or a task file
// is a link to share.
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
    let on = true;
    load().then(
      (v) => on && setSt({ key, v, err: "" }),
      (e) => on && setSt({ key, v: null, err: String(e?.message ?? e) }),
    );
    return () => void (on = false);
  }, [key, n]);
  const retry = () => setN(n + 1);
  return st.key === key ? { ...st, retry } : { v: null, err: "", retry };
}

// Esc goes to the level above, unless a field, a menu or a dialog has it.
function useEscUp(up: string) {
  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || e.defaultPrevented) return;
      const a = document.activeElement;
      if (
        a?.closest("input, textarea, select, [contenteditable], dialog, [role=dialog], [role=menu], [role=listbox]") ||
        document.querySelector("dialog[open], [role=dialog], .pop")
      )
        return;
      location.hash = up;
    };
    addEventListener("keydown", on);
    return () => removeEventListener("keydown", on);
  }, [up]);
}

const Failed = ({ what, err, retry }: { what: string; err: string; retry: () => void }) => (
  <Empty i="warn" t={`Could not read ${what}`} d={err}>
    <Btn i="turn" on={retry}>
      Try again
    </Btn>
  </Empty>
);

const word = (s: string) => (s === "doing" ? "working" : s);

// Steps is one bar a task: done, being worked on, blocked, still to do.
const Steps = ({ of }: { of: string[] }) => (
  <div class="segs" aria-hidden="true">
    {of.map((s, i) => (
      <i key={i} class={s === "done" ? "in" : s === "doing" ? "at" : s === "blocked" ? "pl-stop" : ""} />
    ))}
  </div>
);

// Lead is who made the plan: the bot or the agent of the session it comes from, when there is one.
function Lead({ p }: { p: PlanInfo }) {
  const s = useLive().store.sessions[p.session ?? ""];
  return s ? (
    <Who bot={s.bot} agent={s.agent} z={40} />
  ) : (
    <span class="ic">
      <I n="layers" />
    </span>
  );
}

// The list only has the counts of a plan, so its bars go done, working, blocked, then the rest.
const stepsOf = (p: PlanInfo) => {
  const n = (s: string) => p.counts[s] ?? 0;
  const out = [
    ...Array(n("done")).fill("done"),
    ...Array(n("doing")).fill("doing"),
    ...Array(p.blocked).fill("blocked"),
  ];
  return [...out, ...Array(Math.max(0, p.total - out.length)).fill("todo")];
};
const countsOf = (p: PlanInfo) => {
  const n = (s: string) => p.counts[s] ?? 0;
  return [
    n("doing") && `${n("doing")} working`,
    p.blocked && `${p.blocked} blocked`,
    n("todo") - p.blocked > 0 && `${n("todo") - p.blocked} to do`,
    n("dropped") && `${n("dropped")} dropped`,
  ]
    .filter(Boolean)
    .join(", ");
};

function ListPage() {
  const [all, setAll] = useScope();
  const { v: l, err, retry } = useLoad<PlanList>("list" + all, () => loadPlans(all));
  return (
    <Page t="Plans">
      <div class="bar2">
        <ProjScope all={all} set={setAll} />
        {l && !!l.plans.length && (
          <span class="t3 s13">
            {l.plans.length} plan{l.plans.length === 1 ? "" : "s"}
          </span>
        )}
      </div>
      {err && <Failed what="the plans" err={err} retry={retry} />}
      {!l && !err && <Loading page={false} label="Reading the plans" />}
      {l && !l.plans.length && (
        <Empty
          i="layers"
          t="No plans yet"
          d={
            <>
              smelt writes a plan, a spec and its task files, to <code>{l.home}/&lt;repo&gt;/&lt;plan&gt;</code> when it
              plans work. You can also add a task in a terminal: <code>{ADD}</code>
            </>
          }
        >
          <Btn k="p" i="plus" on={() => go({ name: "new" })}>
            New session
          </Btn>
        </Empty>
      )}
      {l && !!l.plans.length && (
        <div class="plans pl-list">
          {l.plans.map((p) => (
            <a key={p.repo + "/" + p.name} href={planHref(p.repo, p.name)}>
              <div class="top">
                <Lead p={p} />
                <div class="tx">
                  <b>{p.title || p.name}</b>
                  <span class="d">
                    {p.repo}, changed {ago(p.updated)}
                  </span>
                </div>
                <span class="t3 s13">
                  {p.counts.done ?? 0} of {p.total}
                </span>
              </div>
              {p.why && <p class="pl-why">{p.why}</p>}
              {countsOf(p) && <span class="d">{countsOf(p)}</span>}
              <Steps of={stepsOf(p)} />
            </a>
          ))}
        </div>
      )}
    </Page>
  );
}

// PR opens the session working on the pull request in /pr; without one the link goes to GitHub.
function PR({ t }: { t: TaskCard }) {
  if (!t.pr) return null;
  const u = t.pr_url;
  if (!u) return <span class="t3">{t.pr}</span>;
  const open = (e: MouseEvent) => {
    const id = prSession(live().store.changes, u);
    if (id && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.button) {
      e.preventDefault();
      openPR(id);
    }
  };
  return (
    <a class="btn sm" href={safeHref(u)} target="_blank" rel="noopener noreferrer" onClick={open}>
      <I n="pr" z={14} />
      {prLabel(t.pr)}
    </a>
  );
}

function PlanPage({ repo, plan }: { repo: string; plan: string }) {
  const { v: p, err, retry } = useLoad<Plan>(repo + "/" + plan, () => loadPlan(repo, plan));
  useEscUp(PLANS_HREF);
  if (!p)
    return (
      <Page t={plan} up={PLANS_HREF}>
        {err ? <Failed what="the plan" err={err} retry={retry} /> : <Loading page={false} label="Reading the plan" />}
      </Page>
    );
  return <PlanBody p={p} repo={repo} plan={plan} />;
}

function PlanBody({ p, repo, plan }: { p: Plan; repo: string; plan: string }) {
  const [tab, setTab] = useState<"Tasks" | "Spec">("Tasks");
  const done = p.tasks.filter((t) => t.status === "done").length;
  const ready = p.tasks.some((t) => t.status === "todo" && !waits(p, t));
  return (
    <Page t={p.info.title || plan} up={PLANS_HREF}>
      {p.info.why && <p class="why">{p.info.why}</p>}
      <p class="pl-sub">
        {repo}. {done} of {p.tasks.length} done
        {p.info.blocked ? `, ${p.info.blocked} blocked` : ""}. Changed {ago(p.info.updated)}.
      </p>
      <div class="pl-steps">
        <Steps of={p.tasks.map((t) => statusOf(t).label)} />
      </div>
      <div class="bar2 pl-bar">
        <Glide cls="seg" label="Plan">
          {(["Tasks", "Spec"] as const).map((t) => (
            <button type="button" key={t} aria-pressed={tab === t} onClick={() => setTab(t)}>
              {t}
            </button>
          ))}
        </Glide>
        <span class="sp" />
        {p.info.session && (
          <a class="btn" href={href({ name: "session", id: p.info.session })}>
            <I n="chat" z={16} />
            Open the conversation
          </a>
        )}
      </div>
      {tab === "Tasks" && ready && !p.info.project && (
        <p class="pl-sub">
          No project here is called {repo}, so a task cannot start from this page.{" "}
          <a class="lk" href="#/projects">
            Add its folder
          </a>
        </p>
      )}
      {tab === "Tasks" ? (
        <Box pad={!p.tasks.length}>
          {!p.tasks.length && <p class="nil">No task files in this plan.</p>}
          {p.tasks.map((t, i) => {
            const s = statusOf(t).label;
            const stop = waits(p, t);
            return (
              <Row
                key={t.file}
                href={fileHref(repo, plan, fileOf(t))}
                lead={
                  <span class={`tick ${s === "done" ? "done" : s === "doing" ? "now" : ""}`}>
                    {s === "done" ? <I n="check" z={15} /> : s === "doing" ? <i /> : i + 1}
                  </span>
                }
                t={t.title || fileOf(t)}
                d={stop || `Task ${t.nn}, ${t.status === "todo" ? "ready to start" : word(s)}`}
                right={
                  <>
                    {s === "blocked" && <Badge k="fail">blocked</Badge>}
                    {s === "doing" && <Badge k="ember">working</Badge>}
                    <PR t={t} />
                    {t.status === "todo" && !stop && p.info.project && <Start t={t} project={p.info.project} />}
                  </>
                }
              />
            );
          })}
        </Box>
      ) : (
        <Box pad>
          <article class="pl-doc" aria-label="Spec">
            {p.spec ? <Md text={p.spec} /> : <p class="nil">This plan has no spec.md.</p>}
          </article>
        </Box>
      )}
    </Page>
  );
}

function FilePage({ at }: { at: Required<At> }) {
  const key = `${at.repo}/${at.plan}/${at.file}`;
  const { v: f, err, retry } = useLoad<PlanFile>(key, () => loadPlanFile(at.repo, at.plan, at.file));
  const { v: p } = useLoad<Plan>(at.repo + "/" + at.plan, () => loadPlan(at.repo, at.plan));
  const t = p?.tasks.find((x) => fileOf(x) === at.file);
  const up = planHref(at.repo, at.plan);
  useEscUp(up);
  const parts = f && fileParts(f);
  const title = t ? `${t.nn} · ${t.title}` : parts?.title || at.file;
  if (!f || !parts)
    return (
      <Page t={title} up={up}>
        {err ? <Failed what="the file" err={err} retry={retry} /> : <Loading page={false} label="Reading the file" />}
      </Page>
    );
  const stop = p && t ? waits(p, t) : "";
  return (
    <Page t={title} up={up}>
      <p class="why">
        {at.repo}, {at.file}
        {stop && `. ${stop}`}
      </p>
      {t?.status === "todo" && !stop && p?.info.project && (
        <div class="bar2">
          <Start t={t} project={p.info.project} />
        </div>
      )}
      {!parts.fields.length && t && (
        <div class="bar2">
          <Badge k={t.blocked ? "fail" : t.status === "doing" ? "ember" : t.status === "done" ? "ok" : ""}>
            {word(statusOf(t).label)}
          </Badge>
          <PR t={t} />
        </div>
      )}
      {!!parts.fields.length && (
        <Box pad>
          <dl class="pl-fields">
            {parts.fields.map(([k, v], i) => {
              const x = fieldOf(k, v);
              return (
                <div key={i}>
                  <dt>{k}</dt>
                  <dd class={x.tone ? "pl-" + x.tone : ""}>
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
        </Box>
      )}
      {parts.md.trim() && (
        <Box pad>
          <article class="pl-doc">
            <Md text={parts.md} />
          </article>
        </Box>
      )}
    </Page>
  );
}
