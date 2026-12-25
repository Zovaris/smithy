// Automations is one page for what runs without you typing: today as a line of time, the routines
// (every cron entry), what a bot or session will come back for, the workflows and the templates.
import { lazy, Suspense } from "preact/compat";
import { useEffect, useRef, useState } from "preact/hooks";
import { navigate, useHashLocation } from "wouter-preact/use-hash-location";
import { Badge, Box, Btn, Empty, Face, Harness, I, Page, Row, Search, Seg, useFaces } from "../kit/kit";
import { Loading } from "../components/loading";
import { Pick } from "../components/pick";
import { ProjScope, useScope } from "../components/projscope";
import { clock, routines, today, type Sort, type State } from "../lib/automations";
import { cancelWake, useBots, wakeWhen } from "../lib/bots";
import { later } from "../lib/later";
import { useWide } from "../lib/wide";
import { useLive, watch } from "../lib/live";
import { fails, notify, tell } from "../lib/notify";
import { loadProjects, startDir, type ProjectList } from "../lib/projects";
import { href } from "../lib/router";
import { current } from "../lib/scope";
import {
  addExamples,
  loadCron,
  loadSchedule,
  loadWorkflows,
  runNow,
  type CronList,
  type Draft,
  type RunRecord,
  type Template,
  type WorkflowList,
} from "../lib/workflows";
import { blank } from "./blank";
import { near, percent } from "./day";
import { Failed } from "./failed";
import { fromTask, fromTemplate, HERE } from "./newautomation";
import Routines, { Templates, Who } from "./cronpage";
import "./automations.css";

const Workflows = lazy(() => import("./workflows"));
const NewAutomation = lazy(() => import("./newautomation").then((m) => ({ default: m.NewAutomation })));

const say = (e: unknown) => String((e as Error)?.message ?? e);

