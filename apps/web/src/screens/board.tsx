import "../components/plain.css";
import { PageHead } from "../components/pagehead";
import { Scope, useScope } from "../components/scope";
import { current } from "../lib/scope";
import { Notice } from "@zovaris/sephiro/notice";
import "@zovaris/sephiro/css/notice.css";
import { Mk } from "../components/ledger";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { get } from "../lib/client";
import {
  blocked,
  COLUMNS,
  latest,
  loadTasks,
  moved,
  moveTask,
  next,
  type TaskBoard,
  type TaskCard,
  type TaskList,
} from "../lib/tasks";
import { Loading } from "../components/loading";
import "./board.css";
import { addProject } from "../lib/projects";
import { go } from "../lib/router";
import { Empty } from "../components/empty";
import { openExternal } from "../lib/href";

const FolderPicker = lazy(() => import("../components/folderpicker"));
const ADD = 'smithy tasks add "<title>"';

type Project = { dir: string; name: string };

// The plan picked last is kept, so the Board opens on it again while it exists.
const KEY = "smithy.board.list";
const saved = () => {
  try {
    return localStorage.getItem(KEY) ?? "";
  } catch {
    return "";
  }
};
const save = (d: string) => {
  try {
    localStorage.setItem(KEY, d);
  } catch {
    /* the newest plan opens next time */
  }
};

// MARK is each column's square: todo an outline, doing ember, done green, dropped red.
const MARK: Record<string, string> = { todo: "idle", doing: "run", done: "done", dropped: "fail" };
const prNum = (pr?: string) => /\/pull\/(\d+)/.exec(pr ?? "")?.[1];

// Lanes are the list's columns: a square mark, the name and the count over cards (the one bordered
// block on the page). Drag a card, or Shift and an arrow on it, to move it; Enter opens its PR.
function Lanes({
  list,
  onMove,
  onOpen,
}: {
  list: TaskList;
  onMove: (t: TaskCard, status: string) => void;
  onOpen: (t: TaskCard) => void;
}) {
  const [over, setOver] = useState("");
  const key = (e: KeyboardEvent, t: TaskCard) => {
    if (e.key === "Enter") return (e.preventDefault(), onOpen(t));
    const step = e.shiftKey ? (e.key === "ArrowRight" ? 1 : e.key === "ArrowLeft" ? -1 : 0) : 0;
    const to = step && next(t.status, step);
    if (!to) return;
    e.preventDefault();
    onMove(t, to);
  };
  const drop = (e: DragEvent, col: string) => {
    e.preventDefault();
    setOver("");
    const t = list.tasks.find((x) => x.file === e.dataTransfer?.getData("text/plain"));
    if (t) onMove(t, col);
  };
  return (
    <div
      class="bd-lanes"
      role="region"
      aria-label={`Tasks in ${list.name}`}
      aria-description="Shift and an arrow key move the card between columns."
    >
      {COLUMNS.map((c) => {
        const ts = list.tasks.filter((t) => t.status === c.id);
        return (
          <section
            class={"bd-lane" + (over === c.id ? " over" : "")}
            key={c.id}
            aria-label={c.label}
            onDragOver={(e) => (e.preventDefault(), setOver(c.id))}
            onDragLeave={() => setOver("")}
            onDrop={(e) => drop(e, c.id)}
          >
            <h3 class="bd-colh">
              <Mk c={MARK[c.id]} />
              {c.label}
              <span class="n">{ts.length}</span>
            </h3>
            {ts.map((t) => {
              const stop = blocked(list, t),
                n = prNum(t.pr_url ?? t.pr);
              return (
                <article
                  class="bd-card"
                  key={t.file}
                  tabIndex={0}
                  draggable
                  data-done={c.id === "done" || c.id === "dropped" ? "" : undefined}
                  onDragStart={(e) => e.dataTransfer?.setData("text/plain", t.file)}
                  onClick={() => onOpen(t)}
                  onKeyDown={(e) => key(e, t)}
                >
                  <span class="t">{t.title}</span>
                  <span class="m">
                    <span class="lg-mono">{t.nn}</span>
                    {c.id === "doing" && (
                      <>
                        <Mk c="run" />
                        <span class="lg-w run">working</span>
                      </>
                    )}
                    {stop && <span>blocked by {t.blockers.join(", ")}</span>}
                    {(n || t.pr) && <span class="lg-chip">{n ? "#" + n : "PR"}</span>}
                  </span>
                </article>
              );
            })}
            {!ts.length && (
              <div class="bd-empty">
                <span>{c.empty}</span>
              </div>
            )}
          </section>
        );
      })}
    </div>
  );
}

