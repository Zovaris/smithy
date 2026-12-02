import { type ComponentType, render } from "preact";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useMemo, useState } from "preact/hooks";
import { Button } from "@zovaris/sephiro/button";
import { IconButton } from "@zovaris/sephiro/icon-button";
import { Kbd } from "@zovaris/sephiro/kbd";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/icon-button.css";
import "@zovaris/sephiro/css/kbd.css";
// The app CSS loads after Sephiro's so the shell's layout rules win at equal specificity.
import "./theme/temper.css";
import "./app.css";
import { api, currentServer, initAuth } from "./lib/auth";
import { get, getJSON, status } from "./lib/client";
import { parse, totals, withComments, type Comment } from "./lib/diff";
import { Flame, I, type ShellIcon } from "./components/icons";
import { archiveSession, sendMessage, start, stopSession, useLive } from "./lib/live";
import { telemetry, type Report } from "./lib/context";
import { clock } from "./lib/parity";
import { follow, go, GROUPS, href, NAV, navActive, type NavId, type NavItem, PAGES, type Page, useView, type View } from "./lib/router";
import { agentName, ago, groupSessions, open, sessions as list, type Sess } from "./lib/store";
import { initTheme, toggleTheme, current, loadAccent, type ThemeName } from "./lib/theme";
import { St } from "./components/ui";
import { notifyUndo } from "./lib/notify";
import { pref, setPref, sidebarMode, usePref } from "./lib/prefs";
import type { Info } from "./components/info";
import type { Detail } from "./lib/detail";

// The rail (diff viewer, decisions) loads after the first paint: it sits beside the chat.
const Changes = lazy(() => import("./components/rail").then((m) => ({ default: m.Changes })));
const Decisions = lazy(() => import("./components/rail").then((m) => ({ default: m.Decisions })));


const PAGE: Record<Page, ComponentType<{ onAction: (a: string) => void }>> = {
  decisions: lazy(() => import("./screens/decisions")),
  usage: lazy(() => import("./screens/agents")),
  board: lazy(() => import("./screens/board")),
  bench: lazy(() => import("./screens/bench")),
  workflows: lazy(() => import("./screens/workflows")),
  cron: lazy(() => import("./screens/cron")),
  memory: lazy(() => import("./screens/memory")),
  setup: lazy(() => import("./screens/setup")),
};
const Palette = lazy(() => import("./components/palette"));
const AgentsPanel = lazy(() => import("./components/panel"));
const GateView = lazy(() => import("./components/gate"));
const SideTasks = lazy(() => import("./features/tasks/tasks"));
const SideServers = lazy(() => import("./components/servers").then((m) => ({ default: () => <m.Servers rows={m.useServers()} /> })));
const Refined = lazy(() => import("./features/chat/refined"));
const SessionPick = lazy(() => import("./features/chat/sessionpick"));
const InfoPanel = lazy(() => import("./components/info"));
const SessionSide = lazy(() => import("./components/sessionside").then((m) => ({ default: m.SessionSide })));
const ContextView = lazy(() => import("./features/chat/contextview"));
// The chat itself loads with the first session view: a first visit lands on New session.
const Conversation = lazy(() => import("./features/chat/conversation").then((m) => ({ default: m.Conversation })));
const Composer = lazy(() => import("./features/chat/composer").then((m) => ({ default: m.Composer })));
const Panes = lazy(() => import("./features/split/panes"));
const NewSession = lazy(() => import("./features/chat/newsession").then((m) => ({ default: m.NewSession })));

const ICON: Record<NavId, ShellIcon> = { sessions: "msg", decisions: "inbox", board: "grid", usage: "chart", bench: "gauge", automations: "bolt", memory: "book", settings: "gear" };

// TABS are the phone's bottom bar; More opens the rest of the navigation.
const TABS: NavId[] = ["sessions", "decisions", "board", "usage"];

type Auth = { state: "checking" } | { state: "ok" } | { state: "denied" } | { state: "down"; error: string };

function useAuth(): Auth {
  const [a, set] = useState<Auth>({ state: "checking" });
  useEffect(() => {
    status("/v1/state")
      .then((c) => set(c === 200 ? { state: "ok" } : c === 401 ? { state: "denied" } : { state: "down", error: `HTTP ${c}` }))
      .catch((e) => set({ state: "down", error: String(e) }));
  }, []);
  return a;
}

function Gate({ auth }: { auth: Auth }) {
  if (auth.state === "checking") return null;
  return <Suspense fallback={null}><GateView denied={auth.state === "denied"} error={auth.state === "down" ? auth.error : ""} /></Suspense>;
}

