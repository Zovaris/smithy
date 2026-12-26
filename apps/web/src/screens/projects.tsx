import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { useHashLocation } from "wouter-preact/use-hash-location";
import { Loading } from "../components/loading";
import { useWork, WorkRows } from "../components/work";
import { Badge, Box, Btn, Empty, Face, Fold, Glide, I, Menu, Page, Row, Search, Who } from "../kit/kit";
import { look } from "../shell/list";
import { branchOf, perDay, spent } from "../lib/ledger";
import { useLive } from "../lib/live";
import { fails, tell } from "../lib/notify";
import {
  addProject,
  currentOf,
  loadProjects,
  nestKnown,
  removeProject,
  scratch,
  type Known,
  type ProjectList,
} from "../lib/projects";
import { go } from "../lib/router";
import { current, inside, projectName, setCurrent } from "../lib/scope";
import { bytes, loadWorktrees } from "../lib/storage";
import { plural } from "../lib/text";
import { ago, sessions, type Sess } from "../lib/store";
import { usd } from "../lib/stats";
import type { StorageRepo } from "../lib/api.gen";
import { loadCron, type CronList } from "../lib/workflows";
import { SessionRow } from "./sessions";
import "./projects.css";

const FolderPicker = lazy(() => import("../components/folderpicker"));

export const projectHref = (dir: string) => "#/projects/" + encodeURIComponent(dir);
const short = (dir: string) => dir.replace(/^\/(Users|home)\/[^/]+/, "~");

