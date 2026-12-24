import { type ComponentType, render } from "preact";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useMemo, useState } from "preact/hooks";
import { Button } from "@zovaris/sephiro/button";
import { IconButton } from "@zovaris/sephiro/icon-button";
import { Kbd } from "@zovaris/sephiro/kbd";
import { MAC, keys } from "./lib/keys";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/icon-button.css";
import "@zovaris/sephiro/css/kbd.css";
// The app CSS loads after Sephiro's so the shell's layout rules win at equal specificity.
import "./theme/temper.css";
import "./app.css";
import { api, currentServer, getTarget, initAuth, UNREACHABLE } from "./lib/auth";
import type { AppAuth } from "./lib/target";
import { checkVersion, VERSION_EVENT, type VersionSkew } from "./lib/version";
import { get, getJSON, status } from "./lib/client";
import type { Comment } from "./lib/diff";
import { delta } from "./lib/delta";
import { I, Mark } from "./components/icons";
import { NavLink } from "./components/navlink";
import { sendMessage, start, stopSession, useLive } from "./lib/live";
import type { Report } from "./lib/context";
import { follow, go, NAV, type NavId, PAGES, type Page, useView, type View } from "./lib/router";
import { agentName, sessionModel, open, sessions as list, type Sess } from "./lib/store";
import { initTheme, loadAccent, type ThemeName } from "./lib/theme";
import { St } from "./components/ui";
import { pref, setPref } from "./lib/prefs";
import type { Info } from "./components/info";
import type { Detail } from "./lib/detail";
import type { Tool } from "./lib/jump";
import { Boundary, Pending } from "./components/boundary";
import { safeHref } from "./lib/href";

// The rail (diff viewer, decisions) loads after the first paint: it sits beside the chat.

const PAGE: Record<Page, ComponentType<{ onAction: (a: string) => void }>> = {
  sessions: lazy(() => import("./screens/sessions")),
  decisions: lazy(() => import("./screens/decisions")),
  stats: lazy(() => import("./screens/stats")),
  plans: lazy(() => import("./screens/plans")),
  usage: lazy(() => import("./screens/agents")),
  board: lazy(() => import("./screens/board")),
  bench: lazy(() => import("./screens/bench")),
  bots: lazy(() => import("./screens/bots")),
  automations: lazy(() => import("./screens/automations")),
  memory: lazy(() => import("./screens/memory")),
  setup: lazy(() => import("./screens/setup")),
  projects: lazy(() => import("./screens/projects")),
};
const Palette = lazy(() => import("./components/palette"));
// The phone's tab bar and its More sheet load after the first paint.
const Tabs = lazy(() => import("./components/tabbar").then((m) => ({ default: m.Tabs })));
const More = lazy(() => import("./components/tabbar").then((m) => ({ default: m.More })));
const GateView = lazy(() => import("./components/gate"));
const SideSessions = lazy(() => import("./components/sidesessions"));
const SideBots = lazy(() => import("./components/sidebots"));
const SideTasks = lazy(() => import("./features/tasks/tasks"));
const SideServers = lazy(() =>
  import("./components/servers").then((m) => ({ default: () => <m.Servers rows={m.useServers()} /> })),
);
const Refined = lazy(() => import("./features/chat/refined"));
const SessionPick = lazy(() => import("./features/chat/sessionpick"));
const InfoPanel = lazy(() => import("./components/info"));
const Crumbs = lazy(() => import("./components/crumbs"));
const Inbox = lazy(() => import("./components/inbox"));
const MoreMenu = lazy(() => import("./components/moremenu"));
// The sidebar's and the side panel's resize handles (their widths are kept per browser).
const Grip = lazy(() => import("./components/grip"));
// The one-time tend offer (above a session's composer).
const SideTabs = lazy(() => import("./components/sidetabs"));
const Notices = lazy(() => import("./features/chat/statusbar"));
const ContextPill = lazy(() => import("./features/chat/statusbar").then((m) => ({ default: m.ContextPill })));
// The window's status bar: state, the view's keys, limits and spend.
const ShellBar = lazy(() => import("./components/shellbar"));
const ContextView = lazy(() => import("./features/chat/contextview"));
const SessionTool = lazy(() => import("./features/files/tool"));
// The chat itself loads with the first session view: a first visit lands on New session.
const Conversation = lazy(() => import("./features/chat/conversation").then((m) => ({ default: m.Conversation })));
const Composer = lazy(() => import("./features/chat/composer").then((m) => ({ default: m.Composer })));
const CK: Record<string, string> = { failing: "checks failed", pending: "checks running", ok: "checks passed" };
const Panes = lazy(() => import("./features/split/panes"));
const NewSession = lazy(() => import("./features/chat/newsession").then((m) => ({ default: m.NewSession })));

