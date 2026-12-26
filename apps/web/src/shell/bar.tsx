// The bar: where you are at the left (home, machine, project), your bots and sessions in the middle,
// and what the machine has to tell you at the right. Every menu is one Pop, one open at a time.
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { statusLine, useServers } from "../components/servers";
import { Mark } from "../components/mark";
import { shortPR } from "../components/ui";
import { DecisionRow } from "../kit/decision";
import { Btn, Dial, Harness, I, type Icon, Pop, Row, Switch, Who } from "../kit/kit";
import { currentServer, pickServer } from "../lib/auth";
import { keys } from "../lib/keys";
import { type Budget, loadBudget } from "../lib/budget";
import { newsIcon, openNews, readNews, useNews } from "../lib/news";
import type { Live } from "../lib/live";
import { fails } from "../lib/notify";
import { loadProjects, type ProjectList, scratch } from "../lib/projects";
import { href, type View } from "../lib/router";
import { current, setCurrent } from "../lib/scope";
import { setAuto, useServices } from "../lib/services";
import { ago, open, place, type Sess, sessions } from "../lib/store";
import { current as mode, toggleTheme } from "../lib/theme";
import { Dock } from "./dock";
import { host } from "./host";
import { full, Limits, useLimits } from "./limits";
import { PAGES } from "./pages";

const Tasks = lazy(() => import("../features/tasks/tasks"));

