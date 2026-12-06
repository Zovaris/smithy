import { useEffect, useState } from "preact/hooks";
import { Composer } from "./composer";
import { lazy, Suspense } from "preact/compat";
import { Badge } from "@zovaris/sephiro/badge";
import { Button } from "@zovaris/sephiro/button";
import { Collapsible } from "@zovaris/sephiro/collapsible";
import { ConversationList } from "@zovaris/sephiro/conversation-list";
import { EmptyState } from "@zovaris/sephiro/empty-state";
import { Icon } from "@zovaris/sephiro/icon";
import { Notice } from "@zovaris/sephiro/notice";
import { RadioGroup } from "@zovaris/sephiro/radio-group";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import { SegmentedControl } from "@zovaris/sephiro/segmented-control";
import "@zovaris/sephiro/css/badge.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/collapsible.css";
import "@zovaris/sephiro/css/conversation-list.css";
import "@zovaris/sephiro/css/empty-state.css";
import "@zovaris/sephiro/css/icon.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/radio-group.css";
import "@zovaris/sephiro/css/section-header.css";
import "@zovaris/sephiro/css/segmented-control.css";
import { startSession, useLive } from "../../lib/live";
import { effortOptions } from "../../lib/parity";
import { addProject, loadProjects, startDir, type ProjectList } from "../../lib/projects";
import { go } from "../../lib/router";
import { recent } from "../../lib/recent";
import { St } from "../../components/ui";
import { choice, defaultsLine, isDefault, type Ready, type Setup } from "../../lib/setup";
import { Spend } from "../../components/spend";
import { agentName, ago, type Sess } from "../../lib/store";
import { Skeleton } from "../../components/skeleton";
import "./newsession.css";

const STARTERS: Record<string, string> = {
  smelt: "Fix the failing CI on this branch",
  scout: "Explain how this repo is laid out",
  tend: "Get my open PRs green",
  ledger: "Record the last decision as an ADR",
  warden: "Run the tasks in tasks/ in parallel",
};
const DIR = "smithy.dir";
const FolderPicker = lazy(() => import("../../components/folderpicker"));
const ModelSelect = lazy(() => import("./modelselect").then((m) => ({ default: m.ModelSelect })));

function remembered(): string {
  try {
    return localStorage.getItem(DIR) ?? "";
  } catch {
    return "";
  }
}

const modelOf = (r: Ready, s: Setup) => (!s.chosen || !isDefault(r, s.default) ? "" : r.kind === "api" ? s.default.agent.split("/").slice(1).join("/") : s.default.model ?? "");

// NewSession starts from intent: the composer first, one row that says the defaults it will use
// (agent, model, effort, project, from the last choice and the set default), and one Options
// disclosure to change any of them.
const Splash = lazy(() => import("../../components/splash"));
const ServersHome = lazy(() => import("../../components/servers").then((m) => ({ default: m.ServersHome })));

