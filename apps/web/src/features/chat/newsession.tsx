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
import { decide, sendMessage, startSession, useLive } from "../../lib/live";
import { effortOptions } from "../../lib/parity";
import { botChat, useBotsNow } from "../../lib/bots";
import { fails } from "../../lib/notify";
import { go, transition } from "../../lib/router";
import { pref, setPref } from "../../lib/prefs";
import { choice, isDefault, type Ready, type Setup } from "../../lib/setup";
import { G } from "../../components/glyphs";
import { useProject } from "./projectpick";
import { SendTo } from "./sendto";
import { label, St } from "../../components/ui";
import { HOME_ROWS, needsYou, recentSessions } from "../../lib/home";
import BotFace from "../../components/botface";
import AgentMark from "../../components/marks";
import { agentName, type Sess } from "../../lib/store";
import "./newsession.css";
import { isDesktop } from "../../lib/homeart";

// The desktop app's Home background, on idle after first paint: its painting, or a generated field when
// ui.home_art is off (homebg). A browser has none.
function useHomeBg() {
  const [C, setC] = useState<typeof import("./homebg").HomeBg | null>(null);
  useEffect(() => {
    if (!isDesktop(window)) return;
    const go = () => void import("./homebg").then((m) => setC(() => m.HomeBg));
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
const ModelMenu = lazy(() => import("./modelmenu").then((m) => ({ default: m.ModelMenu })));

const modelOf = (r: Ready, s: Setup) =>
  !s.chosen || !isDefault(r, s.default)
    ? ""
    : r.kind === "api"
      ? s.default.agent.split("/").slice(1).join("/")
      : (s.default.model ?? "");

// Who does a row's work: the bot's face, else the agent's mark.
const Who = ({ bot, agent }: { bot?: string; agent?: string }) => (
  <span class="who20">{bot ? <BotFace name={bot} size={20} /> : agent ? <AgentMark agent={agent} /> : null}</span>
);

// NewSession is Home: one composer that writes to a coding session or to a bot, then what waits on you,
// answered right there, and what was last worked on. The first visit gets a few skills to start from.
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
  const project = useProject(host);
  const { dir } = project;
  const bots = useBotsNow();
  const [goal, setGoal] = useState(() => pref("home.to", ""));
  const bot = bots.find((b) => b.name === goal && b.state !== "off");
  const to = bot?.name ?? "";
  const chat = botChat(bot);
  const [pick, setPick] = useState("");
  const [model, setModel] = useState("");
  const [effort, setEffort] = useState("");
  const [mopen, setMopen] = useState(false);
  const [draft, setDraft] = useState<string | undefined>();
  const ready = setup?.agents.filter((a) => a.ready) ?? [];
  const missing = (setup?.agents.length ?? 0) - ready.length;
  const cur = setup?.agents.find((a) => a.name === pick);
  const effs = cur ? effortOptions(cur.name) : [];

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

  const send = async (text: string) => {
    let id = chat?.id ?? "";
    if (chat) await sendMessage(id, text);
    else {
      if (!dir) return "Add a project first.";
      const c = cur && choice(cur, model);
      if (!to && !cur) return "Pick an agent first.";
      if (!to && !c) return "An API agent needs a model.";
      id = (await startSession(to ? { bot: to, dir, message: text } : { ...c!, effort, dir, message: text })).id;
    }
    // The composer travels to its place at the foot of the session while the painting leaves upward
    // (newsession.css); the transition waits for the session's own composer to be on the page.
    const root = document.documentElement;
    root.dataset.vt = "send";
    const vt = transition(
      () => go({ name: "session", id }),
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
  const picks = to ? (
    chat ? (
      <span class="ns-in" title={"This conversation works in " + chat.dir}>
        <G n="folder" />
        {chat.dir.split(/[\\/]/).filter(Boolean).pop()}
      </span>
    ) : (
      project.pick
    )
  ) : (
    <>
      {project.pick}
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
  const ask = to
    ? chat
      ? `Message ${to}`
      : `Ask ${to} something…`
    : project.none
      ? `Add a project, then ask ${ag} to…`
      : project.name
        ? `Ask ${ag} to work on ${project.name}…`
        : `What should ${ag} work on?`;
  return (
    <>
      <div class="scroll ns-home">
        <section class="hello ns" aria-label="New session">
          {synced && !recentList.length && !isDesktop(window) && (
            <Suspense fallback={null}>
              <Splash />
            </Suspense>
          )}
          <h2 class="sr">What should {to || ag} work on?</h2>
          {project.error && <Notice variant="danger">{project.error}</Notice>}
          <div class="ns-panel">
            {!!bots.length && <SendTo bots={bots} to={to} onTo={(n) => (setGoal(n), setPref("home.to", n))} />}
            <div class="ns-compose">
              <Composer
                placeholder={ask}
                skills={skills}
                paths={setup?.paths}
                descs={setup?.descs}
                agent={to ? "" : (cur?.name ?? "")}
                shimmer={shimmer}
                draft={draft}
                canSend={to ? !!(chat || dir) : !!cur && !!dir}
                pills={picks}
                onSend={send}
                onAction={onAction}
              />
            </div>
          </div>
          {(!!needs.length || !!recent.length || !!starters.length) && (
            <div class="ns-lists">
              {!!needs.length && (
                <section aria-labelledby="ns-needs">
                  <h3 class="ns-h">
                    <span id="ns-needs">Waiting on you</span>
                    <span class="n">{waiting}</span>
                    <span class="sp" />
                    <a href="#/decisions">All decisions</a>
                  </h3>
                  {needs.map((d) => (
                    <div class="ns-need" key={d.id}>
                      <Who bot={d.bot} agent={d.agent} />
                      <a class="q" href={d.href} title={d.question}>
                        <strong>{d.title}</strong>
                        <span>{d.more}</span>
                      </a>
                      <span class="btns">
                        {d.options.length ? (
                          d.options.map((o, i) => (
                            <Button
                              size="sm"
                              variant={i ? "secondary" : "primary"}
                              onClick={() =>
                                decide(d.id, o)
                                  .then((e) => e && Promise.reject(new Error(e)))
                                  .catch(fails("Not answered"))
                              }
                            >
                              {label(o)}
                            </Button>
                          ))
                        ) : (
                          <Button size="sm" onClick={() => void (location.hash = d.href)}>
                            Answer
                          </Button>
                        )}
                      </span>
                    </div>
                  ))}
                </section>
              )}
              {!!recent.length && (
                <section aria-labelledby="ns-recent">
                  <h3 class="ns-h">
                    <span id="ns-recent">Recent</span>
                    <span class="sp" />
                    <a href="#/sessions">All sessions</a>
                  </h3>
                  {recent.map((r) => (
                    <a class="ns-r" href={r.href} key={r.id}>
                      <Who bot={r.bot} agent={r.agent} />
                      <span class="t">{r.title}</span>
                      {r.status !== "done" && <St s={r.status} />}
                      <span class="c w">{r.project}</span>
                      <span class="c age">{r.age}</span>
                    </a>
                  ))}
                </section>
              )}
              {!recent.length && !!starters.length && (
                <section aria-labelledby="ns-skills">
                  <h3 class="ns-h" id="ns-skills">
                    Start from a skill
                  </h3>
                  {starters.slice(0, HOME_ROWS).map((k) => (
                    <button
                      class="ns-r"
                      title={`/${k} ${STARTERS[k]}`}
                      onClick={() => (setGoal(""), setDraft(`/${k} ${STARTERS[k]}`))}
                    >
                      <span class="t">{STARTERS[k]}</span>
                      <span class="c k">/{k}</span>
                    </button>
                  ))}
                </section>
              )}
            </div>
          )}
        </section>
        {Bg && <Bg />}
      </div>
      {project.sheet}
    </>
  );
}