const MACHINE = location.hostname === "localhost" || location.hostname === "127.0.0.1" || location.hostname === "[::1]" ? "This machine" : location.hostname;
const host = () => currentServer() || MACHINE;

// NavLink is one navigation item: its icon and its label, always visible.
function NavLink({ i, v, pending }: { i: NavItem; v: View; pending: number }) {
  return (
    <a href={href(i.view)} onClick={(e) => follow(e, i.view)} aria-current={navActive(i, v) ? "page" : undefined} aria-keyshortcuts={"Alt+" + i.key}
      title={i.label + " (⌥" + i.key + ")"}>
      <I n={ICON[i.id]} /><span class="nl">{i.label}</span>
      {i.id === "decisions" && pending > 0 && <span class="n" aria-label={pending + " open"}>{pending}</span>}
    </a>
  );
}

// Tabs is the phone's bottom bar: Sessions opens the session list, More the rest of the pages.
function Tabs({ v, pending, onSessions, onMore }: { v: View; pending: number; onSessions: () => void; onMore: () => void }) {
  const tabs = NAV.filter((i) => TABS.includes(i.id));
  const more = !tabs.some((i) => navActive(i, v));
  return (
    <nav class="tabbar" aria-label="Pages">
      {tabs.map((i) =>
        i.id === "sessions" ? (
          <button type="button" aria-current={navActive(i, v) ? "page" : undefined} onClick={onSessions}><I n={ICON[i.id]} /><span>{i.label}</span></button>
        ) : (
          <NavLink i={i} v={v} pending={pending} />
        ),
      )}
      <button type="button" aria-current={more ? "page" : undefined} aria-haspopup="dialog" onClick={onMore}><I n="dots" /><span>More</span></button>
    </nav>
  );
}

function Sidebar({ ss, v, cur, pending, conn, sheet, onClose, onPalette }: {
  ss: Sess[]; v: View; cur: string; pending: number; conn: string; sheet: boolean; onClose: () => void; onPalette: () => void;
}) {
  const [mode, setMode] = useState(current);
  const [arch, setArch] = useState(false);
  const compact = sidebarMode(usePref("sidebar", "compact")) === "compact";
  const shown = ss.filter((s) => !s.archived === !arch);
  const archived = ss.length - ss.filter((s) => !s.archived).length;
  const g = groupSessions(shown);
  const row = (s: Sess) => (
    <div class="sessrow">
      <a class="sess" href={href({ name: "session", id: s.id })} onClick={(e) => follow(e, { name: "session", id: s.id })} aria-current={cur === s.id ? "page" : undefined}>
        <span class="t">{s.title}</span>
        <span class="s"><St s={s.status} /><span class="age">{compact || s.status === "done" || s.status === "failed" ? ago(s.active || s.updated) : agentName(s.agent)}</span></span>
      </a>
      <IconButton className="arch" size="sm" icon={<I n="archive" sm />} title={s.archived ? "Unarchive" : "Archive"} label={(s.archived ? "Unarchive " : "Archive ") + s.title}
        onClick={() => archiveSession(s.id, !s.archived).then(() => { if (!s.archived) notifyUndo("Archived", () => void archiveSession(s.id, false).catch(() => {})); }, () => {})} />
    </div>
  );
  const sub = (label: string, list: Sess[]) => !!list.length && <>{!arch && !!g.running.length && <h5>{label}</h5>}{list.map(row)}</>;
  const newBtn = <a class="newbtn" href="#/new" onClick={(e) => follow(e, { name: "new" })} aria-current={cur === "new" ? "page" : undefined}><I n="plus" />New session<Kbd keys="⌥N" /></a>;
  const pages = (
    <nav class="nav" aria-label="Pages">
      {!sheet && compact && <span class="mark-top"><Flame /></span>}
      {GROUPS.map((g) => (
        <div class="navg" role="group" aria-label={g.label}>
          {!compact && <h5>{g.label}</h5>}
          {g.items.map((i) => <NavLink i={i} v={v} pending={pending} />)}
        </div>
      ))}
    </nav>
  );
  const list = (
    <div class="side-list">
      <div class="grp">
        <h4><I n="server" sm />{arch ? "Archived" : host()}<span class="sp" /><span class="mono">{shown.length}</span>
          {(!!archived || arch) && <Button variant="quiet" size="sm" className="lnk" aria-pressed={arch} onClick={() => setArch(!arch)}>{arch ? "Show active" : `Archived ${archived}`}</Button>}
        </h4>
        {!shown.length && <p class="muted-empty">{arch ? "No archived sessions." : "No sessions yet."}</p>}
        {sub("Running", g.running)}
        {sub("Recent", g.recent)}
      </div>
      <Suspense fallback={null}><SideTasks /></Suspense>
      <Suspense fallback={null}><SideServers /></Suspense>
    </div>
  );
  const foot = (
    <div class="foot">
      <span class={"st conn " + (conn === "connected" ? "done" : "need")}>{conn === "connected" ? "live" : conn}</span>
      <span class="sp" />
      <Button variant="quiet" size="sm" onClick={onPalette} aria-label="Command palette" aria-keyshortcuts="Meta+K"><Kbd keys="⌘K" /></Button>
      <IconButton size="sm" label={mode === "dark" ? "Light mode" : "Dark mode"} title="Toggle theme" onClick={() => setMode(toggleTheme())} icon={<I n={mode === "dark" ? "sun" : "moon"} />} />
    </div>
  );
  const head = (
    <div class="brand">
      {!compact && <Flame />}{compact ? "Sessions" : "smithy"}<span class="sp" />
      {sheet && <IconButton size="sm" label="Close sessions" onClick={onClose} icon={<I n="x" />} />}
    </div>
  );
  const full = <>{head}{newBtn}{pages}{list}{foot}</>;
  return (
    <aside class={"side" + (sheet ? " sheet" : "") + (compact ? " compact" : "")} aria-label="Sessions" onClick={(e) => (e.target as HTMLElement).closest("a") && onClose()}>
      <div class="grab" />
      {compact ? <>{pages}<div class="side-main">{head}{newBtn}{list}{foot}</div></> : full}
    </aside>
  );
}