type Auth =
  | { state: "checking" }
  | { state: "ok" }
  | { state: "denied" }
  | { state: "down"; error: string }
  | AppAuth
  | VersionSkew;

// useAuth is the first check: the daemon takes this page's token and runs this build's version
// (GET /v1/hello, read on connect and again whenever the daemon answers 426). A version skew wins.
function useAuth(): Auth {
  const [a, put] = useState<Auth>({ state: "checking" });
  const set = (n: Auth) => put((p) => (p.state === "version" ? p : n));
  useEffect(() => {
    const skew = () => void checkVersion(getTarget().base).then((s) => s && put(s));
    skew();
    addEventListener(VERSION_EVENT, skew);
    const off = () => removeEventListener(VERSION_EVENT, skew);
    if (import.meta.env.MODE === "app") {
      import("./lib/target").then((m) => m.appAuth()).then(set, (e) => set({ state: "down", error: String(e) }));
      return off;
    }
    status("/v1/state")
      .then((c) =>
        set(c === 200 ? { state: "ok" } : c === 401 ? { state: "denied" } : { state: "down", error: `HTTP ${c}` }),
      )
      .catch((e) => set({ state: "down", error: String(e) }));
    return off;
  }, []);
  return a;
}

function Gate({ auth }: { auth: Auth }) {
  if (auth.state === "checking") return null;
  return (
    <Suspense fallback={null}>
      <GateView auth={auth} />
    </Suspense>
  );
}

const machine = (h = new URL(getTarget().base || location.href).hostname) =>
  h === "localhost" || h === "127.0.0.1" || h === "[::1]" ? "This machine" : h;
const host = () => currentServer() || machine();
// Settings > Servers opens only once its code and data are in, so the click swaps the view in one
// frame instead of flashing an empty sidebar and page while the chunks load.
const preServers = () => import("./screens/setup").then((m) => m.primeSetup());
const openServers = (e: MouseEvent) => {
  if (e.metaKey || e.ctrlKey || e.shiftKey || e.button) return;
  e.preventDefault();
  void preServers().finally(() => (location.hash = "#/settings/servers"));
};

