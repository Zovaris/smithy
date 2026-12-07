import { PageHead } from "../components/pagehead";
import { Scope, useScope } from "../components/scope";
import { current } from "../lib/scope";
import { Notice } from "@zovaris/sephiro/notice";
import "@zovaris/sephiro/css/notice.css";
import { SegmentedControl } from "@zovaris/sephiro/segmented-control";
import "@zovaris/sephiro/css/segmented-control.css";
import { TaskBoard as Tasks } from "@zovaris/sephiro/task-board";
import "@zovaris/sephiro/css/task-board.css";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { get } from "../lib/client";
import { blocked, COLUMNS, loadTasks, moved, moveTask, rel, type TaskBoard, type TaskCard, type TaskList } from "../lib/tasks";
import { Skeleton } from "../components/skeleton";
import { addProject } from "../lib/projects";
import { go } from "../lib/router";
import { Empty } from "../components/empty";
import { openExternal } from "../lib/href";

const FolderPicker = lazy(() => import("../components/folderpicker"));
const ADD = 'smithy tasks add "<title>"';

type Project = { dir: string; name: string };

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
      setList((cur) => (b.lists.some((l) => l.dir === cur) ? cur : b.lists[0]?.dir ?? ""));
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

  if (!board) return err ? <section class="page"><p class="t3">{err}</p></section> : <Skeleton shape="board" label="Reading the task files" />;
  const cur: TaskList | undefined = board.lists.find((l) => l.dir === list);
  const pname = projects.find((p) => p.dir === board.project)?.name ?? board.project.split("/").pop();
  return (
    <section class="page" aria-label="Board">
      <PageHead title="Board" onReload={() => load()} sub=
        {all ? `${board.lists.length} task list${board.lists.length === 1 ? "" : "s"} across projects` : !board.project ? "No project yet." : cur ? `${cur.tasks.length} task${cur.tasks.length === 1 ? "" : "s"} in ${pname} / ${cur.name}` : `No task files in ${pname}.`}>
        <Scope all={all} onChange={setAll} />
      </PageHead>
      {(projects.length > 1 || board.lists.length > 1) && (
        <div class="seg-row">
          {projects.length > 1 && !all && (
            <SegmentedControl ariaLabel="Project" size="sm" value={board.project} onValueChange={setProject} options={projects.map((p) => ({ value: p.dir, label: p.name }))} />
          )}
          {board.lists.length > 1 && (
            <SegmentedControl ariaLabel="Task list" size="sm" value={list} onValueChange={setList} options={board.lists.map((l) => ({ value: l.dir, label: l.name }))} />
          )}
        </div>
      )}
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
            path: rel(t.file, board.project),
            tags: [...(t.blockers.length ? ["after " + t.blockers.join(", ")] : []), ...(t.pr ? ["PR"] : [])],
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
