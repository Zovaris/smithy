import { Button } from "@zovaris/sephiro/button";
import { Notice } from "@zovaris/sephiro/notice";
import { IconButton } from "@zovaris/sephiro/icon-button";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/icon-button.css";
import "@zovaris/sephiro/css/notice.css";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import {
  addProject,
  currentOf,
  loadProjects,
  nestKnown,
  PROJECT,
  removeProject,
  type Known,
  type ProjectList,
} from "../lib/projects";
import { go } from "../lib/router";
import { plural } from "../lib/text";
import { Loading } from "../components/loading";
import { Empty } from "../components/empty";
import { PageHead } from "../components/pagehead";
import { G } from "../components/glyphs";
import { Mk, Spark } from "../components/ledger";
import "./projects.css";
import { useLive } from "../lib/live";
import { sessions } from "../lib/store";
import { branchOf, byState, perDay, spent } from "../lib/ledger";
import { usd } from "../lib/stats";

const FolderPicker = lazy(() => import("../components/folderpicker"));

function read(): string {
  try {
    return localStorage.getItem(PROJECT) ?? "";
  } catch {
    return "";
  }
}

// since is how long ago a project was used, in one short unit.
function since(at?: string): string {
  if (!at) return "";
  const m = Math.max(0, (Date.now() - Date.parse(at)) / 60000);
  return m < 1
    ? "now"
    : m < 60
      ? Math.floor(m) + "m"
      : m < 2880
        ? Math.floor(m / 60) + "h"
        : m < 20160
          ? Math.floor(m / 1440) + "d"
          : Math.floor(m / 10080) + "w";
}

// Facts are what the page knows of a project from the live sessions: its branch, its open sessions
// by state, sessions started per day over 14 days and the spend of the last 7.
type Facts = { branch: string; states: ReturnType<typeof byState>; days: number[]; cost: number };

// Projects lists every project the daemon knows (GET /v1/projects known): switch to one (new
// sessions start there), add a folder, or remove one from the list; no file is ever touched.
export default function Projects() {
  const [l, setL] = useState<ProjectList | null>(null);
  const [err, setErr] = useState("");
  const [cur, setCur] = useState(read);
  const [browse, setBrowse] = useState(false);
  useEffect(() => void loadProjects().then(setL, (e) => setErr(String(e.message ?? e))), []);
  const known = l?.known ?? [];
  const here = currentOf(known, cur);
  const pick = (dir: string) => {
    try {
      localStorage.setItem(PROJECT, dir);
    } catch {
      /* the next new session asks */
    }
    setCur(dir);
    go({ name: "new" });
  };
  const live = useLive();
  const ss = sessions(live.store);
  const now = Date.now();
  const facts = (dir: string): Facts => ({
    branch: branchOf(ss, live.store.changes, dir),
    states: byState(
      ss.filter((x) => !x.archived),
      dir,
    ),
    days: perDay(ss, dir, now),
    cost: spent(ss, dir, now),
  });
  const branches = known.some((k) => branchOf(ss, live.store.changes, k.dir));
  const remove = (dir: string) => removeProject(dir).then(setL, (e) => setErr(String(e.message ?? e)));
  const add = (dir: string) =>
    addProject(dir).then(
      (n) => (setL(n), setBrowse(false), ""),
      (e) => String(e.message ?? e),
    );
  return (
    <section class="page narrow" aria-label="Projects">
      <PageHead
        title="Projects"
        sub={
          (known.length ? plural(known.length, "folder", "folders") + " · " : "") +
          (here
            ? "new sessions start in " + (known.find((k) => k.dir === here)?.name ?? here)
            : "pick the project new sessions start in")
        }
      >
        <Button variant="primary" size="sm" onClick={() => setBrowse(true)}>
          Add folder
        </Button>
      </PageHead>
      {err && <Notice variant="danger">{err}</Notice>}
      {!l && !err && <Loading page={false} label="Reading the projects" />}
      {l && known.length === 0 && (
        <Empty title="No projects yet" action="Add folder" onAction={() => setBrowse(true)} command="smithy">
          Open smithy in a folder, or add one: it shows up here.
        </Empty>
      )}
      {!!known.length && (
        <div class={"pj-wrap" + (branches ? "" : " nobranch")}>
          <div class="lg-h pj-head" aria-hidden="true">
            <span>Project</span>
            <span class="pj-br">Branch</span>
            <span>Sessions</span>
            <span>Last 14 days</span>
            <span class="num">7 days</span>
            <span class="num">Active</span>
          </div>
          <ul class="pj-list">
            {nestKnown(known).map(({ k, nested }) => (
              <Row
                k={k}
                f={facts(k.dir)}
                nested={nested}
                current={k.dir === here}
                onPick={() => pick(k.dir)}
                onRemove={() => remove(k.dir)}
              />
            ))}
          </ul>
        </div>
      )}
      {browse && (
        <Suspense fallback={null}>
          <FolderPicker open={browse} host="" onPick={add} onClose={() => setBrowse(false)} />
        </Suspense>
      )}
    </section>
  );
}

// Row is one project on two lines (name over folder) with its branch, open sessions by state,
// activity and spend: a click switches to it; switch and remove show on hover, remove asks first.
function Row({
  k,
  f,
  nested,
  current,
  onPick,
  onRemove,
}: {
  k: Known;
  f: Facts;
  nested: boolean;
  current: boolean;
  onPick: () => void;
  onRemove: () => void;
}) {
  const [sure, setSure] = useState(false);
  return (
    <li class={"pj-row" + (nested ? " pj-nested" : "")} aria-current={current ? "true" : undefined}>
      <button class="pj-main" onClick={onPick} title={"Switch to " + k.name}>
        <span class="pj-id">
          <span class="pj-name">
            {k.name}
            {current && <span class="lg-chip pj-cur">default</span>}
          </span>
          <span class="pj-dir" title={k.dir}>
            {k.dir}
          </span>
        </span>
        <span class="pj-col pj-br lg-mono">
          {f.branch || (k.git === false && !k.repos?.length ? "not a git repo" : "")}
        </span>
        <span class="pj-col pj-ss">
          {f.states.length
            ? f.states.map((x) => (
                <span class="pj-s">
                  <Mk c={x.cls} />
                  {x.n} {x.word}
                </span>
              ))
            : "none open"}
        </span>
        <span class="pj-col">
          <Spark values={f.days} label={`${f.days.reduce((a, b) => a + b, 0)} sessions in the last 14 days`} />
        </span>
        <span class="pj-col num">{usd(f.cost)}</span>
        <span class="pj-col num">{since(k.last)}</span>
      </button>
      <span class={"pj-acts" + (sure ? " on" : "")}>
        {sure ? (
          <>
            <span class="t3 small">Remove from the list? Files stay.</span>
            <Button size="sm" variant="danger-solid" onClick={() => (setSure(false), onRemove())}>
              Remove
            </Button>
            <Button size="sm" variant="quiet" onClick={() => setSure(false)}>
              Keep
            </Button>
          </>
        ) : (
          <>
            {!current && (
              <IconButton label={"Switch to " + k.name} title="Switch" onClick={onPick} icon={<G n="arrow" />} />
            )}
            <IconButton
              label={"Remove " + k.name}
              title="Remove from the list (files stay)"
              onClick={() => setSure(true)}
              icon={<G n="trash" />}
            />
          </>
        )}
      </span>
    </li>
  );
}
