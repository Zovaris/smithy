// The frame: the bar with its two capsules and the row of bots and sessions, the view in the middle,
// and what opens over it (docs/design/web.md, Layout).
import type { ComponentType } from "preact";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "preact/hooks";
import { useHashLocation } from "wouter-preact/use-hash-location";
import { Boundary, Pending } from "../components/boundary";
import type { Info } from "../components/info";
import { Cold } from "./cold";
import { Bar, Tabs } from "./bar";
import { Backdrop } from "./backdrop";
import { Burn } from "./burn";
import { SideList } from "./list";
import { host } from "./host";
import { I as OldI } from "../components/icons";
import { Button } from "@zovaris/sephiro/button";
import "@zovaris/sephiro/css/button.css";
import { api, currentServer, UNREACHABLE } from "../lib/auth";
import { get, getJSON } from "../lib/client";
import type { Report } from "../lib/context";
import type { Detail } from "../lib/detail";
import type { Comment } from "../lib/diff";
import type { Tool } from "../lib/jump";
import { sendMessage, start, stopSession, useLive } from "../lib/live";
import { pref, setPref } from "../lib/prefs";
import { go, NAV, type Page, useView } from "../lib/router";
import { agentName, open, sessionModel, sessions as list } from "../lib/store";
import { loadAccent, type ThemeName } from "../lib/theme";
import { magnet } from "../kit/magnet";
import { depart } from "../kit/move";
import { settle, Stay } from "../kit/settle";
import { Toasts } from "../kit/toasts";
import "../kit/pages.css";

type P = ComponentType<{ onAction: (a: string) => void }>;
const LOAD: Record<Page, () => Promise<{ default: P }>> = {
  sessions: () => import("../screens/sessions"),
  decisions: () => import("../screens/decisions"),
  stats: () => import("../screens/stats"),
  plans: () => import("../screens/plans"),
  usage: () => import("../screens/usage"),
  agents: () => import("../screens/agents"),
  board: () => import("../screens/board"),
  bench: () => import("../screens/bench"),
  bots: () => import("../screens/bots"),
  automations: () => import("../screens/automations"),
  memory: () => import("../screens/memory"),
  skills: () => import("../screens/skills"),
  tools: () => import("../screens/tools"),
  apps: () => import("../screens/apps"),
  components: () => import("../screens/components"),
  newbot: () => import("../screens/newbot"),
  import: () => import("../screens/import"),
  setup: () => import("../screens/setup"),
  projects: () => import("../screens/projects"),
};
const PAGE = Object.fromEntries(Object.entries(LOAD).map(([k, f]) => [k, lazy(f)])) as Record<Page, P>;
const CloseGuard = lazy(() => import("../components/closeguard"));
const Palette = lazy(() => import("../components/palette"));
const Refined = lazy(() => import("../features/chat/refined"));
const SessionPick = lazy(() => import("../features/chat/sessionpick"));
const InfoPanel = lazy(() => import("../components/info"));
const SideTabs = lazy(() => import("../components/sidetabs"));
const Notices = lazy(() => import("../features/chat/statusbar"));
const ContextPill = lazy(() => import("../features/chat/statusbar").then((m) => ({ default: m.ContextPill })));
const ContextView = lazy(() => import("../features/chat/contextview"));
const SessionTool = lazy(() => import("../features/files/tool"));
const Conversation = lazy(() => import("../features/chat/conversation").then((m) => ({ default: m.Conversation })));
const Composer = lazy(() => import("../features/chat/composer").then((m) => ({ default: m.Composer })));
const Panes = lazy(() => import("../features/split/panes"));
const NewSession = lazy(() => import("../features/chat/newsession").then((m) => ({ default: m.NewSession })));

const FADE = [{ opacity: 1 }, { opacity: 0 }];