export function NewSession({ setup, recent: recentList, host, shimmer, onAction }: { setup: Setup | null; recent: Sess[]; host: string; shimmer?: number; onAction: (a: string) => void }) {
  const [projects, setProjects] = useState<ProjectList | null>(null);
  const [perr, setPerr] = useState("");
  const [dir, setDir] = useState("");
  const [browse, setBrowse] = useState(false);
  const [pick, setPick] = useState("");
  const [model, setModel] = useState("");
  const [effort, setEffort] = useState("");
  const [draft, setDraft] = useState<string | undefined>();
  const [opts, setOpts] = useState(false);
  const ready = setup?.agents.filter((a) => a.ready) ?? [];
  const missing = (setup?.agents.length ?? 0) - ready.length;
  const cur = setup?.agents.find((a) => a.name === pick);
  const effs = cur ? effortOptions(cur.name) : [];

  useEffect(() => {
    loadProjects()
      .then((l) => {
        setProjects(l);
        setDir(startDir(l, remembered()));
      })
      .catch((e) => setPerr(String(e.message ?? e)));
  }, []);
  useEffect(() => {
    if (!setup || pick) return;
    const d = setup.agents.find((a) => a.ready && setup.chosen && isDefault(a, setup.default)) ?? ready[0];
    if (d) choose(d);
  }, [setup]);

  function choose(r: Ready) {
    if (!r.ready || !setup) return;
    setPick(r.name);
    setModel(modelOf(r, setup));
    setEffort("");
  }

  const add = async (d: string, def: boolean) => {
    const l = await addProject(d, def);
    setProjects(l);
    setDir(l.projects.find((p) => p.dir === d)?.dir ?? l.projects[l.projects.length - 1]?.dir ?? d);
    return "";
  };
  const makeDefault = async (d: string) => setProjects(await addProject(d, true));

  const send = async (text: string) => {
    if (!dir) return "Add a project first.";
    if (!cur) return "Pick an agent first.";
    const c = choice(cur, model);
    if (!c) return "An API agent needs a model.";
    const s = await startSession({ ...c, effort, dir, message: text });
    try {
      localStorage.setItem(DIR, dir);
    } catch {
      /* not remembered */
    }
    go({ name: "session", id: s.id });
    return "";
  };

  // The welcome mark shows only once the replay says there are no sessions, never before data lands.
  const synced = !!useLive().synced;
  const skills = setup?.skills ?? [];
  const starters = skills.filter((k) => STARTERS[k]);
  const ag = cur ? agentName(cur.name) : "an agent";
  const pl = projects?.projects ?? [];
  const near = recent(recentList, dir);
  const proj = pl.find((p) => p.dir === dir)?.name ?? "";
  const noProject = !!projects && !pl.length;
  const summary = cur ? defaultsLine({ agent: agentName(cur.name), model, effort, project: proj }) : setup ? "No agent set up" : "Reading the agents…";
  return (
    <>
      <div class="scroll">
        <section class="hello ns" aria-label="New session">
          <header>
          {synced && !recentList.length && <Suspense fallback={null}><Splash /></Suspense>}
            <h2>New session</h2>
            <Badge size="md" className="host"><Icon name="server" size={14} />{host}</Badge>
          </header>

          {perr && <Notice variant="danger">{perr}</Notice>}
          {noProject && (
            <EmptyState compact className="card" icon={<Icon name="folder" />} title={`No projects on ${host} yet`} description="A session runs in a project folder."
              action={<Button variant="primary" size="sm" onClick={() => setBrowse(true)}><Icon name="plus" size={14} />Add project</Button>} />
          )}

          <div class="ns-compose">
            <Composer
              placeholder={noProject ? `Add a project, then ask ${ag} to…` : `Ask ${ag} to…`}
              skills={skills}
              paths={setup?.paths}
              agent={cur?.name ?? ""}
              shimmer={shimmer}
              draft={draft}
              canSend={!!cur && !!dir}
              onSend={send}
              onAction={onAction}
            />
          </div>

          <div class="ns-opts">
            <Collapsible open={opts} onOpenChange={setOpts} trigger={
              <span class="ns-sum">
                <span class="t3 small ns-toggle">{opts ? "Hide options" : "Options"}</span>
                <Badge size="md" className="pill" title="What this session starts with"><Icon name="term" size={14} /><span class="ns-line">{summary}</span></Badge>
              </span>
            }>
              <div class="ns-body">
                <div>
                  <SectionHeader as="h3" title="Project" actions={!noProject && <Button variant="quiet" size="sm" onClick={() => setBrowse(true)}><Icon name="plus" size={14} />Add project</Button>} />
                  <div class="card pick" role="radiogroup" aria-label="Project">
                    {!projects && !perr && <p class="hint">Reading projects…</p>}
                    {noProject && <p class="hint">None yet.</p>}
                    {pl.map((p) => (
                      <div class={"row1" + (dir === p.dir ? " on" : "")} role="radio" aria-checked={dir === p.dir} tabIndex={0}
                        onClick={() => setDir(p.dir)} onKeyDown={(e) => (e.key === " " || e.key === "Enter") && (e.preventDefault(), setDir(p.dir))}>
                        <span class="radio" aria-hidden="true" />
                        <b>{p.name}</b>
                        <span class="mono t3 path">{p.dir}</span>
                        <span class="sp" />
                        {projects?.default === p.dir ? <span class="t3 small">default</span> : (
                          <Button variant="quiet" size="sm" onClick={(e) => (e.stopPropagation(), makeDefault(p.dir))}>Set default</Button>
                        )}
                      </div>
                    ))}
                  </div>
                </div>

                <div>
                  <SectionHeader as="h3" title="Agent" actions={missing > 0 && <a class="t3 small" href="#/agents">{missing} not set up</a>} />
                  <div class="card agents">
                    {!setup && <Skeleton shape="list" label="Reading the agents" page={false} />}
                    {setup && !ready.length && <p class="hint">No agent is set up. <a href="#/agents">See how to add one</a>.</p>}
                    {!!ready.length && (
                      <RadioGroup name="agent" labels={{ group: "Agent" }} value={pick} onValueChange={(v) => { const r = ready.find((x) => x.name === v); if (r) choose(r); }}
                        options={ready.map((r) => ({ value: r.name, label: agentName(r.name), description: r.kind === "api" ? "API" : "CLI" }))} />
                    )}
                  </div>
                </div>

                {cur && (
                  <div class="opts">
                    <div class="opt">
                      <SectionHeader as="h3" title="Model" />
                      {opts && <Suspense fallback={null}><ModelSelect agent={cur} value={model} onChange={setModel} label="Model" /></Suspense>}
                    </div>
                    <div class="opt eff">
                      <SectionHeader as="h3" title="Effort" />
                      {effs.length ? (
                        <SegmentedControl ariaLabel="Effort" value={effort} onValueChange={setEffort} options={effs.map((e) => ({ value: e, label: e || "default" }))} />
                      ) : <span class="t3 small seg-none">{agentName(cur.name)} keeps its own</span>}
                    </div>
                  </div>
                )}
              </div>
            </Collapsible>
            <Spend />
          </div>

          {/* Until the replay lands, Recent keeps its room, so what is below it does not drop. */}
          {!synced && <div class="ns-recent-wait" aria-hidden="true" />}
          {!!near.length && (
            <div>
              <ConversationList className="card" label="Recent" onSelect={(id) => go({ name: "session", id })}
                items={near.map((x) => ({
                  id: x.id,
                  title: x.title,
                  timestamp: <St s={x.status} />,
                  preview: [x.dir !== dir && x.dir.split(/[\\/]/).pop(), agentName(x.agent), "active " + ago(x.active || x.created)].filter(Boolean).join(" · "),
                }))} />
            </div>
          )}

          <Suspense fallback={null}><ServersHome /></Suspense>

          {!!starters.length && (
            <div>
              <SectionHeader as="h3" title="Start from a skill" />
              <div class="card starts">
                {starters.map((k) => (
                  <button class="row2" onClick={() => setDraft(`/${k} ${STARTERS[k]}`)}>
                    <span>{STARTERS[k]}</span>
                    <span class="sp" />
                    <span class="mono t3">/{k}</span>
                  </button>
                ))}
              </div>
            </div>
          )}
        </section>
      </div>
      {browse && <Suspense fallback={null}><FolderPicker open={browse} host={host} start={dir ? dir.replace(/[\\/][^\\/]+$/, "") || "/" : ""} onPick={add} onClose={() => setBrowse(false)} /></Suspense>}
    </>
  );
}
