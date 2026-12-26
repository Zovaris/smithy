// The home: the face you write to, the composer, then what waits on you and what is recent. On a first
// day, the steps to start (docs/design/web.md, Pages).
import type { ComponentChildren } from "preact";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { DecisionRow } from "../../kit/decision";
import { play } from "../../kit/face";
import { Btn, Face, Harness, I, type Icon, Pop, Row, Who } from "../../kit/kit";
import { arrive, still } from "../../kit/move";
import { botChat, useBots, useBotsNow } from "../../lib/bots";
import { APP } from "../../lib/channels";
import { HOME_ROWS, lastSaid, recentSessions } from "../../lib/home";
import { useTo } from "../../lib/homebg";
import { arrived, loadSetup, sendMessage, startSession, useLive } from "../../lib/live";
import { effortOptions } from "../../lib/parity";
import { pref, setPref } from "../../lib/prefs";
import { go } from "../../lib/router";
import { choice, isDefault, type Ready, type Setup } from "../../lib/setup";
import { ageShort } from "../../lib/sesslist";
import { ago, agentName, open, place, type Sess, STATUS_WORD } from "../../lib/store";
import { look } from "../../shell/list";
import { Composer } from "./composer";
import { firstTime, opening } from "./opening";
import { useProject } from "./projectpick";
import "./newsession.css";

const ModelMenu = lazy(() => import("./modelmenu").then((m) => ({ default: m.ModelMenu })));

const STARTERS: Record<string, string> = {
  smelt: "Fix the failing checks on this branch",
  scout: "Explain how this project is laid out",
  tend: "Get my open pull requests green",
  ledger: "Record the last decision",
  warden: "Run the tasks in tasks/ in parallel",
};

const modelOf = (r: Ready, s: Setup) =>
  !s.chosen || !isDefault(r, s.default)
    ? ""
    : r.kind === "api"
      ? s.default.agent.split("/").slice(1).join("/")
      : (s.default.model ?? "");

const Welcome = lazy(() => import("../you/welcome"));

/** NewSession is the home, after the first questions when nobody asked them yet. The very first time on a
 * device it waits for that answer (a moment at most), so that the home does not show and go. */
export function NewSession(p: Omit<Parameters<typeof Home>[0], "hello">) {
  const [met] = useState(() => pref("met", "") === "1");
  const [done, setDone] = useState(false);
  const [hello, setHello] = useState("");
  const [late, setLate] = useState(false);
  const { setup } = p;
  const asks = !!setup?.welcome && !done;
  useEffect(() => {
    if (setup) setPref("met", setup.welcome ? "" : "1");
  }, [setup]);
  useEffect(() => {
    const t = setTimeout(() => setLate(true), 1500);
    return () => clearTimeout(t);
  }, []);
  if (asks)
    return (
      <Suspense fallback={null}>
        <Welcome done={(name) => (setHello(name), setDone(true), void loadSetup())} />
      </Suspense>
    );
  return setup || met || late ? <Home {...p} hello={hello} /> : null;
}