// The sidebar is the bench's one column (docs/design: Bench and Sheet): the window strip with
// Search and the sidebar toggle, the server, New session, Decisions, Sessions, Stats and Projects
// as rows with their counts and keys, More for the other pages, the bots, the sessions by project, then Settings.
function Sidebar({
  ss,
  v,
  cur,
  pending,
  sheet,
  onClose,
  onPalette,
  onToggle,
}: {
  ss: Sess[];
  v: View;
  cur: string;
  pending: number;
  sheet: boolean;
  onClose: () => void;
  onPalette: () => void;
  onToggle: () => void;
}) {
  if (v.name === "setup" && !sheet)
    return <aside class="side set-side" data-tauri-drag-region aria-label="Settings sections" id="set-side" />;
  const n = ss.filter((s) => !s.archived).length;
  const row = (id: NavId) => (
    <NavLink i={NAV.find((i) => i.id === id)!} v={v} pending={pending} n={id === "sessions" ? n : 0} side />
  );
  return (
    <aside
      class={"side" + (sheet ? " sheet" : "")}
      data-tauri-drag-region
      aria-label="Sessions"
      onClick={(e) => (e.target as HTMLElement).closest("a") && onClose()}
    >
      <div class="grab" />
      <div class="side-top" data-tauri-drag-region>
        <IconButton
          size="sm"
          label={"Search " + keys("mod+K")}
          aria-keyshortcuts={MAC ? "Meta+K" : "Control+K"}
          onClick={onPalette}
          icon={<I n="search" />}
        />
        {sheet ? (
          <IconButton size="sm" label="Close sessions" onClick={onClose} icon={<I n="x" />} />
        ) : (
          <IconButton
            size="sm"
            className="side-toggle"
            label="Hide sidebar"
            title={"Hide sidebar (" + keys("alt+[") + ")"}
            aria-pressed="true"
            aria-keyshortcuts="Alt+["
            onClick={onToggle}
            icon={<I n="panel" />}
          />
        )}
      </div>
      <a
        class="srv-sw"
        href="#/settings/servers"
        title="Servers: switch or add one"
        onPointerEnter={preServers}
        onFocus={preServers}
        onClick={openServers}
      >
        <Mark />
        <span class="srv-n">
          <b>{host()}</b> <small>· server</small>
        </span>
        <I n="updown" sm />
      </a>
      <a
        class="newbtn"
        href="#/new"
        onClick={(e) => follow(e, { name: "new" })}
        aria-current={cur === "new" ? "page" : undefined}
      >
        <I n="plus" />
        New session
        <Kbd keys={keys("alt+N")} />
      </a>
      <nav class="nav" aria-label="Pages">
        {row("decisions")}
        {row("sessions")}
        {row("stats")}
        <a
          href="#/projects"
          onClick={(e) => follow(e, { name: "projects" })}
          aria-current={v.name === "projects" ? "page" : undefined}
        >
          <I n="layers" />
          <span class="nl">Projects</span>
        </a>
        <Suspense fallback={<span class="more-btn" />}>
          <MoreMenu v={v} onPalette={onPalette} />
        </Suspense>
      </nav>
      <div class="side-list">
        <Suspense fallback={null}>
          <SideBots cur={cur} />
          <SideSessions ss={ss} cur={cur} host={host()} />
        </Suspense>
        <Suspense fallback={null}>
          <SideTasks />
        </Suspense>
        <Suspense fallback={null}>
          <SideServers />
        </Suspense>
      </div>
      <nav class="nav side-foot" aria-label="Settings">
        {row("settings")}
      </nav>
    </aside>
  );
}

