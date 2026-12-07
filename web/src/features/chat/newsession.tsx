import { useEffect, useState } from "preact/hooks";
import { Composer } from "./composer";
import { lazy, Suspense } from "preact/compat";
import { Button } from "@zovaris/sephiro/button";
import { Menu } from "@zovaris/sephiro/menu";
import { Notice } from "@zovaris/sephiro/notice";
import { Popover } from "@zovaris/sephiro/popover";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/menu.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/popover.css";
import { startSession, useLive } from "../../lib/live";
import { effortOptions } from "../../lib/parity";
import { addProject, loadProjects, startDir, type ProjectList } from "../../lib/projects";
import { go, transition } from "../../lib/router";
import { pref, setPref } from "../../lib/prefs";
import { choice, isDefault, type Ready, type Setup } from "../../lib/setup";
import { Spend } from "../../components/spend";
import { G } from "../../components/glyphs";
import { agentName, type Sess } from "../../lib/store";
import "./newsession.css";
import { isDesktop } from "../../lib/homeart";

// The Home background, on idle after first paint: the desktop app's painting (homebg, which draws
// the generated field itself when ui.home_art is off) or, in a browser, the generated field alone
// (homefield), so a browser never fetches the painting code.
function useHomeBg() {
  const [C, setC] = useState<typeof import("./homebg").HomeBg | null>(null);
  useEffect(() => {
    const go = () => void (isDesktop(window) ? import("./homebg").then((m) => m.HomeBg) : import("./homefield").then((m) => m.HomeField)).then((c) => setC(() => c));
    if ("requestIdleCallback" in window) requestIdleCallback(go, { timeout: 1200 });
    else setTimeout(go, 200);
  }, []);
  return C;
}

const STARTERS: Record<string, string> = {
  smelt: "Fix the failing CI on this branch",
  scout: "Explain how this repo is laid out",
  tend: "Get my open PRs green",
  ledger: "Record the last decision as an ADR",
  warden: "Run the tasks in tasks/ in parallel",
};
const FolderPicker = lazy(() => import("../../components/folderpicker"));
const ModelMenu = lazy(() => import("./modelmenu").then((m) => ({ default: m.ModelMenu })));


const modelOf = (r: Ready, s: Setup) => (!s.chosen || !isDefault(r, s.default) ? "" : r.kind === "api" ? s.default.agent.split("/").slice(1).join("/") : s.default.model ?? "");

// NewSession starts from intent: one question, the composer as the hero with a row of quiet pickers
// (project, agent, model, effort) under it, then a few skill starters as small chips. Recent
// sessions live in the sidebar, so the start screen does not list them twice.
const Splash = lazy(() => import("../../components/splash"));