function Home({
  setup,
  recent: all,
  host,
  shimmer,
  onAction,
  hello,
}: {
  setup: Setup | null;
  recent: Sess[];
  host: string;
  shimmer?: number;
  onAction: (a: string) => void;
  hello: string; // the name of somebody who just said it: greeted this once
}) {
  const live = useLive();
  const project = useProject(host);
  const { dir } = project;
  const { list, error } = useBots();
  const known = !!list || !!error;
  const bots = useBotsNow().filter((b) => b.state !== "off");
  const want = useTo();
  const bot =
    want === "code" ? undefined : (bots.find((b) => b.name === want) ?? bots.find((b) => b.name === "smithy"));
  const to = known ? (bot?.name ?? "code") : want;
  const chat = botChat(bot);
  // A bot that is gone is not who you write to any more: the background follows the same choice.
  useEffect(() => void (list && to !== want && setPref("to", to)), [list, to, want]);

  const [pick, setPick] = useState("");
  const [model, setModel] = useState("");
  const [effort, setEffort] = useState("");
  const [pop, setPop] = useState("");
  const [draft, setDraft] = useState<string | undefined>();
  const ready = setup?.agents.filter((a) => a.ready) ?? [];
  const missing = (setup?.agents.length ?? 0) - ready.length;
  const cur = setup?.agents.find((a) => a.name === pick);
  const efforts = cur ? effortOptions(cur.name) : [];
  const choose = (r: Ready) => {
    if (!setup) return;
    setPick(r.name);
    setModel(modelOf(r, setup));
    setEffort("");
  };
  useEffect(() => {
    if (!setup || pick) return;
    const d = setup.agents.find((a) => a.ready && setup.chosen && isDefault(a, setup.default)) ?? ready[0];
    if (d) choose(d);
  }, [setup]);

  const root = useRef<HTMLDivElement>(null);
  const slot = useRef<HTMLDivElement>(null);
  const first = useRef<boolean | undefined>(undefined);
  const write = () => slot.current?.querySelector("textarea")?.focus();
  useLayoutEffect(() => {
    // What travels to a chat is the composer; it may mark itself.
    const s = slot.current!;
    if (!s.querySelector("[data-fly]")) s.dataset.fly = "comp";
    if (first.current === undefined) first.current = firstTime();
    if (!first.current) arrive(root.current);
  }, []);
  useLayoutEffect(() => {
    if (!known || !first.current) return;
    first.current = false;
    opening(root.current!);
  }, [known]);

  const send = async (text: string) => {
    let id = chat?.id ?? "";
    if (chat) await sendMessage(id, text);
    else {
      if (!dir) return "Add a project first.";
      if (!bot && !cur) return "Set up an agent first.";
      const c = cur && choice(cur, model);
      if (!bot && !c) return "Pick a model first: an agent by key needs one.";
      id = (await startSession(bot ? { bot: bot.name, dir, message: text } : { ...c!, effort, dir, message: text })).id;
    }
    // The composer travels to the chat, so the chat has to be there when it leaves.
    await Promise.all([arrived(id), import("./talk").catch(() => {})]);
    go({ name: "session", id });
    return "";
  };

  const flip = (p: string) => () => setPop(pop === p ? "" : p);
  const shut = () => setPop("");
  const talkTo = (x: string) => (setPref("to", x), shut(), write());
  const chips = (
    <>
      <span class="an">
        <button
          type="button"
          class="ch"
          aria-label={`Who to write to: ${to === "code" ? "Coding session" : to}`}
          aria-expanded={pop === "to"}
          onClick={flip("to")}
        >
          {to === "code" ? <Harness a={pick} z={20} /> : <Face n={to} z={20} />}
          <span class="cut">{to === "code" ? "Coding session" : to}</span>
          <I n="chev" z={13} />
        </button>
        <Pop open={pop === "to"} close={shut} at="start" w={320} cls="up">
          <Row
            lead={<Harness a={pick} z={30} />}
            t="Coding session"
            d={cur ? "With " + agentName(cur.name) : "No agent is ready yet"}
            on={() => talkTo("code")}
            cls={to === "code" ? "cur" : ""}
          />
          {ready.length > 1 && (
            <div class="ags" role="group" aria-label="Agent">
              {ready.map((r) => {
                const name = agentName(r.name) + (r.kind === "api" ? ", by key" : "");
                return (
                  <button
                    type="button"
                    title={name}
                    aria-label={name}
                    aria-pressed={r.name === pick}
                    onClick={() => (choose(r), setPref("to", "code"))}
                  >
                    <Harness a={r.name} z={30} />
                  </button>
                );
              })}
            </div>
          )}
          {bots.length > 0 && <h3>Bots</h3>}
          {bots.map((b) => (
            <Row
              key={b.name}
              lead={<Face n={b.name} z={30} mood={b.state === "working" ? "busy" : ""} />}
              t={b.name}
              d={b.about}
              on={() => talkTo(b.name)}
              cls={to === b.name ? "cur" : ""}
            />
          ))}
          <div class="foot">
            <a class="btn sm" href="#/newbot">
              <I n="plus" z={15} />
              New bot
            </a>
            {missing > 0 && (
              <a class="btn sm g" href="#/agents">
                Set up {missing} more {missing === 1 ? "agent" : "agents"}
              </a>
            )}
          </div>
        </Pop>
      </span>
      {chat ? (
        <button type="button" class="ch pj" disabled title={"This conversation works in " + chat.dir}>
          <I n="folder" z={15} />
          <span class="cut">{place(chat)}</span>
        </button>
      ) : (
        project.pick
      )}
      {!bot && cur && (
        <span class="an">
          <button
            type="button"
            class="ch"
            aria-label={`Model and effort: ${[model || "Default model", effort].filter(Boolean).join(", ")}`}
            aria-expanded={pop === "model"}
            onClick={flip("model")}
          >
            <span class="cut">{model || "Default model"}</span>
            {effort && <span class="t3">{effort}</span>}
            <I n="chev" z={13} />
          </button>
          <Pop open={pop === "model"} close={shut} at="start" w={330} cls="up">
            <Suspense fallback={null}>
              <ModelMenu
                agent={cur.name}
                kind={cur.kind}
                model={model}
                efforts={efforts}
                effort={effort}
                onModel={(m) => (setModel(m), shut(), write())}
                onEffort={setEffort}
              />
            </Suspense>
          </Pop>
        </span>
      )}
    </>
  );

  const asks = open(live.store).sort((a, b) => b.asked.localeCompare(a.asked));
  const recent = recentSessions(all);
  const skills = setup?.skills ?? [];
  const name = to === "code" ? (cur ? agentName(cur.name) : "the agent") : to;
  return (
    <>
      <div class="scroll" data-scroll="h" ref={root}>
        <div class="col home">
          <Hero to={to} agent={pick} known={known} open={pop === "to"} choose={setPop} />
          <h1 data-in="1">
            {hello ? `Nice to meet you, ${hello}` : to === "code" ? "What are we building?" : `What should ${to} do?`}
          </h1>
          {hello && (
            <p class="met-you">
              It applies from your next message. Change it in <a href="#/setup/you">Settings, under You</a>.
            </p>
          )}
          <div class="slot home-slot" ref={slot}>
            <Composer
              placeholder={
                to !== "code"
                  ? `Write to ${to}`
                  : project.none
                    ? "Add a project, then describe the change"
                    : `Describe the change to ${name}`
              }
              skills={skills}
              paths={setup?.paths}
              descs={setup?.descs}
              agent={bot ? "" : (cur?.name ?? "")}
              shimmer={shimmer}
              draft={draft}
              canSend={bot ? !!(chat || dir) : !!cur && !!dir}
              pills={chips}
              onSend={send}
              onAction={onAction}
            />
            {project.error && (
              <p class="home-err" role="alert">
                Could not read the projects: {project.error}
              </p>
            )}
          </div>
          {live.synced && !all.length && (
            <Start
              agents={ready}
              project={project}
              apps={[...new Set((list?.bots ?? []).flatMap((b) => b.channels.map((c) => APP[c.app] ?? c.app)))]}
              own={(list?.bots ?? []).filter((b) => !b.ours).map((b) => b.name)}
            />
          )}
          {live.synced && !all.length && skills.some((k) => STARTERS[k]) && (
            <section data-in="3">
              <h2 class="h2">Or start from a skill</h2>
              {skills
                .filter((k) => STARTERS[k])
                .slice(0, HOME_ROWS)
                .map((k) => (
                  <Row
                    key={k}
                    lead={<Tile n="spark" />}
                    t={STARTERS[k]}
                    d={"/" + k}
                    on={() => (
                      setPref("to", "code"),
                      setDraft((d) => (d === `/${k} ${STARTERS[k]}` ? d + " " : `/${k} ${STARTERS[k]}`))
                    )}
                  />
                ))}
            </section>
          )}
          {asks.length > 0 && (
            <section data-in="2">
              <h2 class="h2">
                Waiting on you
                <span class="sp" />
                {asks.length > HOME_ROWS && <Go to="decisions">{asks.length - HOME_ROWS} more</Go>}
              </h2>
              {asks.slice(0, HOME_ROWS).map((d) => (
                <DecisionRow key={d.id} d={d} sessions={live.store.sessions} />
              ))}
            </section>
          )}
          {recent.length > 0 && (
            <section data-in="3">
              <h2 class="h2">
                Recent
                <span class="sp" />
                <Go to="sessions">All sessions</Go>
              </h2>
              {recent.map((s) => (
                <Row
                  key={s.id}
                  lead={<Who bot={s.bot} agent={s.agent} z={34} state={look(s)} />}
                  t={s.bot || s.title || "New session"}
                  d={[
                    s.bot ? "" : place(s),
                    s.status === "done" ? "" : s.status === "cancelled" ? "stopped" : STATUS_WORD[s.status],
                    lastSaid(live.store, s) || (s.bot ? s.title : ""),
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                  href={"#/s/" + encodeURIComponent(s.id)}
                  right={
                    <span class="t3" title={ago(s.active || s.updated)}>
                      {ageShort(s.active || s.updated)}
                    </span>
                  }
                />
              ))}
            </section>
          )}
        </div>
      </div>
      {project.sheet}
    </>
  );
}

const Tile = ({ n }: { n: Icon }) => (
  <span class="ic s">
    <I n={n} z={16} />
  </span>
);
const Go = ({ to, children }: { to: "decisions" | "sessions"; children: ComponentChildren }) => (
  <button type="button" onClick={() => go({ name: to })}>
    {children}
  </button>
);

// Hero is who you write to, large. It looks at the pointer, blinks now and then, and opens the choice of
// who to write to.
function Hero({
  to,
  agent,
  known,
  open,
  choose,
}: {
  to: string;
  agent: string;
  known: boolean;
  open: boolean;
  choose: (pop: string) => void;
}) {
  const r = useRef<HTMLButtonElement>(null);
  // A press outside closes the menu before the click lands here.
  const was = useRef(false);
  useEffect(() => {
    const face = () => r.current?.querySelector<SVGElement>(".face");
    let t = 0;
    let raf = 0;
    const live = () => {
      if (!document.hidden) play(face(), Math.random() < 0.28 ? "wink" : "blink");
      t = window.setTimeout(live, 2600 + Math.random() * 3600);
    };
    t = window.setTimeout(live, 2400);
    const look = (e: PointerEvent) => {
      if (e.pointerType !== "mouse" || still()) return;
      cancelAnimationFrame(raf);
      raf = requestAnimationFrame(() => {
        const f = face();
        if (!f) return;
        const b = f.getBoundingClientRect();
        const x = e.clientX - b.left - b.width / 2;
        const y = e.clientY - b.top - b.height / 2;
        const far = Math.hypot(x, y) || 1;
        const k = (Math.min(1, far / 260) * 6) / far;
        f.style.setProperty("--lx", String(x * k));
        f.style.setProperty("--ly", String(y * k));
      });
    };
    addEventListener("pointermove", look);
    return () => (clearTimeout(t), cancelAnimationFrame(raf), removeEventListener("pointermove", look));
  }, []);
  return (
    <button
      type="button"
      class="hero home-hero"
      ref={r}
      aria-label="Choose who to write to"
      aria-expanded={open}
      onPointerDown={() => (was.current = open)}
      onClick={(e) => {
        play(e.currentTarget.querySelector(".face"), "wink");
        choose(was.current ? "" : "to");
        was.current = false;
      }}
    >
      {!known ? null : to === "code" ? (
        <span data-fly="hero" class="f">
          <Harness a={agent} z={88} />
        </span>
      ) : (
        <Face key={to} n={to} z={96} fly="hero" cls="in" />
      )}
    </button>
  );
}

// Start is the first day: what is left to do, each step ticked by what is there.
function Start({
  agents,
  project,
  apps,
  own,
}: {
  agents: Ready[];
  project: ReturnType<typeof useProject>;
  apps: string[];
  own: string[];
}) {
  const names = (l: string[]) => l.slice(0, 3).join(", ") + (l.length > 3 ? ` and ${l.length - 3} more` : "");
  const steps: [boolean, string, string, string, ComponentChildren][] = [
    [
      agents.length > 0,
      "An agent is ready",
      names(agents.map((a) => agentName(a.name))),
      "Claude Code, Codex, OpenCode or a model by key",
      <a class="btn" href="#/agents">
        <I n="terminal" z={16} />
        Set up
      </a>,
    ],
    [
      project.all.length > 0,
      "Add a project",
      names(project.all.map((p) => p.name)),
      "The folder where your code lives",
      <Btn i="folder" on={project.add}>
        Choose
      </Btn>,
    ],
    [
      apps.length > 0,
      "Talk from your phone",
      names(apps),
      "Discord, Slack or Telegram",
      <a class="btn" href="#/settings/channels">
        <I n="chat" z={16} />
        Connect
      </a>,
    ],
    [
      own.length > 0,
      "Make a bot",
      names(own),
      "Or ask smithy for one",
      <a class="btn" href="#/newbot">
        <I n="bot" z={16} />
        Make one
      </a>,
    ],
  ];
  return (
    <section data-in="2">
      <h2 class="h2">To start</h2>
      {steps.map(([done, t, is, todo, act], i) => (
        <Row
          key={t}
          lead={<span class={`tick ${done ? "done" : ""}`}>{done ? <I n="check" z={15} /> : i + 1}</span>}
          t={i || done ? t : "Set up an agent"}
          d={done ? is : todo}
          right={done ? undefined : act}
        />
      ))}
    </section>
  );
}