type P = {
  v: View;
  loc: string;
  w: number;
  s?: Sess;
  live: Live;
  cold: boolean;
  pop: string;
  setPop: (p: string) => void;
  pin: boolean;
  setPin: (on: boolean) => void;
  search: () => void;
};
export function Bar({ v, loc, w, s, live, cold, pop, setPop, pin, setPin, search }: P) {
  const flip = (k: string) => () => setPop(pop === k ? "" : k);
  const shut = () => setPop("");
  const pend = open(live.store);
  const lim = useLimits(live);
  const news = useNews();
  const unread = news.filter((n) => !n.read).length;
  const phone = w <= 720;
  const top = [...lim].sort((a, b) => full(b) - full(a));
  const talk = s && phone ? s.bot || s.title : "";
  const where = s ? place(s) : current().split("/").filter(Boolean).pop();
  return (
    <header class="bar" data-tauri-drag-region>
      <div class="l">
        {s && (
          <a class="ib only-phone" aria-label="Back" href="#/new">
            <I n="back" />
          </a>
        )}
        <div class="cps">
          <a
            class="cb brand"
            title="Home"
            aria-label="Home"
            href="#/new"
            aria-current={v.name === "new" ? "page" : undefined}
          >
            <span class="logo">
              <Mark />
            </span>
          </a>
          <span class="an">
            <button
              type="button"
              class="cb host"
              aria-label={[talk, cold && "Not connected", where && "Project " + where, (where ? "on " : "") + host()]
                .filter(Boolean)
                .join(", ")}
              aria-expanded={pop === "host"}
              onClick={flip("host")}
            >
              {s && phone ? (
                <>
                  <Who bot={s.bot} agent={s.agent} z={26} />
                  <span class="cut">{s.bot || s.title}</span>
                </>
              ) : (
                <>
                  <i class={`dot ${cold ? "lost" : "live"}`} />
                  <span class="cut">{cold ? "Not connected" : where || host()}</span>
                  <I n="chev" z={13} />
                </>
              )}
            </button>
            <Pop open={pop === "host"} close={shut} at="start" w={300}>
              <Places live={live} shut={shut} />
            </Pop>
          </span>
        </div>
      </div>
      <Dock loc={loc} s={s} w={w} live={live} pop={pop} setPop={setPop} pin={pin} setPin={setPin} />
      <div class="r">
        <div class="cps">
          {lim.length > 0 && (
            <span class="an lims">
              <button
                type="button"
                class="cb limb"
                title="Limits"
                aria-label={
                  "Subscriptions" +
                  (top[0] && full(top[0]) >= 0 ? `: ${top[0].agent} at ${Math.round(full(top[0]))}%` : "")
                }
                aria-expanded={pop === "lim"}
                onClick={flip("lim")}
              >
                <span class="dials">
                  {(w >= 1360 ? lim.slice(0, 4) : top.slice(0, 1)).map((l) => (
                    <Dial key={l.agent} v={full(l)} z={26}>
                      <Harness a={l.agent} z={24.4} />
                    </Dial>
                  ))}
                </span>
              </button>
              <Pop open={pop === "lim"} close={shut} at="end" w={440}>
                <h3>Subscriptions</h3>
                <Limits of={lim} />
                <div class="foot">
                  <Spent />
                  <span class="sp" />
                  <a class="btn" href="#/usage">
                    Usage
                  </a>
                </div>
              </Pop>
            </span>
          )}
          <span class="an">
            <button
              type="button"
              class="cb"
              title="Inbox"
              aria-label={`Inbox, ${pend.length} waiting on you, ${unread} unread`}
              aria-expanded={pop === "inbox"}
              onClick={flip("inbox")}
            >
              <I n="inbox" z={18} />
              {pend.length > 0 ? <span class="pill">{pend.length}</span> : unread > 0 && <span class="pill dotp" />}
            </button>
            <Pop open={pop === "inbox"} close={shut} at="end" w={440}>
              <h3>Waiting on you</h3>
              {pend.slice(0, 5).map((d) => (
                <DecisionRow key={d.id} d={d} sessions={live.store.sessions} />
              ))}
              {!pend.length && <p class="nil">Nothing waits on you.</p>}
              <h3>News</h3>
              {news.slice(0, 8).map((n) => (
                <Row
                  key={n.id}
                  cls={n.read ? "" : "new"}
                  lead={
                    <span class="ic">
                      <I n={newsIcon(n.kind)} />
                    </span>
                  }
                  t={shortPR(n.title)}
                  d={n.text?.split("\n")[0]}
                  on={() => (shut(), openNews(n))}
                  right={<span class="t3">{ago(n.time)}</span>}
                />
              ))}
              {!news.length && <p class="nil">What finishes, fails or merges lands here.</p>}
              <div class="foot">
                <a class="btn" href="#/decisions">
                  <I n="inbox" z={16} />
                  All decisions
                </a>
                {unread > 0 && (
                  <Btn k="g" i="check" on={() => void readNews([])}>
                    Mark all read
                  </Btn>
                )}
              </div>
            </Pop>
          </span>
          <button type="button" class="cb" aria-label="Search" title={"Search " + keys("mod+K")} onClick={search}>
            <I n="search" z={18} />
          </button>
          <span class="an">
            <button
              type="button"
              class="cb"
              title="More"
              aria-label="Everything else"
              aria-expanded={pop === "all"}
              onClick={flip("all")}
            >
              <I n="grid" z={18} />
            </button>
            <Pop open={pop === "all"} close={shut} at="end" w={372} cls="all">
              <All v={v} live={live} />
            </Pop>
          </span>
        </div>
      </div>
    </header>
  );
}

