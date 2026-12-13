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
import { G } from "../../components/glyphs";
import { split, St } from "../../components/ui";
import { HOME_ROWS, needsYou, recentSessions } from "../../lib/home";
import { agentName, type Sess } from "../../lib/store";
import "./newsession.css";
import { isDesktop } from "../../lib/homeart";

// The Home background, on idle after first paint: the desktop app's painting (homebg, which draws
// the generated field itself when ui.home_art is off) or, in a browser, the generated field alone
// (homefield), so a browser never fetches the painting code.
function useHomeBg() {
  const [C, setC] = useState<typeof import("./homebg").HomeBg | null>(null);
  useEffect(() => {
    const go = () =>
      void (
        isDesktop(window) ? import("./homebg").then((m) => m.HomeBg) : import("./homefield").then((m) => m.HomeField)
      ).then((c) => setC(() => c));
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

const modelOf = (r: Ready, s: Setup) =>
  !s.chosen || !isDefault(r, s.default)
    ? ""
    : r.kind === "api"
      ? s.default.agent.split("/").slice(1).join("/")
      : (s.default.model ?? "");

// NewSession starts from intent: one question, the composer as the hero with a row of quiet pickers
// (project, agent, model, effort) under it, then what needs you, the recent sessions and a few
// skill starters as rows of the same panel.
const Splash = lazy(() => import("../../components/splash"));

export function NewSession({
  setup,
  recent: recentList,
  host,
  shimmer,
  onAction,
}: {
  setup: Setup | null;
  recent: Sess[];
  host: string;
  shimmer?: number;
  onAction: (a: string) => void;
}) {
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
    const vt = transition(
      () => go({ name: "session", id: s.id }),
      undefined,
      () => document.querySelector(".pane .composer"),
    );
    // The side panel waits for the composer to land, then slides in (app.css).
    void (vt?.finished ?? Promise.resolve()).finally(() => delete root.dataset.vt);
    return "";
  };

  // The welcome mark shows only once the replay says there are no sessions, never before data lands,
  // and never in the desktop app, where the painting is the welcome.
  const live = useLive();
  const synced = !!live.synced;
  const Bg = useHomeBg();
  const skills = setup?.skills ?? [];
  const starters = skills.filter((k) => STARTERS[k]);
  const ag = cur ? agentName(cur.name) : "an agent";
  const pl = projects?.projects ?? [];
  const proj = pl.find((p) => p.dir === dir)?.name ?? "";
  const noProject = !!projects && !pl.length;
  // One panel in the middle of the view, the only thing on the background drawn behind it: the
  // composer asks the question itself and lies flat in the panel with its quiet pickers (project
  // first) in its own row; under it, what waits on you, the sessions last touched and the skill
  // starters, a few rows each.
  const picks = (
    <>
      {noProject ? (
        <Button variant="primary" size="sm" onClick={() => setBrowse(true)}>
          <G n="folder" />
          Add project
        </Button>
      ) : (
        <Menu
          label="Project"
          asChild
          trigger={
            <Button
              variant="quiet"
              size="sm"
              className="ns-pick"
              title="Project: where the session works"
              disabled={!projects}
            >
              <G n="folder" />
              {proj || "Pick a project"}
              <G n="down" />
            </Button>
          }
          items={[
            ...pl.map((p) => ({
              value: p.dir,
              label: p.name + (projects?.default === p.dir ? " · default" : ""),
              icon: p.dir === dir ? <G n="check" /> : undefined,
            })),
            { separator: true },
            ...(dir && projects?.default !== dir
              ? [{ value: "*default", label: "Make " + proj + " the default" }]
              : []),
            { value: "*add", label: "Add project…" },
          ]}
          onSelect={(v) => (v === "*add" ? setBrowse(true) : v === "*default" ? makeDefault(dir) : pickDir(v))}
        />
      )}
      <Menu
        label="Agent"
        asChild
        trigger={
          <Button variant="quiet" size="sm" className="ns-pick" disabled={!ready.length}>
            {cur ? agentName(cur.name) : setup ? "No agent set up" : "Agent"}
            <G n="down" />
          </Button>
        }
        items={[
          ...ready.map((r) => ({
            value: r.name,
            label: agentName(r.name) + (r.kind === "api" ? " · API" : ""),
            icon: r.name === pick ? <G n="check" /> : undefined,
          })),
          ...(missing > 0 ? [{ separator: true }, { value: "*agents", label: missing + " not set up…" }] : []),
        ]}
        onSelect={(v) => {
          if (v === "*agents") return go({ name: "setup" });
          const r = ready.find((x) => x.name === v);
          if (r) choose(r);
        }}
      />
      {cur && (
        <Popover
          ariaLabel="Model and effort"
          className="ns-model"
          asChild
          open={mopen}
          onOpenChange={setMopen}
          trigger={
            <Button variant="quiet" size="sm" className="ns-pick">
              {model || "Default model"}
              {effs.length ? <span class="dim">{effort || "default"}</span> : null}
              <G n="down" />
            </Button>
          }
        >
          <Suspense fallback={null}>
            <ModelMenu
              agent={cur.name}
              kind={cur.kind}
              model={model}
              efforts={effs}
              effort={effort}
              onModel={(m) => (setModel(m), setMopen(false))}
              onEffort={setEffort}
            />
          </Suspense>
        </Popover>
      )}
    </>
  );
  const needs = needsYou(live.store.decisions, live.store.sessions);
  const waiting = live.store.decisions.filter((d) => d.answer == null).length;
  const recent = recentSessions(recentList);
  return (
    <>
      <div class="scroll ns-home">
        <section class="hello ns" aria-label="New session">
          {synced && !recentList.length && !isDesktop(window) && (
            <Suspense fallback={null}>
              <Splash />
            </Suspense>
          )}
          <h2 class="sr">What should {ag} work on?</h2>

          {perr && <Notice variant="danger">{perr}</Notice>}

          <div class="ns-panel">
            <div class="ns-compose">
              <Composer
                placeholder={
                  noProject
                    ? `Add a project, then ask ${ag} to…`
                    : proj
                      ? `Ask ${ag} to work on ${proj}…`
                      : `What should ${ag} work on?`
                }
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
            {!!needs.length && (
              <section class="ns-sect" aria-labelledby="ns-needs">
                <h3 class="ns-h">
                  <span id="ns-needs">Needs you</span>
                  <span class="n">{waiting}</span>
                  <span class="sp" />
                  <a href="#/decisions">All decisions</a>
                </h3>
                {needs.map((d) => {
                  const q = split(d.question);
                  return (
                    <a class="ns-r" href={d.href} key={d.id}>
                      <St s="needs_you" />
                      <span class="t">
                        {q.title}
                        {q.code && <code>{q.code}</code>}
                      </span>
                      {d.where && <span class="c w">{d.where}</span>}
                      <span class="c">{d.age}</span>
                    </a>
                  );
                })}
              </section>
            )}
            {!!recent.length && (
              <section class="ns-sect" aria-labelledby="ns-recent">
                <h3 class="ns-h">
                  <span id="ns-recent">Recent</span>
                  <span class="sp" />
                  <a href="#/sessions">All sessions</a>
                </h3>
                {recent.map((r) => (
                  <a class="ns-r" href={r.href} key={r.id}>
                    <St s={r.status} />
                    <span class="t">{r.title}</span>
                    <span class="c w">{r.project}</span>
                    <span class="c">{r.age}</span>
                  </a>
                ))}
              </section>
            )}
            {!!starters.length && (
              <section class="ns-sect" aria-labelledby="ns-skills">
                <h3 class="ns-h" id="ns-skills">
                  Start from a skill
                </h3>
                {starters.slice(0, HOME_ROWS).map((k) => (
                  <button class="ns-r" title={`/${k} ${STARTERS[k]}`} onClick={() => setDraft(`/${k} ${STARTERS[k]}`)}>
                    <span class="t">{STARTERS[k]}</span>
                    <span class="c k">/{k}</span>
                  </button>
                ))}
              </section>
            )}
          </div>
        </section>
        {Bg && <Bg />}
      </div>
      {browse && (
        <Suspense fallback={null}>
          <FolderPicker
            open={browse}
            host={host}
            start={dir ? dir.replace(/[\\/][^\\/]+$/, "") || "/" : ""}
            onPick={add}
            onClose={() => setBrowse(false)}
          />
        </Suspense>
      )}
    </>
  );
}