export default function Automations() {
  const [all, setAll] = useScope();
  const loc = useHashLocation()[0];
  const [cron, setCron] = useState<CronList | null>(null);
  const [flows, setFlows] = useState<WorkflowList | null>(null);
  const [history, setHistory] = useState<Record<string, RunRecord[]>>({});
  const [err, setErr] = useState("");
  const [projects, setProjects] = useState<ProjectList | null>(null);
  const [q, setQ] = useState("");
  const [state, setState] = useState<State>("all");
  const [sort, setSort] = useState<Sort>("name");
  const [open, setOpen] = useState("");
  const [flow, setFlow] = useState("");
  const [draft, setDraft] = useState<Draft | null>(null);
  const [shown, setShown] = useState(0);
  const [form, setForm] = useState(false);
  const [gone, setGone] = useState<string[]>([]);
  const faces = useFaces();
  const bots = useBots().list?.bots ?? [];
  const live = useLive();
  const flowsAt = useRef<HTMLDivElement>(null);
  const routinesAt = useRef<HTMLDivElement>(null);

  const reload = () => {
    const bad = (e: unknown) => setErr(say(e));
    void loadWorkflows(all).then(setFlows, bad);
    void loadCron(all).then((c) => {
      setCron(c);
      setErr("");
      void Promise.all(
        c.cron.map((t) =>
          loadSchedule(t.name).then(
            (d) => [t.name, d.history] as const,
            () => [t.name, []] as const,
          ),
        ),
      ).then((h) => setHistory(Object.fromEntries(h)));
    }, bad);
  };
  useEffect(() => {
    reload();
    return watch("workflows", reload);
  }, [all]);
  useEffect(() => void loadProjects().then(setProjects, () => {}), []);
  // The old addresses of the two tabs go to their part of the page.
  const ready = !!cron && !!flows;
  useEffect(() => {
    if (!ready) return;
    const part = loc.split("/")[2] ?? loc.split("/")[1];
    const to = part === "workflows" ? flowsAt : part === "cron" || part === "schedules" ? routinesAt : null;
    if (part === "workflows" ? flows?.workflows.length : cron?.cron.length)
      to?.current?.scrollIntoView({ block: "start" });
  }, [ready, loc]);

  const by: Record<string, string> = {};
  for (const b of bots) for (const r of b.routines) by[r.name] = b.name;

  // New work starts in the project in front of you, else the default one.
  const folder = () => (projects ? startDir(projects, current()) : "");
  const create = (d?: Draft) => {
    setDraft(d ?? blank(folder(), "daily"));
    setShown((n) => n + 1);
    setForm(true);
  };
  // A bot's page sends here to give it something to do by itself (#/automations?bot=<name>).
  const giveTo = new URLSearchParams(loc.split("?")[1] ?? "").get("bot");
  useEffect(() => {
    if (!giveTo || !projects) return;
    create({ ...blank(folder(), "daily"), bot: giveTo, channel: HERE });
    // Reloading the page does not open the form again.
    window.history.replaceState(null, "", "#/automations");
  }, [giveTo, !projects]);
  const use = (t: Template) => create(fromTemplate(t, folder()));
  const once = (t: Template) =>
    runNow({ workflow: t.id, dir: folder() }).then(
      (r) => (r.session ? navigate(href({ name: "session", id: r.session })) : void notify(t.title + " started")),
      fails("Could not run " + t.title),
    );

  const wakes = Object.values(live.store.sessions)
    .filter((s) => !s.archived)
    .flatMap((s) => (s.wakes ?? []).map((w) => ({ ...w, s })))
    .filter((w) => !gone.includes(w.id))
    .sort((a, b) => a.at.localeCompare(b.at));
  const forget = (w: (typeof wakes)[number]) => {
    setGone((g) => [...g, w.id]);
    const back = () => setGone((g) => g.filter((x) => x !== w.id));
    const undo = later(() => void cancelWake(w.s.id, w.id).catch((e) => (back(), fails("Could not cancel it")(e))));
    tell({
      k: "ok",
      t: "It will not come back for that",
      d: w.note,
      ...(w.s.bot ? { bot: w.s.bot } : { agent: w.s.agent }),
      ms: 7000,
      act: ["Undo", () => (undo(), back())],
    });
  };

  const now = new Date();
  const wide = useWide();
  const day = cron ? today(cron.cron, history, now) : [];
  const next = day.find((m) => !m.past);
  const notes = live.store.notes.slice(-5).reverse();
  const nothing = !!cron && !!flows && !cron.cron.length && !flows.workflows.length;
  const here = current();
  const list = cron ? routines(cron.cron, q, state, sort) : [];
  const words = q.trim().toLowerCase();
  // A routine's own workflow (task-<name>) is the routine: it shows once, up there.
  const own = new Set(cron?.cron.filter((t) => t.task).map((t) => t.workflow));
  const saved = (flows?.workflows ?? []).filter((w) => !own.has(w.name));
  const found = saved.filter((w) => !words || (w.name + " " + (w.description ?? "")).toLowerCase().includes(words));
  const examples = () =>
    addExamples().then(() => (void notify("Example workflows added"), reload()), fails("Could not add the examples"));

  return (
    <Page
      t="Automations"
      tools={
        <>
          {!nothing && ready && <Search v={q} set={setQ} label="Search automations" />}
          <ProjScope all={all} set={setAll} />
          <Btn k="p" i="plus" on={() => create()}>
            New automation
          </Btn>
        </>
      }
    >
      {err && <Failed what="the automations" err={err} again={reload} />}
      {!ready && !err && <Loading page={false} label="Reading the automations" />}
      {notes.length > 0 && (
        <Box t="Notifications">
          {notes.map((n) => (
            <Row
              cls="wrap"
              lead={
                <span class="ic">
                  <I n="bell" />
                </span>
              }
              t={n.title}
              d={n.text}
              right={
                <span class="t3">
                  {n.workflow}, {clock(n.at)}
                </span>
              }
            />
          ))}
        </Box>
      )}
      {day.length > 0 && (
        <Box
          t="Today"
          pad
          r={<span class="t3">{next ? `Next: ${next.name} at ${clock(next.at)}` : "Nothing else today"}</span>}
        >
          <div class="day">
            <div class="track">
              <u style={{ width: percent(now) + "%" }} />
              <b style={{ left: percent(now) + "%" }} />
            </div>
            {near(day, wide ? 4 : 10).map((g) => {
              const m = g.find((x) => x.bad) ?? g[0];
              const t = cron!.cron.find((x) => x.name === m.name)!;
              const bot = by[m.name] ?? t.task?.bot;
              const label = g
                .map((x) => `${x.name}, ${x.past ? (x.bad ? "failed at " : "ran at ") : "runs at "}${clock(x.at)}`)
                .join("\n");
              return (
                <button
                  type="button"
                  class={`${m.past ? "past" : ""} ${m.bad ? "auto-failed" : ""}`}
                  style={{ left: percent(g[0].at) + "%" }}
                  aria-label={label}
                  title={label}
                  onClick={() => {
                    setQ("");
                    setState("all");
                    // Several at once: the list, in the order they run.
                    if (g.length > 1) setSort(m.past ? "last" : "next");
                    else setOpen(m.name);
                    routinesAt.current?.scrollIntoView({ block: "start", behavior: "smooth" });
                  }}
                >
                  {bot && faces[bot] ? <Face n={bot} z={34} /> : <Who t={t} z={34} />}
                  {g.length > 1 && <span class="auto-n">{g.length}</span>}
                  {m.past && (
                    <i>
                      <I n={m.bad ? "x" : "check"} z={11} />
                    </i>
                  )}
                </button>
              );
            })}
          </div>
          <div class="axis">
            {["00:00", "06:00", "12:00", "18:00", "24:00"].map((h) => (
              <span>{h}</span>
            ))}
          </div>
        </Box>
      )}
      {ready && nothing && (
        <Empty
          i="clock"
          t="Nothing runs by itself yet"
          d='Work that starts on a schedule, or when a pull request merges. Use a template below, or ask a bot: "every weekday at nine, tell me what merged".'
        >
          <Btn i="layers" on={examples}>
            Add example workflows
          </Btn>
        </Empty>
      )}
      <div ref={routinesAt} class="auto-part">
        {!!cron?.cron.length && (
          <>
            <div class="bar2">
              <Seg
                v={{ all: "All", on: "On", paused: "Paused", failed: "Failed" }[state]}
                of={["All", "On", "Paused", "Failed"]}
                set={(v) => setState(v.toLowerCase() as State)}
              />
              <span class="sp" />
              <Pick
                v={sort}
                label="Sort routines"
                set={(v) => setSort(v as Sort)}
                of={[
                  ["name", "By name"],
                  ["next", "By next run"],
                  ["last", "By last run"],
                ]}
              />
            </div>
            <Routines
              list={list}
              all={cron.cron.length}
              history={history}
              running={cron.running}
              bots={by}
              open={open}
              setOpen={setOpen}
              onEdit={(t) => create(fromTask({ ...t, task: t.task! }))}
              onFlow={(name) => {
                setQ("");
                setFlow(name);
                flowsAt.current?.scrollIntoView({ block: "start", behavior: "smooth" });
              }}
              reload={reload}
              tools={
                <span class="t3">
                  {cron.cron.filter((t) => t.enabled).length} of {cron.cron.length} on
                  {cron.running.length ? `, ${cron.running.length} running` : ""}
                </span>
              }
            />
          </>
        )}
      </div>
      {wakes.length > 0 && (
        <Box t="Waiting for something" r={<span class="t3">They come back by themselves</span>}>
          {wakes.map((w) => (
            <Row
              key={w.id}
              lead={w.s.bot ? <Face n={w.s.bot} z={38} /> : <Harness a={w.s.agent} z={38} />}
              t={w.note}
              d={`${w.s.bot || w.s.title}, ${wakeWhen(w)}`}
              href={href({ name: "session", id: w.s.id })}
              right={
                <Btn s k="g" i="x" label={"Do not come back: " + w.note} on={() => forget(w)}>
                  Cancel
                </Btn>
              }
            />
          ))}
        </Box>
      )}
      <div ref={flowsAt} class="auto-part">
        {saved.length > 0 && (
          <Suspense fallback={null}>
            <Workflows list={found} running={flows!.running} open={flow} setOpen={setFlow} reload={reload} />
          </Suspense>
        )}
        {ready && !nothing && !saved.length && (
          <Box t="Workflows">
            <Row
              lead={
                <span class="ic">
                  <I n="layers" />
                </span>
              }
              t="No saved workflows"
              d="Steps that run commands, ask an agent or you, branch, loop and notify."
              right={
                <>
                  <Badge>smithy workflow example</Badge>
                  <Btn s i="plus" on={examples}>
                    Add examples
                  </Btn>
                </>
              }
            />
          </Box>
        )}
      </div>
      {!!cron?.templates.length && <Templates list={cron.templates} onUse={use} onRun={(t) => void once(t)} />}
      {draft && (
        <Suspense fallback={null}>
          <NewAutomation
            key={shown}
            open={form}
            draft={draft}
            projects={projects}
            bots={bots}
            onClose={() => setForm(false)}
            onRan={(s) => {
              setForm(false);
              if (s) navigate(href({ name: "session", id: s }));
              else reload();
            }}
            onSaved={(name) => {
              setForm(false);
              void notify(name + " saved");
              reload();
            }}
          />
        </Suspense>
      )}
    </Page>
  );
}