// Places is which machine and which project: the saved servers and the folders you work in.
const MENU = 6;
function Places({ live, shut }: { live: Live; shut: () => void }) {
  const [l, retry] = useServers();
  const [ps, setPs] = useState<ProjectList | null>(null);
  useEffect(() => void loadProjects().then(setPs, () => {}), []);
  const here = currentServer();
  const n = sessions(live.store).filter((s) => s.status === "working").length;
  const asks = open(live.store);
  const state = n ? `Live, ${n} working` : "Live";
  // The projects you added, else the ones your sessions ran in, without the folders made for a while.
  const all = ps?.projects.length ? ps.projects : (ps?.known ?? []);
  const mine = all.filter((x) => !scratch(x.dir));
  const pick = (name: string) => (shut(), pickServer(name));
  return (
    <>
      <h3>Servers</h3>
      <Row
        lead={<i class="ok" />}
        t="This machine"
        d={here ? "Switch to it" : state}
        on={here ? () => pick("") : undefined}
      />
      {l?.servers.map((s) => (
        <Row
          key={s.name}
          lead={<i class={s.online ? "ok" : "off"} />}
          t={s.name}
          d={here === s.name ? state : s.online ? statusLine(s) : "Not reachable. Click to try again"}
          on={here === s.name ? undefined : s.online ? () => pick(s.name) : retry}
        />
      ))}
      <h3>Projects</h3>
      <div class="ls">
        {mine.slice(0, MENU).map((p) => {
          const wait = asks.filter((d) => live.store.sessions[d.session]?.dir === p.dir).length;
          return (
            <Row
              key={p.dir}
              cls={current() === p.dir ? "cur" : ""}
              lead={<I n="folder" />}
              t={p.name}
              d={
                wait
                  ? `${wait} waiting on you`
                  : p.dir === ps?.default
                    ? "The default"
                    : p.dir.replace(/^\/(Users|home)\/[^/]+/, "~")
              }
              on={() => {
                shut();
                setCurrent(p.dir);
                location.hash = "#/projects/@current";
              }}
            />
          );
        })}
      </div>
      {ps && !mine.length && <p class="nil">None yet.</p>}
      {all.length > Math.min(mine.length, MENU) && (
        <a class="lk host-all" href="#/projects">
          {all.length > 1 ? `All ${all.length} folders` : "See the folder"}
        </a>
      )}
      <div class="foot">
        <a class="btn" href="#/projects">
          <I n="plus" z={16} />
          Project
        </a>
        <a class="btn" href="#/setup/servers">
          <I n="server" z={16} />
          Server
        </a>
      </div>
    </>
  );
}

function Spent() {
  const [b, set] = useState<Budget | null>(null);
  useEffect(() => void loadBudget().then(set, () => {}), []);
  if (!b) return <span class="t3 s13" />;
  return (
    <span class="t3 s13">
      ${b.today.toFixed(2)}
      {b.cap != null ? ` of $${b.cap.toFixed(0)} spent today` : " spent today"}
    </span>
  );
}

function All({ v, live }: { v: View; live: Live }) {
  const s = useServices();
  const [m, setM] = useState(mode);
  const n = sessions(live.store).filter((x) => x.status === "working").length;
  return (
    <>
      <div class="apps">
        {PAGES.map(([p, t, i]) => (
          <a key={p} href={href({ name: p })} aria-current={v.name === p ? "page" : undefined}>
            <span>
              <I n={i} z={20} />
            </span>
            {t}
          </a>
        ))}
      </div>
      {s && (
        <div class="line">
          <span class="tx">
            <b>Auto</b>
            <span class="d">
              {s.auto.enabled && s.auto.running ? `${s.auto.running} running` : "Starts tasks and merges when green"}
            </span>
          </span>
          <Switch
            on={s.auto.enabled}
            set={(on) => void setAuto(on).catch(fails("Could not change auto"))}
            label="Auto"
          />
        </div>
      )}
      <div class="line">
        <span class="tx">
          <b>Today</b>
          <span class="d">
            {n} working, <Spent />
          </span>
        </span>
        <a class="btn" href="#/usage">
          Usage
        </a>
      </div>
      <Suspense fallback={null}>
        <Tasks />
      </Suspense>
      <div class="foot">
        <a class="btn" href="#/setup">
          <I n="settings" z={16} />
          Settings
        </a>
        <span class="sp" />
        <button type="button" class="ib" aria-label="Light or dark" onClick={() => setM(toggleTheme())}>
          <I n={m === "dark" ? "sun" : "moon"} />
        </button>
      </div>
    </>
  );
}

const TABS: [View["name"] & ("new" | "sessions" | "decisions" | "bots"), string, Icon][] = [
  ["new", "Home", "home"],
  ["sessions", "Code", "terminal"],
  ["decisions", "Decisions", "inbox"],
  ["bots", "Bots", "bot"],
];
/** Tabs is the phone's bar at the bottom. */
export const Tabs = ({ v, pending }: { v: View; pending: number }) => (
  <nav class="tabs only-phone" aria-label="Main">
    {TABS.map(([p, t, i]) => (
      <a key={p} href={href({ name: p })} aria-current={v.name === p ? "page" : undefined}>
        <I n={i} z={21} />
        {t}
        {p === "decisions" && pending > 0 && <span class="pill">{pending}</span>}
      </a>
    ))}
  </nav>
);