/** projectAt is the folder the address names: #/projects/<dir>, or @current for the project in use. */
export function projectAt(loc: string, cur: string): string {
  const rest = loc.replace(/^#?\/?projects\/?/, "").split("?")[0];
  if (!rest) return "";
  if (rest === "@current") return cur;
  try {
    return decodeURIComponent(rest);
  } catch {
    return rest;
  }
}

const Spark = ({ v }: { v: number[] }) => {
  const max = Math.max(1, ...v);
  const n = v.reduce((a, b) => a + b, 0);
  return (
    <span class="spk" role="img" aria-label={`${plural(n, "session", "sessions")} in the last 14 days`}>
      {v.map((x, i) => (
        <i key={i} class={x ? "in" : ""} style={{ height: `${Math.max(8, (x / max) * 100)}%` }} />
      ))}
    </span>
  );
};

function useProjects() {
  const [l, setL] = useState<ProjectList | null>(null);
  const [err, setErr] = useState("");
  const [cur, setCur] = useState(current);
  const load = () => {
    setErr("");
    loadProjects().then(setL, (e) => setErr(String(e.message ?? e)));
  };
  useEffect(load, []);
  const known = l?.known ?? [];
  const use = (dir: string) => (setCurrent(dir), setCur(dir));
  const makeDefault = (dir: string) => {
    use(dir);
    addProject(dir, true).then((n) => {
      setL(n);
      tell({ k: "ok", t: `${projectName(dir)} is the default`, d: "New sessions start there." });
    }, fails("Could not make it the default"));
  };
  // Taking a project off the list only hides it, so it happens at once, with Undo.
  const remove = (dir: string) => {
    const was = current() === dir;
    removeProject(dir).then((n) => {
      setL(n);
      if (was) use("");
      tell({
        k: "ok",
        t: `${projectName(dir)} is off the list`,
        d: "The folder stays where it is.",
        act: [
          "Undo",
          () =>
            void addProject(dir, was).then((m) => {
              setL(m);
              if (was) use(dir);
            }, fails("Could not add it back")),
        ],
      });
    }, fails("Could not remove it"));
  };
  const add = (dir: string, def: boolean) =>
    addProject(dir, def).then(
      (n) => {
        setL(n);
        if (def) use(dir);
        tell({ k: "ok", t: `${projectName(dir)} added` });
        return "";
      },
      (e) => String(e.message ?? e),
    );
  return { l, err, load, known, here: currentOf(known, cur), use, makeDefault, remove, add };
}

type Api = ReturnType<typeof useProjects>;

const menuOf = (k: { dir: string }, p: Api) => [
  ["plus", "New session here", () => (p.use(k.dir), go({ name: "new" }))] as const,
  ...(k.dir === p.here ? [] : [["check", "Make it the default", () => p.makeDefault(k.dir)] as const]),
  ["trash", "Take it off the list", () => p.remove(k.dir), true] as const,
];

export default function Projects() {
  const [loc] = useHashLocation();
  const p = useProjects();
  const dir = projectAt(loc, current());
  return dir ? <Project dir={dir} p={p} /> : <List p={p} />;
}

// List is every project the daemon knows, last active first, with its repos after their folder.
function List({ p }: { p: Api }) {
  const live = useLive();
  const [browse, setBrowse] = useState(false);
  const [hidden, setHidden] = useState(false);
  const [q, setQ] = useState("");
  const ss = sessions(live.store);
  const now = Date.now();
  const off = p.l?.hidden ?? [];
  const card = (k: Known) => {
    const mine = ss.filter((s) => inside(s.dir, k.dir) && !s.archived);
    const on = mine.filter((s) => !s.parent && (s.status === "working" || s.status === "needs_you"));
    const bots = [...new Set(mine.flatMap((s) => (s.bot ? [s.bot] : [])))];
    const branch = branchOf(ss, live.store.changes, k.dir);
    const cost = spent(ss, k.dir, now);
    return (
      <section key={k.dir} aria-label={k.name}>
        <a class="top pj-top" href={projectHref(k.dir)}>
          <span class="tx">
            <b>
              {k.name}
              {k.dir === p.here && <Badge>default</Badge>}
            </b>
            <span class="d">
              {short(k.dir)}
              {branch ? `, on ${branch}` : k.git === false && !k.repos?.length ? ", not a git repository" : ""}
              {k.parent ? `, in ${projectName(k.parent)}` : ""}
              {k.repos?.length ? `, ${plural(k.repos.length, "repository", "repositories")}` : ""}
            </span>
          </span>
          <Spark v={perDay(ss, k.dir, now)} />
        </a>
        <div class="mid">
          {on.slice(0, 3).map((s) => (
            <a key={s.id} class="chip2" href={"#/s/" + encodeURIComponent(s.id)}>
              <Who bot={s.bot} agent={s.agent} z={22} state={look(s)} />
              <span class="cut">{s.title || "New session"}</span>
              <Badge k={s.status === "needs_you" ? "wait" : "ember"}>
                {s.status === "needs_you" ? "needs you" : "working"}
              </Badge>
            </a>
          ))}
          {!on.length && <span class="t3">{k.last ? `Quiet, last used ${ago(k.last)}` : "Not used yet"}</span>}
        </div>
        <div class="low">
          {!!bots.length && (
            <span class="stack">
              {bots.slice(0, 5).map((b) => (
                <Face key={b} n={b} z={26} />
              ))}
            </span>
          )}
          <span class="t3">
            {plural(mine.length, "session", "sessions")}, {usd(cost)} in 7 days
          </span>
          <span class="sp" />
          <Menu
            label={"More for " + k.name}
            of={menuOf(k, p).map((x) => [...x] as [any, string, () => void, boolean?])}
          />
        </div>
      </section>
    );
  };
  const all = nestKnown(p.known).map(({ k }) => k);
  const found = all.filter((k) => (k.name + " " + k.dir).toLowerCase().includes(q.trim().toLowerCase()));
  // A project used in the last two weeks has a card; the rest, and the folders made for a while, a row.
  const busy = (k: Known) =>
    k.dir === p.here || (!scratch(k.dir) && !!k.last && now - Date.parse(k.last) < 14 * 86400e3);
  const quiet = found.filter((k) => !busy(k));
  return (
    <Page t="Projects" tools={all.length > 4 && <Search v={q} set={setQ} label="Search projects" />}>
      {p.err && (
        <Empty i="warn" t="Could not read the projects" d={p.err}>
          <Btn i="turn" on={p.load}>
            Try again
          </Btn>
        </Empty>
      )}
      {!p.l && !p.err && <Loading page={false} label="Reading the projects" />}
      {p.l && !p.known.length && (
        <Empty
          i="folder"
          t="No projects yet"
          d="A project is a folder with your code. Sessions and bots work inside it."
        >
          <Btn k="p" i="plus" on={() => setBrowse(true)}>
            Add a folder
          </Btn>
        </Empty>
      )}
      {!!p.known.length && (
        <div class="projs pj-grid">
          {found.filter(busy).map(card)}
          {!q.trim() && (
            <button type="button" class="addp" onClick={() => setBrowse(true)}>
              <I n="plus" z={20} />
              Add a folder
            </button>
          )}
        </div>
      )}
      {!!all.length && !found.length && <Empty i="search" t="No project has that name" d="Try another word." />}
      {!!quiet.length && (
        <Box t={found.some(busy) ? "Other folders" : "Folders"} r={<span class="t3">{quiet.length}</span>}>
          {quiet.map((k) => (
            <Row
              key={k.dir}
              href={projectHref(k.dir)}
              lead={<I n="folder" />}
              t={k.name}
              d={short(k.dir)}
              right={
                <>
                  <span class="t3">{k.last ? ago(k.last) : "Not used yet"}</span>
                  <Menu
                    label={"More for " + k.name}
                    of={menuOf(k, p).map((x) => [...x] as [any, string, () => void, boolean?])}
                  />
                </>
              }
            />
          ))}
        </Box>
      )}
      {!!off.length && (
        <div class="pj-hidden">
          <button type="button" class="btn g" aria-expanded={hidden} onClick={() => setHidden(!hidden)}>
            <I n={hidden ? "off" : "eye"} z={16} />
            {plural(off.length, "folder", "folders")} off the list
          </button>
          <Fold open={hidden}>
            <Box>
              {off.map((d) => (
                <Row
                  key={d}
                  lead={<I n="folder" />}
                  t={projectName(d)}
                  d={short(d)}
                  right={
                    <Btn i="undo" on={() => void p.add(d, false).then((e) => e && fails("Could not add it back")(e))}>
                      Show again
                    </Btn>
                  }
                />
              ))}
            </Box>
          </Fold>
        </div>
      )}
      {browse && (
        <Suspense fallback={null}>
          <FolderPicker open={browse} host="" onPick={p.add} onClose={() => setBrowse(false)} />
        </Suspense>
      )}
    </Page>
  );
}

// Who needs you first, then who works, then the last used: the order of the row of faces.
const rank = (s: Sess) => (s.status === "needs_you" ? 0 : s.status === "working" ? 1 : 2);
const TABS = ["Sessions", "Pull requests", "Bots", "Automations", "Worktrees"] as const;

// Project is one project: where it is, what happens in it and what belongs to it.
function Project({ dir, p }: { dir: string; p: Api }) {
  const live = useLive();
  const [tab, setTab] = useState<(typeof TABS)[number]>("Sessions");
  const { w, err: werr } = useWork(dir);
  const ss = sessions(live.store);
  const now = Date.now();
  const mine = ss
    .filter((s) => inside(s.dir, dir) && !s.archived && !s.parent && !s.cut_to)
    .sort((a, b) => rank(a) - rank(b) || (b.active || b.updated).localeCompare(a.active || a.updated));
  const code = mine.filter((s) => !s.bot);
  const bots = [...new Set(mine.flatMap((s) => (s.bot ? [s.bot] : [])))];
  const k = p.known.find((x) => x.dir === dir);
  const branch = branchOf(ss, live.store.changes, dir);
  const open = w?.prs.filter((x) => x.state === "OPEN").length;
  const name = k?.name ?? projectName(dir);
  if (p.l && !k)
    return (
      <Page t={name} up="#/projects">
        <Empty i="folder" t="This folder is not on the list" d={short(dir)}>
          <Btn k="p" i="plus" on={() => void p.add(dir, false).then((e) => e && fails("Could not add it")(e))}>
            Add it
          </Btn>
        </Empty>
      </Page>
    );
  return (
    <Page
      t={name}
      up="#/projects"
      tools={
        <>
          {dir === p.here && <Badge>default</Badge>}
          <Menu
            label={"More for " + name}
            of={menuOf({ dir }, p).map((x) => [...x] as [any, string, () => void, boolean?])}
          />
        </>
      }
    >
      <div class="phead">
        <span class="t3 pj-path">
          <I n="folder" z={15} />
          {short(dir)}
        </span>
        {(branch || k?.git === false) && (
          <span class="t3">
            <I n="branch" z={15} />
            {branch || "Not a git repository"}
          </span>
        )}
      </div>
      <div class="now5 four">
        <button type="button" onClick={() => setTab("Sessions")}>
          <b>{code.length}</b>
          <span>Sessions</span>
        </button>
        <button type="button" onClick={() => setTab("Pull requests")}>
          <b>{open ?? "-"}</b>
          <span>Open pull requests</span>
        </button>
        <button type="button" onClick={() => go({ name: "usage" })}>
          <b>{usd(spent(ss, dir, now))}</b>
          <span>Spent in 7 days</span>
        </button>
        <button type="button" disabled>
          <Spark v={perDay(ss, dir, now)} />
          <span>Last 14 days</span>
        </button>
      </div>
      <div class="bar2">
        <Glide cls="seg pj-tabs" label="What to show">
          {TABS.map((t) => (
            <button type="button" key={t} aria-pressed={tab === t} onClick={() => setTab(t)}>
              {t}
            </button>
          ))}
        </Glide>
        <span class="sp" />
        <Btn k="p" i="plus" on={() => (p.use(dir), go({ name: "new" }))}>
          New session
        </Btn>
      </div>
      {tab === "Sessions" &&
        (code.length ? (
          <Box>
            {code.slice(0, 30).map((s) => (
              <SessionRow key={s.id} s={s} />
            ))}
          </Box>
        ) : (
          <Empty i="chat" t="No sessions here yet" d="A session started in this folder shows up here." />
        ))}
      {tab === "Sessions" && code.length > 30 && (
        <a class="btn" href="#/sessions" onClick={() => p.use(dir)}>
          All {code.length} sessions
        </a>
      )}
      {tab === "Pull requests" &&
        (werr ? (
          <Empty i="warn" t="Could not read the pull requests" d={werr} />
        ) : !w ? (
          <Loading page={false} label="Reading the pull requests" />
        ) : w.prs.length || w.issues.length ? (
          <Box>
            <WorkRows w={w} />
          </Box>
        ) : (
          <Empty
            i="pr"
            t="No pull request or issue yet"
            d="Sessions link the PRs they open and the issues they name."
          />
        ))}
      {tab === "Bots" && <Bots names={bots} talks={mine.filter((s) => s.bot)} />}
      {tab === "Automations" && <Automations dir={dir} />}
      {tab === "Worktrees" && <Worktrees dir={dir} />}
    </Page>
  );
}

function Bots({ names, talks }: { names: string[]; talks: Sess[] }) {
  if (!names.length)
    return (
      <Empty i="bot" t="No bot has worked here" d="A bot shows up once it has a conversation in this folder.">
        <Btn i="bot" on={() => (location.hash = "#/bots")}>
          See your bots
        </Btn>
      </Empty>
    );
  return (
    <Box>
      {names.map((b) => {
        const last = talks.find((s) => s.bot === b)!;
        return (
          <Row
            key={b}
            href={"#/bots/" + encodeURIComponent(b)}
            lead={<Face n={b} z={38} />}
            t={b}
            d={last.title}
            right={<span class="t3">{ago(last.active || last.updated)}</span>}
          />
        );
      })}
    </Box>
  );
}

function Automations({ dir }: { dir: string }) {
  const [l, set] = useState<CronList | null>(null);
  const [err, setErr] = useState("");
  useEffect(() => void loadCron(true).then(set, (e) => setErr(String(e.message ?? e))), [dir]);
  if (err) return <Empty i="warn" t="Could not read the automations" d={err} />;
  if (!l) return <Loading page={false} label="Reading the automations" />;
  const of = l.cron.filter((t) => t.dir && inside(t.dir, dir));
  if (!of.length)
    return (
      <Empty i="clock" t="Nothing runs here on its own" d="An automation set to this folder shows up here.">
        <Btn i="plus" on={() => (location.hash = "#/automations")}>
          Open Automations
        </Btn>
      </Empty>
    );
  return (
    <Box>
      {of.map((t) => (
        <Row
          key={t.name}
          href="#/automations"
          lead={
            <span class="ic">
              <I n="clock" />
            </span>
          }
          t={t.name}
          d={t.description || t.every}
          right={<span class="t3">{t.every}</span>}
        />
      ))}
    </Box>
  );
}

function Worktrees({ dir }: { dir: string }) {
  const [repos, set] = useState<StorageRepo[] | null>(null);
  const [err, setErr] = useState("");
  useEffect(
    () =>
      void loadWorktrees().then(
        (x) => set(x.repos),
        (e) => setErr(String(e.message ?? e)),
      ),
    [dir],
  );
  if (err) return <Empty i="warn" t="Could not read the worktrees" d={err} />;
  if (!repos) return <Loading page={false} label="Reading the worktrees" />;
  const trees = repos.filter((r) => inside(r.repo, dir)).flatMap((r) => r.worktrees);
  if (!trees.length)
    return <Empty i="fork" t="No linked worktrees" d="A session that works on its own branch gets one." />;
  return (
    <Box
      r={
        <a class="btn" href="#/setup/storage">
          <I n="trash" z={16} />
          Clean up
        </a>
      }
      t="Worktrees"
    >
      {trees.map((t) => (
        <Row
          key={t.path}
          lead={
            <span class="ic">
              <I n="fork" />
            </span>
          }
          t={t.branch || projectName(t.path)}
          d={short(t.path)}
          right={
            <>
              {t.merged && <Badge k="ok">merged</Badge>}
              {t.dirty && <Badge k="wait">uncommitted</Badge>}
              {(t.busy || t.here) && <Badge k="ember">in use</Badge>}
              <span class="t3">{bytes(t.bytes)}</span>
            </>
          }
        />
      ))}
    </Box>
  );
}