// Board is a project's local task files (`smithy tasks`) as columns by status. Drag a card, or
// Shift+Arrow on it, to move it; the move writes the file's Status line through the daemon.
export default function Board() {
  const [projects, setProjects] = useState<Project[]>([]);
  const [all, setAll] = useScope();
  const [project, setProject] = useState(current);
  const [board, setBoard] = useState<TaskBoard | null>(null);
  const [list, setList] = useState("");
  const [err, setErr] = useState("");
  const [browse, setBrowse] = useState(false);

  useEffect(() => {
    get("/v1/projects")
      .then((l) => setProjects(l.projects ?? []))
      .catch(() => {});
  }, []);
  const load = () => {
    setErr("");
    return loadTasks(all ? "*" : project)
      .then((b) => {
        setBoard(b);
        setList((cur) => [cur, saved()].find((d) => d && b.lists.some((l) => l.dir === d)) ?? latest(b.lists));
      })
      .catch((e) => setErr(String(e.message ?? e)));
  };
  useEffect(() => void load(), [project, all]);

  const move = async (t: TaskCard, status: string) => {
    if (!board || !status || status === t.status) return;
    const before = board;
    setBoard(moved(board, t.file, status));
    setErr("");
    try {
      await moveTask(t.file, status);
    } catch (e) {
      setBoard(before);
      setErr(`${t.nn} not moved: ${(e as Error).message}`);
    }
  };

  const add = async (d: string, def: boolean) => {
    const l = await addProject(d, def);
    setProjects(l.projects ?? []);
    setProject(d);
    return "";
  };

  if (!board)
    return err ? (
      <section class="page">
        <p class="t3">{err}</p>
      </section>
    ) : (
      <Loading label="Reading the task files" />
    );
  const pickList = (d: string) => (setList(d), save(d));
  const cur: TaskList | undefined = board.lists.find((l) => l.dir === list);
  const pname = projects.find((p) => p.dir === board.project)?.name ?? board.project.split("/").pop();
  return (
    <section class="page bd" aria-label="Board">
      <PageHead
        title="Board"
        onReload={() => load()}
        tabs={
          board.lists.length > 1
            ? {
                label: "Task lists",
                value: list,
                onChange: pickList,
                items: [...board.lists]
                  .sort((a, b) => (Date.parse(b.updated) || 0) - (Date.parse(a.updated) || 0))
                  .map((l) => ({ value: l.dir, label: l.name + " " + l.tasks.length })),
              }
            : undefined
        }
        sub={
          board.lists.length > 1 && cur
            ? undefined
            : all
              ? `${board.lists.length} task list${board.lists.length === 1 ? "" : "s"} across projects`
              : !board.project
                ? "No project yet."
                : cur
                  ? `${cur.tasks.length} task${cur.tasks.length === 1 ? "" : "s"} in ${pname} / ${cur.name}`
                  : `No task files in ${pname}.`
        }
      >
        <Scope all={all} onChange={setAll} />
      </PageHead>
      {err && <Notice variant="danger">{err}</Notice>}
      {!cur ? (
        <Empty
          title={board.project ? "No task list here" : "No project yet"}
          command={ADD}
          action={board.project ? "Plan it in a session" : "Add project"}
          onAction={() => (board.project ? go({ name: "new" }) : setBrowse(true))}
        >
          The Board shows the Markdown task files <code>smithy tasks</code> reads:{" "}
          <code>docs/specs/&lt;list&gt;/NN-slug.md</code>, <code>.docs/specs/</code> or{" "}
          <code>~/.smithy/plans/&lt;repo&gt;/</code>.{" "}
          {board.project
            ? "Ask an agent to plan the work, or add the first task from a terminal in the project."
            : "Add a project, then add its first task from a terminal."}
        </Empty>
      ) : (
        <Lanes
          list={cur}
          onMove={move}
          onOpen={(t) => {
            const u = t.pr_url ?? t.pr;
            if (u && /^https?:/.test(u)) openExternal(u);
          }}
        />
      )}
      {browse && (
        <Suspense fallback={null}>
          <FolderPicker open={browse} host="this machine" onPick={add} onClose={() => setBrowse(false)} />
        </Suspense>
      )}
    </section>
  );
}