function App() {
  const [pick, setPick] = useState(false);
  const [shim, setShim] = useState(0);
  const v = useView();
  const auth = useAuth();
  const l = useLive();
  const [pal, setPal] = useState(false);
  const [accent, setAccent] = useState<ThemeName>("steel");
  const [palUsed, setPalUsed] = useState(false);
  const [sheet, setSheet] = useState<"" | "side" | "rail" | "more" | "rail chg">("");
  if (v.name !== "setup") (window as { smithyBack?: string }).smithyBack = location.hash;
  const [collapsed, setCollapsed] = useState(() => pref("side", "open") === "closed");
  const toggleSide = () => setCollapsed((c) => (setPref("side", c ? "open" : "closed"), !c));
  const [railOn, setRailOn] = useState(() => pref("rail", "open") !== "closed");
  const toggleRail = () => setRailOn((o) => (setPref("rail", o ? "closed" : "open"), !o));
  const [sideW, setSideW] = useState(() => +pref("side-w", "") || 0);
  const [railW, setRailW] = useState(() => +pref("rail-w", "") || 0);
  const [notes, setNotes] = useState<Record<string, Comment[]>>({});
  const [info, setInfo] = useState<Info | null>(null);
  // failed is a command whose code could not load (the daemon or the network is gone), said in
  // the app itself since the usual notes load the same way.
  const [failed, setFailed] = useState("");
  useEffect(() => {
    if (!failed) return;
    const t = setTimeout(() => setFailed(""), 8000);
    return () => clearTimeout(t);
  }, [failed]);
  const [detail, setDetail] = useState<Detail>("expandable");
  const [ctxOpen, setCtxOpen] = useState(false);
  const [tool, setTool] = useState<Tool | null>(null);
  useEffect(() => {
    const on = (e: Event) => setTool((e as CustomEvent<Tool>).detail);
    addEventListener("smithy:tool", on);
    return () => removeEventListener("smithy:tool", on);
  }, []);
  const ss = list(l.store);
  const [f, setF] = useState(0);
  const ids = v.name === "session" ? v.id.split("+") : [];
  const sid = ids[f] ?? ids[0] ?? "";
  const s = sid ? l.store.sessions[sid] : undefined;
  const decs = useMemo(() => Object.fromEntries(l.store.decisions.map((d) => [d.id, d])), [l.store.decisions]);
  const pend = open(l.store);
  const diff = s ? l.store.diffs[s.id] : undefined;
  const t = useMemo(() => delta(diff?.patch ?? ""), [diff?.patch]);
  const mine = notes[sid] ?? [];
  const skills = l.setup?.skills ?? [];
  const used = l.store.ctx?.[sid]?.used;
  const [report, setReport] = useState<Report | null | undefined>();
  useEffect(() => {
    setReport(undefined);
    if (sid) getJSON<Report>(`/v1/sessions/${encodeURIComponent(sid)}/context`).then(setReport, () => setReport(null));
  }, [sid, s?.model, used]);

  useEffect(() => {
    if (auth.state !== "ok") return;
    start();
    loadAccent(api)
      .then(setAccent)
      .catch(() => {});
    if (!location.hash.replace(/^#\/?/, ""))
      get("/v1/setup")
        .then((x) => !x.chosen && go({ name: "setup" }))
        .catch(() => {});
  }, [auth.state]);
  useEffect(() => (setSheet(""), setPal(false)), [v]);

  const onAction = (a: string, arg = "") => {
    if (a === "new") go({ name: "new" });
    else if (a === "panel:left") toggleSide();
    else if (a === "panel:right") toggleRail();
    else
      import("./features/chat/slash")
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
            setNote: (m: string) => void (m && import("./lib/notify").then((n) => n.notify(m))),
            setAccent,
            setDetail,
            setInfo,
            showTend: () => setSheet("rail"),
            shimmer: () => setShim((n) => n + 1),
            openContext: () => setCtxOpen(true),
          }),
        );
  };

  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPalUsed(true);
        setPal((p) => !p);
      } else if (e.altKey && !e.ctrlKey && !e.metaKey) {
        if (e.code === "KeyN") {
          e.preventDefault();
          go({ name: "new" });
        }
        if (e.code === "BracketLeft" || e.code === "BracketRight") {
          e.preventDefault();
          (e.code === "BracketLeft" ? toggleSide : toggleRail)();
        }
        const p = e.shiftKey && NAV.find((x) => (x.key === "-" ? "Minus" : "Digit" + x.key) === e.code);
        if (p) {
          e.preventDefault();
          go(p.view);
        }
      } else if (e.key === "Escape" && sheet) setSheet("");
    };
    addEventListener("keydown", on);
    return () => removeEventListener("keydown", on);
  }, [sheet]);

  if (auth.state !== "ok") return <Gate auth={auth} />;

  const ch = s && l.store.changes?.[s.id];
  const title =
    v.name === "session"
      ? (s?.title ?? "Session")
      : v.name === "new"
        ? "New session"
        : PAGES.find((p) => p.id === v.name)!.label;
  // The side panel belongs to a session: its context, changes, decisions, agents, Tend and cost.
  const rail = !!s;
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
    center = (
      <Suspense fallback={null}>
        <NewSession setup={l.setup} recent={ss} host={host()} shimmer={shim} onAction={onAction} />
      </Suspense>
    );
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
                        import("./lib/notify").then((n) => n.notifyError("Could not stop the session", x)),
                      )
                    }
                    onAction={onAction}
                    onShell={
                      currentServer()
                        ? undefined
                        : async (cmd, bg) => {
                            await (await import("./lib/actions")).runShell(s.id, cmd, bg);
                          }
                    }
                    onImage={async (f) => (await import("./lib/actions")).uploadImage(f, s.id)}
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
                              <I n="pen" />
                              {mine.length} diff comment{mine.length > 1 ? "s" : ""} go with this message
                            </span>
                          </div>
                        )}
                      </>
                    }
                    onSend={async (text) => {
                      await sendMessage(
                        s.id,
                        mine.length ? (await import("./lib/diff")).withComments(text, mine) : text,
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
                                <I n="chev" sm />
                              </span>
                              <span class="pk hide-s">
                                {sessionModel(s.agent, s.model) || "default"}
                                {s.effort && <span class="t3">{s.effort}</span>}
                                <I n="chev" sm />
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
    const P = PAGE[v.name];
    center = (
      <div class="scroll">
        <Suspense fallback={null}>
          <P onAction={onAction} />
        </Suspense>
      </div>
    );
  }

  return (
    <div
      class={"app" + (rail && railOn ? " with-rail" : "") + (collapsed ? " collapsed" : "")}
      style={{ ...(sideW ? { "--side-w": sideW + "px" } : {}), ...(railW ? { "--rail-w": railW + "px" } : {}) }}
    >
      <a class="skip" href="#main" onClick={(e) => (e.preventDefault(), document.getElementById("main")?.focus())}>
        Skip to content
      </a>
      {sheet === "side" && <div class="scrim for-side" onClick={() => setSheet("")} />}
      <Sidebar
        ss={ss}
        v={v}
        cur={sid || v.name}
        pending={pend.length}
        sheet={sheet === "side"}
        onClose={() => setSheet("")}
        onPalette={() => (setPalUsed(true), setPal(true))}
        onToggle={toggleSide}
      />
      {!collapsed && (
        <Suspense fallback={null}>
          <Grip edge="side" w={sideW} onW={setSideW} onShut={toggleSide} />
        </Suspense>
      )}
      {rail && railOn && (
        <Suspense fallback={null}>
          <Grip edge="rail" w={railW} onW={setRailW} onShut={toggleRail} />
        </Suspense>
      )}
      <main class="main" id="main" tabIndex={-1}>
        <header class="head" data-tauri-drag-region>
          <IconButton
            size="sm"
            className="menu-btn"
            label="Sessions"
            onClick={() => setSheet("side")}
            icon={<I n="menu" />}
          />
          {collapsed && (
            <IconButton
              size="sm"
              className="side-toggle"
              label="Show sidebar"
              title={"Show sidebar (" + keys("alt+[") + ")"}
              aria-pressed="false"
              aria-keyshortcuts="Alt+["
              onClick={toggleSide}
              icon={<I n="panel" />}
            />
          )}
          {s && (
            <Suspense fallback={null}>
              <Crumbs store={l.store} id={s.id} />
            </Suspense>
          )}
          <h1 data-tauri-drag-region>
            {v.name === "plans" && /^#\/plans\/./.test(location.hash) ? (
              <a class="h1-up" href="#/plans" title="Back to Plans (Esc)">
                {title}
              </a>
            ) : (
              title
            )}
          </h1>
          {s && <St s={s.status} />}
          {s?.cut_from && (
            <a class="fork-of t3" href={"#/s/" + s.cut_from}>
              continued from {l.store.sessions[s.cut_from]?.title ?? s.cut_from}
            </a>
          )}
          {s?.cut_to && (
            <a class="fork-of t3" href={"#/s/" + s.cut_to}>
              cut: continued in {l.store.sessions[s.cut_to]?.title ?? s.cut_to}
            </a>
          )}
          {s?.fork_of && (
            <a class="fork-of t3" href={"#/s/" + s.fork_of}>
              forked from {l.store.sessions[s.fork_of]?.title ?? s.fork_of}
            </a>
          )}
          <div class="head-slot" id="head-slot" data-tauri-drag-region />
          {ch?.branch && (
            <span class="tag mono hc" title={"Branch " + ch.branch}>
              <I n="branch" sm />
              <span>{ch.branch}</span>
            </span>
          )}
          {ch?.pr && (
            <a class="tag mono hc" href={safeHref(ch.pr.url)} target="_blank" rel="noreferrer" title={ch.pr.title}>
              #{ch.pr.number}
              {ch.pr.checks && <span class={"ck " + ch.pr.checks}>{CK[ch.pr.checks]}</span>}
            </a>
          )}
          {s && (
            <Button
              variant="secondary"
              size="sm"
              className="delta rail-btn"
              onClick={() => setSheet("rail chg")}
              aria-label={s.bot ? "About " + s.bot : `Changes: ${t.add} added, ${t.del} removed`}
            >
              {s.bot ? (
                "About"
              ) : (
                <>
                  <span class="t3">changes</span>
                  <span class="plus">+{t.add}</span>
                  <span class="minus">−{t.del}</span>
                </>
              )}
            </Button>
          )}
          <Suspense fallback={null}>
            <Inbox />
          </Suspense>
          {rail && (
            <IconButton
              size="sm"
              className="rail-toggle"
              label={railOn ? "Hide side panel" : "Show side panel"}
              title={(railOn ? "Hide" : "Show") + " side panel (" + keys("alt+]") + ")"}
              aria-pressed={railOn}
              aria-keyshortcuts="Alt+]"
              onClick={toggleRail}
              icon={<I n="panel" />}
            />
          )}
        </header>
        <Boundary key={v.name} what="This view">
          {center}
        </Boundary>
      </main>
      <Suspense fallback={<footer class="statusbar" />}>
        <ShellBar
          store={l.store}
          conn={l.conn}
          view={v.name}
          working={ss.filter((x) => x.status === "working" && !x.archived).length}
          waiting={pend.length}
        />
      </Suspense>
      {v.name !== "session" && (
        <Suspense fallback={null}>
          <Tabs
            v={s?.bot ? { name: "bots" } : v}
            pending={pend.length}
            onSessions={() => setSheet("side")}
            onMore={() => setSheet("more")}
          />
        </Suspense>
      )}
      {sheet === "more" && (
        <Suspense fallback={null}>
          <More v={v} pending={pend.length} onClose={() => setSheet("")} />
        </Suspense>
      )}
      {rail && sheet[0] != "r" && (
        <aside class="rail" aria-label="Changes and decisions">
          {railBody}
        </aside>
      )}
      {sheet[0] == "r" && (
        <>
          <div class="scrim" onClick={() => setSheet("")} />
          <aside class={"sheet " + sheet} aria-label="Changes and decisions">
            <div class="grab" />
            {railBody}
          </aside>
        </>
      )}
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
        <div class="view-wait now" role="alert">
          {failed}
        </div>
      )}
      {palUsed && (
        <Suspense fallback={null}>
          <Palette open={pal} onOpenChange={setPal} onAction={onAction} theme={accent} />
        </Suspense>
      )}
    </div>
  );
}

initTheme();
// Geist arrives after the app is on screen (theme/fonts.css): the first paint never waits on it.
const show = () => (render(<App />, document.getElementById("app")!), void import("./theme/fonts.css"));
// The app build finds its daemon first (lib/target, off the daemon build's first load).
if (import.meta.env.MODE === "app") import("./lib/target").then((m) => (m.initApp(), show()));
else {
  initAuth();
  show();
}

if (import.meta.env.PROD && "serviceWorker" in navigator)
  navigator.serviceWorker.register(import.meta.env.BASE_URL + "sw.js").catch(() => {});