export default function Frame() {
  const v = useView();
  const [loc] = useHashLocation();
  const l = useLive();
  const [w, setW] = useState(innerWidth);
  const [pop, setPop] = useState("");
  const [pal, setPal] = useState(false);
  const [pin, setPin] = useState(() => pref("side", "") === "open");
  const [railOn, setRailOn] = useState(() => pref("rail", "") === "open");
  const toggleRail = () => setRailOn((o) => (setPref("rail", o ? "closed" : "open"), !o));
  useEffect(() => setPref("side", pin ? "open" : "closed"), [pin]);
  useEffect(() => {
    let stop: (() => void) | undefined;
    let gone = false;
    void import("../lib/sound").then((m) => !gone && (stop = m.startSounds()));
    return () => ((gone = true), stop?.());
  }, []);
  const [accent, setAccent] = useState<ThemeName>("steel");
  const [pick, setPick] = useState(false);
  const [shim, setShim] = useState(0);
  const [notes, setNotes] = useState<Record<string, Comment[]>>({});
  const [info, setInfo] = useState<Info | null>(null);
  const [detail, setDetail] = useState<Detail>("expandable");
  const [ctxOpen, setCtxOpen] = useState(false);
  const [tool, setTool] = useState<Tool | null>(null);
  // failed is a command whose code could not load (the daemon or the network is gone).
  const [failed, setFailed] = useState("");
  useEffect(() => {
    if (!failed) return;
    const t = setTimeout(() => setFailed(""), 8000);
    return () => clearTimeout(t);
  }, [failed]);
  useEffect(() => {
    const on = (e: Event) => setTool((e as CustomEvent<Tool>).detail);
    const size = () => setW(innerWidth);
    addEventListener("smithy:tool", on);
    addEventListener("resize", size);
    return () => (removeEventListener("smithy:tool", on), removeEventListener("resize", size));
  }, []);

  const ss = list(l.store);
  const [f, setF] = useState(0);
  const ids = v.name === "session" ? v.id.split("+") : [];
  const sid = ids[f] ?? ids[0] ?? "";
  const s = sid ? l.store.sessions[sid] : undefined;
  const decs = useMemo(() => Object.fromEntries(l.store.decisions.map((d) => [d.id, d])), [l.store.decisions]);
  const pend = open(l.store);
  const diff = s ? l.store.diffs[s.id] : undefined;
  const mine = notes[sid] ?? [];
  const skills = l.setup?.skills ?? [];
  const used = l.store.ctx?.[sid]?.used;
  const [report, setReport] = useState<Report | null | undefined>();
  useEffect(() => {
    setReport(undefined);
    if (sid) getJSON<Report>(`/v1/sessions/${encodeURIComponent(sid)}/context`).then(setReport, () => setReport(null));
  }, [sid, s?.model, used]);

  useEffect(() => {
    start();
    magnet();
    settle();
    loadAccent(api).then(setAccent, () => {});
    if (!location.hash.replace(/^#\/?/, ""))
      get("/v1/setup")
        .then((x) => !x.chosen && go({ name: "setup" }))
        .catch(() => {});
    // Every page is ready before it is asked for, once the first one is on screen.
    const t = setTimeout(() => Object.values(LOAD).forEach((load) => void load().catch(() => {})), 2500);
    return () => clearTimeout(t);
  }, []);
  useEffect(() => (setPop(""), setPal(false)), [v]);

  const onAction = (a: string, arg = "") => {
    if (a === "new") go({ name: "new" });
    else if (a === "panel:left") setPin((p) => !p);
    else if (a === "panel:right") toggleRail();
    else
      import("../features/chat/slash")
        .catch(() => {
          setFailed("/" + a + " could not load: " + UNREACHABLE + ".");
          return null;
        })
        .then((m) =>
          m?.run(a, arg, {
            s,
            pend,
            log: l.store.log,
            detail,
            setPick,
            setNote: (m: string) => void (m && import("../lib/notify").then((n) => n.notify(m))),
            setAccent,
            setDetail,
            setInfo,
            showTend: () => setRailOn(true),
            shimmer: () => setShim((n) => n + 1),
            openContext: () => setCtxOpen(true),
          }),
        );
  };

  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      const typing = (e.target as HTMLElement).closest?.("input, textarea, select, [contenteditable]");
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") setPal((p) => !p);
      else if (e.altKey && !e.ctrlKey && !e.metaKey) {
        const page = e.shiftKey && NAV.find((x) => (x.key === "-" ? "Minus" : "Digit" + x.key) === e.code);
        const tile = !e.shiftKey && ids.length < 2 && /^Digit[1-9]$/.test(e.code);
        if (e.code === "KeyN") go({ name: "new" });
        else if (e.code === "BracketLeft") setPin((p) => !p);
        else if (e.code === "BracketRight") toggleRail();
        else if (page) go(page.view);
        else if (tile) document.querySelectorAll<HTMLElement>(".dock [data-tile]")[Number(e.code[5]) - 1]?.click();
        else return;
      } else if (e.key === "/" && !typing) document.querySelector<HTMLElement>(".comp textarea")?.focus();
      else return;
      e.preventDefault();
    };
    addEventListener("keydown", on);
    return () => removeEventListener("keydown", on);
  });

  // The view about to go is still on the page while the next one renders: what travels is measured
  // here, and a copy of the old one fades over the new.
  const host_ = useRef<HTMLElement>(null);
  const view = useRef<HTMLDivElement>(null);
  const key =
    v.name === "session"
      ? "s/" + (ids.length > 1 ? "two" : sid)
      : v.name === "setup"
        ? "setup"
        : v.name === "new"
          ? "new"
          : loc;
  const was = useRef(key);
  if (was.current !== key) {
    depart(view.current, host_.current);
    was.current = key;
  }
  useLayoutEffect(() => {
    document.title = (pend.length ? `(${pend.length}) ` : "") + (s?.bot || s?.title || "smithy");
  }, [pend.length, s?.bot, s?.title]);

  const cold = l.conn === "reconnecting";
  const two = ids.length > 1;
  const rail = !!s && railOn && !two;
  // The chat moves aside for the panel only as much as it has to.
  const shift = rail && w >= 1000 ? Math.min(168, Math.max(0, 336 - (w - 752) / 2)) : 0;
  const side = pin && w >= 1240 && (v.name === "new" || v.name === "session") && !shift && !two;
  const railBody = s && (
    <Suspense fallback={null}>
      <SideTabs
        store={l.store}
        s={s}
        report={report ?? undefined}
        diff={diff}
        comments={mine}
        host={host()}
        decisions={l.store.decisions}
        onContext={() => setCtxOpen(true)}
        onComment={(c) => setNotes({ ...notes, [sid]: [...mine, c] })}
        onDrop={(c) => setNotes({ ...notes, [sid]: mine.filter((x) => x !== c) })}
      />
    </Suspense>
  );

  let center;
  if (v.name === "new")
    center = <NewSession setup={l.setup} recent={ss} host={host()} shimmer={shim} onAction={onAction} />;
  else if (v.name === "session")
    center = (
      <Suspense fallback={null}>
        <Panes
          ids={ids}
          f={f}
          setF={setF}
          pane={(id) => {
            const s = l.store.sessions[id];
            const mine = notes[id] ?? [];
            return (
              s && (
                <Suspense fallback={null}>
                  <Conversation
                    key={s.id}
                    s={s}
                    detail={detail}
                    items={l.store.convo[s.id] ?? []}
                    decisions={decs}
                    extra={
                      <Suspense fallback={null}>
                        <Refined s={s} items={l.store.convo[s.id]} />
                      </Suspense>
                    }
                  />
                  <Composer
                    placeholder={`Reply to ${s.bot || agentName(s.agent)}`}
                    skills={skills}
                    paths={l.setup?.paths}
                    descs={l.setup?.descs}
                    agent={s.agent}
                    shimmer={shim}
                    working={s.status === "working" || s.status === "needs_you"}
                    asks={l.store.decisions.filter((d) => d.answer == null && d.session === s.id)}
                    onStop={() =>
                      stopSession(s.id).catch((x) =>
                        import("../lib/notify").then((n) => n.notifyError("Could not stop the session", x)),
                      )
                    }
                    onAction={onAction}
                    onShell={
                      currentServer()
                        ? undefined
                        : async (cmd, bg) => {
                            await (await import("../lib/actions")).runShell(s.id, cmd, bg);
                          }
                    }
                    onImage={async (f) => (await import("../lib/actions")).uploadImage(f, s.id)}
                    notice={
                      <Suspense fallback={null}>
                        <Notices store={l.store} s={s} />
                      </Suspense>
                    }
                    above={
                      <>
                        {!!mine.length && (
                          <div class="cmts">
                            <span class="tag">
                              <OldI n="pen" />
                              {mine.length} diff comment{mine.length > 1 ? "s" : ""} go with this message
                            </span>
                          </div>
                        )}
                      </>
                    }
                    onSend={async (text) => {
                      await sendMessage(
                        s.id,
                        mine.length ? (await import("../lib/diff")).withComments(text, mine) : text,
                      );
                      setNotes({ ...notes, [id]: [] });
                      return "";
                    }}
                    pills={
                      <>
                        {(() => {
                          const chip = (
                            <Button
                              variant="quiet"
                              size="sm"
                              className="pill"
                              aria-haspopup="dialog"
                              title="Model and effort (/model, /effort)"
                              onClick={() => setPick(!pick)}
                            >
                              <span class="pk">
                                {agentName(s.agent)}
                                <OldI n="chev" sm />
                              </span>
                              <span class="pk hide-s">
                                {sessionModel(s.agent, s.model) || "default"}
                                {s.effort && <span class="t3">{s.effort}</span>}
                                <OldI n="chev" sm />
                              </span>
                            </Button>
                          );
                          return (
                            <Suspense fallback={chip}>
                              <SessionPick
                                key={s.id}
                                s={s}
                                open={pick}
                                onOpen={setPick}
                                onTop={() => setShim((n) => n + 1)}
                                trigger={chip}
                              />
                            </Suspense>
                          );
                        })()}
                        <Suspense fallback={null}>
                          <ContextPill store={l.store} s={s} window={id === sid ? report?.window : undefined} />
                        </Suspense>
                        {s.goal && (
                          <span class="pill" title={s.goal}>
                            goal {s.goal_state || "on"}
                          </span>
                        )}
                      </>
                    }
                  />
                </Suspense>
              )
            );
          }}
        />
      </Suspense>
    );
  else {
    const Now = PAGE[v.name];
    center = (
      <div class="scroll" data-scroll="p">
        <div class="col page-w">
          <Now onAction={onAction} />
        </div>
      </div>
    );
  }

  return (
    <div
      class={["app", v.name === "new" && "is-home", v.name === "session" && "is-chat", cold && "cold"]
        .filter(Boolean)
        .join(" ")}
    >
      <a class="skip" href="#main" onClick={(e) => (e.preventDefault(), document.getElementById("main")?.focus())}>
        Skip to content
      </a>
      <Backdrop on={v.name === "new"} w={w} />
      {s && w >= 1100 && ids.length < 2 && <Burn s={s} w={w} show={!rail} live={l} />}
      <Toasts />
      <Suspense fallback={null}>
        <CloseGuard />
      </Suspense>
      <Bar
        v={v}
        loc={loc}
        w={w}
        s={s}
        live={l}
        cold={cold}
        pop={pop}
        setPop={setPop}
        pin={side || (pin && w >= 1240)}
        setPin={setPin}
        search={() => setPal(true)}
      />
      {cold && v.name !== "session" && v.name !== "new" && (
        <div class="lostb">
          <Cold />
        </div>
      )}
      {side && <SideList cur={sid} unpin={() => setPin(false)} />}
      <main
        id="main"
        tabIndex={-1}
        ref={host_}
        style={{ "--room": shift ? `${w - 336}px` : "100vw", "--shift": `${-shift}px` }}
      >
        <div class="view" ref={view} key={key}>
          <Boundary key={v.name} what="This view">
            <Suspense fallback={null}>{center}</Suspense>
          </Boundary>
        </div>
      </main>
      {rail && (
        <Suspense fallback={null}>
          <aside class="float right" aria-label="Beside the chat">
            {railBody}
          </aside>
        </Suspense>
      )}
      <Tabs v={v} pending={pend.length} />
      {ctxOpen && s && (
        <Suspense fallback={null}>
          <ContextView
            c={l.store.ctx?.[s.id]}
            cache={l.store.cache?.[s.id]}
            report={report}
            onClose={() => setCtxOpen(false)}
          />
        </Suspense>
      )}
      {tool && (
        <Boundary key={tool.kind + ":" + tool.id} what={"/" + tool.kind}>
          <Suspense
            fallback={<Pending what={tool.kind === "files" ? "Files" : tool.kind === "pr" ? "the PR" : "Commits"} />}
          >
            <SessionTool tool={tool} dir={l.store.sessions[tool.id]?.dir} onClose={() => setTool(tool.back ?? null)} />
          </Suspense>
        </Boundary>
      )}
      {info && (
        <Suspense fallback={null}>
          <InfoPanel info={info} onClose={() => setInfo(null)} />
        </Suspense>
      )}
      {failed && (
        <p class="view-wait now" role="alert">
          {failed}
        </p>
      )}
      <Stay on={pal} ms={130} out={FADE}>
        <Suspense fallback={null}>
          <Palette onOpenChange={setPal} onAction={onAction} theme={accent} />
        </Suspense>
      </Stay>
    </div>
  );
}
