import "../components/plain.css";
import { PageHead } from "../components/pagehead";
import { Scope, useScope } from "../components/scope";
import { current } from "../lib/scope";
import { Notice } from "@zovaris/sephiro/notice";
import "@zovaris/sephiro/css/notice.css";
import { Select } from "@zovaris/sephiro/select";
import "@zovaris/sephiro/css/select.css";
import { TaskBoard as Tasks } from "@zovaris/sephiro/task-board";
import "@zovaris/sephiro/css/task-board.css";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { get } from "../lib/client";
import { blocked, COLUMNS, latest, loadTasks, moved, moveTask, type TaskBoard, type TaskCard, type TaskList } from "../lib/tasks";
import { BoardSk } from "../components/pagehead";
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
const saved = () => { try { return localStorage.getItem(KEY) ?? ""; } catch { return ""; } };
const save = (d: string) => { try { localStorage.setItem(KEY, d); } catch { /* the newest plan opens next time */ } };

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
    get("/v1/projects").then((l) => setProjects(l.projects ?? [])).catch(() => {});
  }, []);
  const load = () => {
    setErr("");
    return loadTasks(all ? "*" : project).then((b) => {
      setBoard(b);
      setList((cur) => [cur, saved()].find((d) => d && b.lists.some((l) => l.dir === d)) ?? latest(b.lists));
    }).catch((e) => setErr(String(e.message ?? e)));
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

  if (!board) return err ? <section class="page"><p class="t3">{err}</p></section> : <BoardSk />;
  const pickList = (d: string) => (setList(d), save(d));
  const cur: TaskList | undefined = board.lists.find((l) => l.dir === list);
  const pname = projects.find((p) => p.dir === board.project)?.name ?? board.project.split("/").pop();
  return (
    <section class="page bd" aria-label="Board">
      <PageHead title="Board" onReload={() => load()} sub=
        {all ? `${board.lists.length} task list${board.lists.length === 1 ? "" : "s"} across projects` : !board.project ? "No project yet." : cur ? `${cur.tasks.length} task${cur.tasks.length === 1 ? "" : "s"} in ${pname} / ${cur.name}` : `No task files in ${pname}.`}>
        {board.lists.length > 1 && (
          <Select className="bd-plan" ariaLabel="Plan" value={list} onValueChange={pickList}
            options={[...board.lists].sort((a, b) => (Date.parse(b.updated) || 0) - (Date.parse(a.updated) || 0)).map((l) => ({ value: l.dir, label: l.name }))} />
        )}
        <Scope all={all} onChange={setAll} />
      </PageHead>
      {err && <Notice variant="danger">{err}</Notice>}
      {!cur ? (
        <Empty title={board.project ? "No task list here" : "No project yet"} command={ADD}
          action={board.project ? "Plan it in a session" : "Add project"} onAction={() => (board.project ? go({ name: "new" }) : setBrowse(true))}>
          The Board shows the Markdown task files <code>smithy tasks</code> reads: <code>docs/specs/&lt;list&gt;/NN-slug.md</code>, <code>.docs/specs/</code> or <code>~/.smithy/plans/&lt;repo&gt;/</code>. {board.project ? "Ask an agent to plan the work, or add the first task from a terminal in the project." : "Add a project, then add its first task from a terminal."}
        </Empty>
      ) : (
        <Tasks
          label={`Tasks in ${cur.name}`}
          columns={COLUMNS}
          tasks={cur.tasks.map((t) => ({
            id: t.file,
            column: t.status,
            title: `${t.nn} · ${t.title}`,
            tags: [...(t.blockers.length ? ["after " + t.blockers.join(", ")] : []), ...(t.pr ? ["PR" + (/\/pull\/(\d+)/.exec(t.pr)?.[1] ? " #" + /\/pull\/(\d+)/.exec(t.pr)![1] : "")] : [])],
            status: t.status === "doing" ? "running" : blocked(cur, t) ? "attention" : undefined,
            statusLabel: t.status === "doing" ? "In progress" : blocked(cur, t) ? "Blocked" : undefined,
          }))}
          onOpen={(id) => { const t = cur.tasks.find((x) => x.file === id); if (t?.pr) openExternal(t.pr); }}
          onMove={(id, col) => { const t = cur.tasks.find((x) => x.file === id); if (t) move(t, col); }}
        />
      )}
      {browse && <Suspense fallback={null}><FolderPicker open={browse} host="this machine" onPick={add} onClose={() => setBrowse(false)} /></Suspense>}
    </section>
  );
}