function useClock(): string {
  const [t, set] = useState(() => clock(new Date()));
  useEffect(() => {
    const i = setInterval(() => set(clock(new Date())), 10000);
    return () => clearInterval(i);
  }, []);
  return t;
}

function App() {
  const now = useClock();
  const [pick, setPick] = useState(false);
  const [note, setNote] = useState("");
  const [shim, setShim] = useState(0);
  const v = useView();
  const auth = useAuth();
  const l = useLive();
  const [pal, setPal] = useState(false);
  const [accent, setAccent] = useState<ThemeName>("steel");
  const [palUsed, setPalUsed] = useState(false);
  const [sheet, setSheet] = useState<"" | "side" | "rail" | "more">("");
  const [collapsed, setCollapsed] = useState(() => pref("side", "open") === "closed");
  const toggleSide = () => setCollapsed((c) => (setPref("side", c ? "open" : "closed"), !c));
  const [railOn, setRailOn] = useState(() => pref("rail", "open") !== "closed");
  const toggleRail = () => setRailOn((o) => (setPref("rail", o ? "closed" : "open"), !o));
  const [notes, setNotes] = useState<Record<string, Comment[]>>({});
  const [info, setInfo] = useState<Info | null>(null);
  const [detail, setDetail] = useState<Detail>("expandable");
  const [ctxOpen, setCtxOpen] = useState(false);
  const ss = list(l.store);
  const [f, setF] = useState(0);
  const ids = v.name === "session" ? v.id.split("+") : [];
  const sid = ids[f] ?? ids[0] ?? "";
  const s = sid ? l.store.sessions[sid] : undefined;
  const decs = useMemo(() => Object.fromEntries(l.store.decisions.map((d) => [d.id, d])), [l.store.decisions]);
  const pend = open(l.store);
  const diff = s ? l.store.diffs[s.id] : undefined;
  const t = useMemo(() => totals(parse(diff?.patch ?? "")), [diff?.patch]);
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
    loadAccent(api).then(setAccent).catch(() => {});
    if (!location.hash.replace(/^#\/?/, ""))
      get("/v1/setup").then((x) => !x.chosen && go({ name: "setup" })).catch(() => {});
  }, [auth.state]);
  useEffect(() => (setSheet(""), setNote(""), setPal(false)), [v]);

  const onAction = (a: string, arg = "") => {
    if (a === "new") go({ name: "new" });
    else if (a.startsWith("sidebar:")) setPref("sidebar", a.slice(8));
    else if (a === "panel:left") toggleSide();
    else if (a === "panel:right") toggleRail();
    else import("./features/chat/slash").then((m) => m.run(a, arg, { s, pend, log: l.store.log, detail, setPick, setNote, setAccent, setDetail, setInfo, showTend: () => setSheet("rail"), shimmer: () => setShim((n) => n + 1), openContext: () => setCtxOpen(true) }));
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
        const p = NAV.find((x) => "Digit" + x.key === e.code);
        if (p) {
          e.preventDefault();
          go(p.view);
        }
      } else if (e.key === "Escape" && sheet) setSheet("");
      else if (e.key === "Enter" && document.activeElement === document.body) {
        const b = document.querySelector<HTMLButtonElement>(".conv .decide [data-primary]");
        if (b) {
          e.preventDefault();
          b.click();
        }
      }
    };
    addEventListener("keydown", on);
    return () => removeEventListener("keydown", on);
  }, [sheet]);

  if (auth.state !== "ok") return <Gate auth={auth} />;

  const title = v.name === "session" ? s?.title ?? "Session" : v.name === "new" ? "New session" : PAGES.find((p) => p.id === v.name)!.label;
  // The side panel belongs to a session: its context, changes, decisions, agents, Tend and cost.
  const rail = !!s;
  const railBody = s && (
    <Suspense fallback={null}>
      <SessionSide store={l.store} s={s} report={report ?? undefined} onContext={() => setCtxOpen(true)} />
      <Changes diff={diff} comments={mine} onComment={(c) => setNotes({ ...notes, [sid]: [...mine, c] })} onDrop={(c) => setNotes({ ...notes, [sid]: mine.filter((x) => x !== c) })} />
      <Decisions list={l.store.decisions.filter((d) => d.session === s.id || (!d.session && d.answer == null))} sessions={l.store.sessions} />
      <AgentsPanel store={l.store} project={s.dir} cur={s.id} host={host()} />
    </Suspense>
  );
  const delta = (cls: string) =>
    s && (
      <Button variant="secondary" size="sm" className={"delta " + cls} onClick={() => setSheet("rail")} aria-label={`Changes: ${t.add} added, ${t.del} removed`}>
        <span class="dl">changes</span><span class="plus">+{t.add}</span><span class="minus">−{t.del}</span>
      </Button>
    );

  let center;
  if (v.name === "new") center = <Suspense fallback={null}><NewSession setup={l.setup} recent={ss} host={host()} shimmer={shim} onAction={onAction} /></Suspense>;
  else if (v.name === "session")
    center = <Suspense fallback={null}><Panes ids={ids} f={f} setF={setF} pane={(id) => {
    const s = l.store.sessions[id];
    const mine = notes[id] ?? [];
    return s && (
      <Suspense fallback={null}>
        <Conversation key={s.id} s={s} detail={detail} items={l.store.convo[s.id] ?? []} decisions={decs} loose={s.status === "working" || s.status === "needs_you" ? pend.filter((d) => !d.session) : []}
          extra={[<Suspense fallback={null}><Refined s={s} items={l.store.convo[s.id]} /></Suspense>]} />
        <Composer
          placeholder={`Reply to ${agentName(s.agent)}`}
          skills={skills}
          paths={l.setup?.paths}
          agent={s.agent}
          shimmer={shim}
          tele={telemetry(l.store.ctx?.[s.id], (id == sid && report?.window) || 0, l.store.cache?.[s.id])}
          working={s.status === "working" || s.status === "needs_you"}
          onStop={() => stopSession(s.id).catch(() => {})}
          onAction={onAction}
          onShell={currentServer() ? undefined : async (cmd, bg) => {
            await (await import("./lib/actions")).runShell(s.id, cmd, bg);
          }}
          onImage={currentServer() ? undefined : async (f) => (await import("./lib/actions")).uploadImage(f)}
          above={!!mine.length && <div class="cmts"><span class="tag"><I n="pen" />{mine.length} diff comment{mine.length > 1 ? "s" : ""} go with this message</span></div>}
          onSend={async (text) => {
            await sendMessage(s.id, withComments(text, mine));
            setNotes({ ...notes, [id]: [] });
            return "";
          }}
          pills={
            <>
              <Button variant="quiet" size="sm" className="pill" aria-haspopup="dialog" title="Model and effort (/model, /effort)" onClick={() => setPick(true)}>
                <I n="term" />{agentName(s.agent)}<span class="hide-s t3">{(s.model || "default") + (s.effort ? " · " + s.effort : "")}</span>
              </Button>
              {s.goal && <span class="pill" title={s.goal}>goal {s.goal_state || "on"}</span>}
            </>
          }
        />
      </Suspense>
    );}} /></Suspense>;
  else {
    const P = PAGE[v.name];
    center = <div class="scroll"><Suspense fallback={null}><P onAction={onAction} /></Suspense></div>;
  }

  return (
    <div class={"app" + (rail && railOn ? " with-rail" : "") + (collapsed ? " collapsed" : "")}>
      <a class="skip" href="#main" onClick={(e) => (e.preventDefault(), document.getElementById("main")?.focus())}>Skip to content</a>
      <header class="top">
        <IconButton size="sm" label="Sessions" onClick={() => setSheet("side")} icon={<I n="menu" />} />
        <h1>{title}</h1>
        {s && <St s={s.status} />}
        {delta("")}
      </header>
      {sheet === "side" && <div class="scrim for-side" onClick={() => setSheet("")} />}
      <Sidebar ss={ss} v={v} cur={sid || v.name} pending={pend.length} conn={l.conn} sheet={sheet === "side"} onClose={() => setSheet("")}
        onPalette={() => (setPalUsed(true), setPal(true))} />
      <main class="main" id="main" tabIndex={-1}>
        <div class="meta-bar">
          <IconButton size="sm" className="side-toggle" label={collapsed ? "Show sidebar" : "Hide sidebar"} title={(collapsed ? "Show" : "Hide") + " sidebar (⌥[)"}
            aria-pressed={!collapsed} aria-keyshortcuts="Alt+[" onClick={toggleSide} icon={<I n="panel" />} />
          <h1>{title}</h1>
          {s ? <St s={s.status} /> : <span class={"st " + (l.conn === "connected" ? "done" : "need")}>{l.conn === "connected" ? "live" : l.conn}</span>}
          {note && <span class="t3 note" role="status" onClick={() => setNote("")}>{note}</span>}
          <span class="sp" />
          {s && <span class="tag" title={"Runs on " + host()}><I n="server" sm /><span class="mono">{host()}</span></span>}
          {delta("rail-btn")}
          {s && (s.status === "working" || s.status === "needs_you") && (
            <Button size="sm" onClick={() => stopSession(s.id).catch(() => {})}>Stop<Kbd keys="esc" variant="ghost" /></Button>
          )}
          <span class="mono t3 clock" aria-label="Time">{now}</span>
          {rail && (
            <IconButton size="sm" className="rail-toggle" label={railOn ? "Hide side panel" : "Show side panel"} title={(railOn ? "Hide" : "Show") + " side panel (⌥])"}
              aria-pressed={railOn} aria-keyshortcuts="Alt+]" onClick={toggleRail} icon={<I n="panel" />} />
          )}
        </div>
        {center}
      </main>
      {v.name !== "session" && <Tabs v={v} pending={pend.length} onSessions={() => setSheet("side")} onMore={() => setSheet("more")} />}
      {sheet === "more" && (
        <>
          <div class="scrim" onClick={() => setSheet("")} />
          <nav class="more sheet" aria-label="More pages" onClick={(e) => (e.target as HTMLElement).closest("a") && setSheet("")}>
            <div class="grab" />
            {GROUPS.map((g) => {
              const rest = g.items.filter((i) => !TABS.includes(i.id));
              return !!rest.length && <div class="navg" role="group" aria-label={g.label}><h5>{g.label}</h5>{rest.map((i) => <NavLink i={i} v={v} pending={pend.length} />)}</div>;
            })}
          </nav>
        </>
      )}
      {rail && sheet !== "rail" && <aside class="rail" aria-label="Changes and decisions">{railBody}</aside>}
      {sheet === "rail" && (
        <>
          <div class="scrim" onClick={() => setSheet("")} />
          <aside class="rail sheet" aria-label="Changes and decisions"><div class="grab" />{railBody}</aside>
        </>
      )}
      {pick && s && (
        <Suspense fallback={null}>
          <SessionPick s={s} open={pick} onClose={() => setPick(false)} onTop={() => setShim((n) => n + 1)} />
        </Suspense>
      )}
      {ctxOpen && s && (
        <Suspense fallback={null}>
          <ContextView c={l.store.ctx?.[s.id]} cache={l.store.cache?.[s.id]} report={report} onClose={() => setCtxOpen(false)} />
        </Suspense>
      )}
      {info && (
        <Suspense fallback={null}>
          <InfoPanel info={info} onClose={() => setInfo(null)} />
        </Suspense>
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
initAuth();
render(<App />, document.getElementById("app")!);

if (import.meta.env.PROD && "serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js").catch(() => {});