export function NewSession({ setup, recent: recentList, host, shimmer, onAction }: { setup: Setup | null; recent: Sess[]; host: string; shimmer?: number; onAction: (a: string) => void }) {
  const [projects, setProjects] = useState<ProjectList | null>(null);
  const [perr, setPerr] = useState("");
  const [dir, setDir] = useState("");
  const [browse, setBrowse] = useState(false);
  const [pick, setPick] = useState("");
  const [model, setModel] = useState("");
  const [effort, setEffort] = useState("");
  const [mopen, setMopen] = useState(false);
  const [draft, setDraft] = useState<string | undefined>();
  const ready = setup?.agents.filter((a) => a.ready) ?? [];
  const missing = (setup?.agents.length ?? 0) - ready.length;
  const cur = setup?.agents.find((a) => a.name === pick);
  const effs = cur ? effortOptions(cur.name) : [];

  // The project in use is the page's current project: the sidebar shows the same one.
  const pickDir = (d: string) => (setDir(d), d && setPref("dir", d));
  useEffect(() => {
    loadProjects()
      .then((l) => {
        setProjects(l);
        pickDir(startDir(l, pref("dir", "")));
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
    pickDir(l.projects.find((p) => p.dir === d)?.dir ?? l.projects[l.projects.length - 1]?.dir ?? d);
    return "";
  };
  const makeDefault = async (d: string) => setProjects(await addProject(d, true));

  const send = async (text: string) => {
    if (!dir) return "Add a project first.";
    if (!cur) return "Pick an agent first.";
    const c = choice(cur, model);
    if (!c) return "An API agent needs a model.";
    const s = await startSession({ ...c, effort, dir, message: text });
    // The composer travels to its place at the foot of the session while the painting leaves upward
    // (newsession.css); the transition waits for the session's own composer to be on the page.
    const root = document.documentElement;
    root.dataset.vt = "send";
    const vt = transition(() => go({ name: "session", id: s.id }), undefined, () => document.querySelector(".pane .composer"));
    // The side panel waits for the composer to land, then slides in (app.css).
    void (vt?.finished ?? Promise.resolve()).finally(() => delete root.dataset.vt);
    return "";
  };

  // The welcome mark shows only once the replay says there are no sessions, never before data lands,
  // and never in the desktop app, where the painting is the welcome.
  const synced = !!useLive().synced;
  const Bg = useHomeBg();
  const skills = setup?.skills ?? [];
  const starters = skills.filter((k) => STARTERS[k]);
  const ag = cur ? agentName(cur.name) : "an agent";
  const pl = projects?.projects ?? [];
  const proj = pl.find((p) => p.dir === dir)?.name ?? "";
  const noProject = !!projects && !pl.length;
  // One panel in the middle of the view, the only thing on the background drawn
  // behind it: the composer asks the question itself and lies flat in the panel, the pickers ride
  // in its own row (project first, the only bordered one), the starters are the panel's last rows.
  const picks = (
    <>
      {noProject ? <Button variant="primary" size="sm" onClick={() => setBrowse(true)}><G n="folder" />Add project</Button> : (
        <Menu label="Project" asChild trigger={<Button variant="secondary" size="sm" className="ns-pick ns-proj" title="Project: where the session works" disabled={!projects}><G n="folder" />{proj || "Pick a project"}<G n="down" /></Button>}
          items={[...pl.map((p) => ({ value: p.dir, label: p.name + (projects?.default === p.dir ? " · default" : ""), icon: p.dir === dir ? <G n="check" /> : undefined })), { separator: true }, ...(dir && projects?.default !== dir ? [{ value: "*default", label: "Make " + proj + " the default" }] : []), { value: "*add", label: "Add project…" }]}
          onSelect={(v) => (v === "*add" ? setBrowse(true) : v === "*default" ? makeDefault(dir) : pickDir(v))} />
      )}
      <Menu label="Agent" asChild trigger={<Button variant="quiet" size="sm" className="ns-pick" disabled={!ready.length}>{cur ? agentName(cur.name) : setup ? "No agent set up" : "Agent"}<G n="down" /></Button>}
        items={[...ready.map((r) => ({ value: r.name, label: agentName(r.name) + (r.kind === "api" ? " · API" : ""), icon: r.name === pick ? <G n="check" /> : undefined })), ...(missing > 0 ? [{ separator: true }, { value: "*agents", label: missing + " not set up…" }] : [])]}
        onSelect={(v) => { if (v === "*agents") return go({ name: "setup" }); const r = ready.find((x) => x.name === v); if (r) choose(r); }} />
      {cur && (
        <Popover ariaLabel="Model and effort" className="ns-model" asChild open={mopen} onOpenChange={setMopen}
          trigger={<Button variant="quiet" size="sm" className="ns-pick">{model || "Default model"}{effs.length ? <span class="t3">{effort || "default"}</span> : null}<G n="down" /></Button>}>
          <Suspense fallback={null}><ModelMenu agent={cur.name} kind={cur.kind} model={model} efforts={effs} effort={effort} onModel={(m) => (setModel(m), setMopen(false))} onEffort={setEffort} /></Suspense>
        </Popover>
      )}
    </>
  );
  return (
    <>
      <div class="scroll ns-home">
        {Bg && <Bg />}
        <section class="hello ns" aria-label="New session">
          {synced && !recentList.length && !isDesktop(window) && <Suspense fallback={null}><Splash /></Suspense>}
          <h2 class="sr">What should {ag} work on?</h2>

          {perr && <Notice variant="danger">{perr}</Notice>}

          <div class="ns-panel">
            <div class="ns-compose">
              <Composer
                placeholder={noProject ? `Add a project, then ask ${ag} to…` : `What should ${ag} work on?`}
                skills={skills}
                paths={setup?.paths}
                descs={setup?.descs}
                agent={cur?.name ?? ""}
                shimmer={shimmer}
                draft={draft}
                canSend={!!cur && !!dir}
                pills={picks}
                onSend={send}
                onAction={onAction}
              />
            </div>
            <div class="ns-starts" role="group" aria-label="Start from a skill">
              <div class="ns-cap">{!!starters.length && "Start from a skill"}<span class="sp" /><span class="ns-host" title="Sessions run on this host">{host}</span><Spend /></div>
              {starters.slice(0, 3).map((k) => (
                <button class="ns-chip" title={`/${k} ${STARTERS[k]}`} onClick={() => setDraft(`/${k} ${STARTERS[k]}`)}>{STARTERS[k]}<span class="t3">/{k}</span></button>
              ))}
            </div>
          </div>
        </section>
      </div>
      {browse && <Suspense fallback={null}><FolderPicker open={browse} host={host} start={dir ? dir.replace(/[\\/][^\\/]+$/, "") || "/" : ""} onPick={add} onClose={() => setBrowse(false)} /></Suspense>}
    </>
  );
}
