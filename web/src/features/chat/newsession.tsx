import { useEffect, useState } from "preact/hooks";
import { Composer } from "./composer";
import { lazy, Suspense } from "preact/compat";
import { Badge } from "@zovaris/sephiro/badge";
import { Button } from "@zovaris/sephiro/button";
import { ConversationList } from "@zovaris/sephiro/conversation-list";
import { Menu } from "@zovaris/sephiro/menu";
import { Notice } from "@zovaris/sephiro/notice";
import { Popover } from "@zovaris/sephiro/popover";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import "@zovaris/sephiro/css/badge.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/conversation-list.css";
import "@zovaris/sephiro/css/menu.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/popover.css";
import "@zovaris/sephiro/css/section-header.css";
import { startSession, useLive } from "../../lib/live";
import { effortOptions } from "../../lib/parity";
import { addProject, loadProjects, startDir, type ProjectList } from "../../lib/projects";
import { go } from "../../lib/router";
import { recent } from "../../lib/recent";
import { St } from "../../components/ui";
import { choice, isDefault, type Ready, type Setup } from "../../lib/setup";
import { Spend } from "../../components/spend";
import { G } from "../../components/glyphs";
import { agentName, ago, type Sess } from "../../lib/store";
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

// NewSession starts from intent: the composer first, then one row of quiet pickers (project,
// agent, model, effort, from the last choice and the set default) that open menus, then Recent
// and the skill starters as flat lists.
const Splash = lazy(() => import("../../components/splash"));

export function NewSession({ setup, recent: recentList, host, shimmer, onAction }: { setup: Setup | null; recent: Sess[]; host: string; shimmer?: number; onAction: (a: string) => void }) {
  const [projects, setProjects] = useState<ProjectList | null>(null);
  const [perr, setPerr] = useState("");
  const [dir, setDir] = useState("");
  const [browse, setBrowse] = useState(false);
  const [pick, setPick] = useState("");
  const [model, setModel] = useState("");
  const [effort, setEffort] = useState("");
  const [draft, setDraft] = useState<string | undefined>();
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
  return (
    <>
      <div class="scroll">
        <section class="hello ns" aria-label="New session">
          <header>
          {synced && !recentList.length && <Suspense fallback={null}><Splash /></Suspense>}
            <h2>New session</h2>
            <Badge size="md" className="host">{host}</Badge>
          </header>

          {perr && <Notice variant="danger">{perr}</Notice>}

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

          <div class="ns-opts" role="group" aria-label="What this session starts with">
            {noProject ? (
              <>
                <span class="ns-hint"><G n="folder" />No project on {host} yet</span>
                <Button variant="primary" size="sm" onClick={() => setBrowse(true)}>Add project</Button>
              </>
            ) : (
              <Menu label="Project" asChild trigger={<Button variant="quiet" size="sm" className="ns-pick" disabled={!projects}>{proj || "Project"}<G n="down" /></Button>}
                items={[...pl.map((p) => ({ value: p.dir, label: p.name + (projects?.default === p.dir ? " · default" : ""), icon: p.dir === dir ? <G n="check" /> : undefined })), { separator: true }, ...(dir && projects?.default !== dir ? [{ value: "*default", label: "Make " + proj + " the default" }] : []), { value: "*add", label: "Add project…" }]}
                onSelect={(v) => (v === "*add" ? setBrowse(true) : v === "*default" ? makeDefault(dir) : setDir(v))} />
            )}
            <Menu label="Agent" asChild trigger={<Button variant="quiet" size="sm" className="ns-pick" disabled={!ready.length}>{cur ? agentName(cur.name) : setup ? "No agent set up" : "Agent"}<G n="down" /></Button>}
              items={[...ready.map((r) => ({ value: r.name, label: agentName(r.name) + (r.kind === "api" ? " · API" : ""), icon: r.name === pick ? <G n="check" /> : undefined })), ...(missing > 0 ? [{ separator: true }, { value: "*agents", label: missing + " not set up…" }] : [])]}
              onSelect={(v) => { if (v === "*agents") return go({ name: "setup" }); const r = ready.find((x) => x.name === v); if (r) choose(r); }} />
            {cur && (
              <Popover ariaLabel="Model" className="ns-model" asChild trigger={<Button variant="quiet" size="sm" className="ns-pick">{model || "Default model"}<G n="down" /></Button>}>
                <Suspense fallback={null}><ModelSelect agent={cur} value={model} onChange={setModel} label="Model" /></Suspense>
              </Popover>
            )}
            {cur && (effs.length ? (
              <Menu label="Effort" asChild trigger={<Button variant="quiet" size="sm" className="ns-pick">{(effort || "default") + " effort"}<G n="down" /></Button>}
                items={effs.map((e) => ({ value: e || "*", label: e || "default", icon: e === effort ? <G n="check" /> : undefined }))} onSelect={(v) => setEffort(v === "*" ? "" : v)} />
            ) : <span class="ns-hint" title={agentName(cur.name) + " keeps its own effort"}>own effort</span>)}
            <span class="sp" />
            <Spend />
          </div>

          {/* Until the replay lands, Recent keeps its room, so what is below it does not drop. */}
          {!synced && <div class="ns-recent-wait" aria-hidden="true" />}
          {!!near.length && (
            <div>
              <ConversationList className="flat" label="Recent" onSelect={(id) => go({ name: "session", id })}
                items={near.map((x) => ({
                  id: x.id,
                  title: x.title,
                  timestamp: <St s={x.status} />,
                  preview: [x.dir !== dir && x.dir.split(/[\\/]/).pop(), agentName(x.agent), "active " + ago(x.active || x.created)].filter(Boolean).join(" · "),
                }))} />
            </div>
          )}

          {!!starters.length && (
            <div>
              <SectionHeader as="h3" title="Start from a skill" />
              <div class="starts">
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
