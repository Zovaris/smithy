import { lazy, Suspense } from "preact/compat";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { Loading } from "../components/loading";
import { Pick } from "../components/pick";
import { ProjScope, useScope } from "../components/projscope";
import { Btn, Empty, Glide, I, type Icon, Menu, Page, Who } from "../kit/kit";
import { SPRING, still } from "../kit/move";
import { get } from "../lib/client";
import { openExternal } from "../lib/href";
import { prSession } from "../lib/jump";
import { useLive } from "../lib/live";
import { fails, tell } from "../lib/notify";
import { addProject } from "../lib/projects";
import { go, href } from "../lib/router";
import { current, setCurrent } from "../lib/scope";
import { startTask } from "../lib/starttask";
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
import "./board.css";

const FolderPicker = lazy(() => import("../components/folderpicker"));
const ADD = 'smithy tasks add "<title>"';

type Project = { dir: string; name: string };

// The list picked last is kept, so the Board opens on it again while it exists.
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
    /* the newest list opens next time */
  }
};

// The columns under their names on the page; the file's Status words stay as they are.
const NAME: Record<string, string> = { todo: "Next", doing: "Now", done: "Done", dropped: "Dropped" };
const prLink = (t: TaskCard) => {
  const u = t.pr_url ?? t.pr;
  return u && /^https?:/.test(u) ? u : "";
};
const prName = (t: TaskCard) => {
  const n = /\/pull\/(\d+)/.exec(prLink(t))?.[1];
  return n ? "#" + n : (t.pr ?? "");
};

// useFlip moves every card from where it was to where it is now. mark() remembers the places before
// a change.
function useFlip() {
  const box = useRef<HTMLDivElement>(null);
  const was = useRef(new Map<string, DOMRect>());
  const focus = useRef("");
  const cards = () => [...(box.current?.querySelectorAll<HTMLElement>("[data-task]") ?? [])];
  useLayoutEffect(() => {
    if (!was.current.size) return;
    const from = was.current;
    was.current = new Map();
    if (focus.current) box.current?.querySelector<HTMLElement>(`[data-task="${CSS.escape(focus.current)}"]`)?.focus();
    focus.current = "";
    if (still()) return;
    for (const e of cards()) {
      const a = from.get(e.dataset.task!);
      const b = e.getBoundingClientRect();
      if (!a || (Math.abs(a.x - b.x) < 2 && Math.abs(a.y - b.y) < 2)) continue;
      e.animate(
        [
          { transform: `translate(${a.x - b.x}px,${a.y - b.y}px)`, zIndex: 3 },
          { transform: "none", zIndex: 3 },
        ],
        { duration: 460, easing: SPRING },
      );
    }
  });
  const mark = (refocus = "") => {
    was.current = new Map(cards().map((e) => [e.dataset.task!, e.getBoundingClientRect()]));
    focus.current = refocus;
  };
  return { box, mark };
}

function Columns({
  list,
  dropped,
  onStart,
  onMove,
}: {
  list: TaskList;
  dropped: boolean;
  onStart: (t: TaskCard) => void;
  onMove: (t: TaskCard, status: string, undo?: boolean) => Promise<void>;
}) {
  const l = useLive();
  const [drag, setDrag] = useState("");
  const [over, setOver] = useState("");
  const { box, mark } = useFlip();
  const of = (c: string) => list.tasks.filter((t) => t.status === c);
  const move = (t: TaskCard, status: string, refocus = "") => {
    setDrag("");
    setOver("");
    if (status === t.status) return;
    mark(refocus);
    void onMove(t, status, true);
  };
  const open = (t: TaskCard) => prLink(t) && openExternal(prLink(t));
  // card is what every card shares: it drags, Shift and an arrow move it, Enter opens its PR.
  const card = (t: TaskCard) => ({
    key: t.file,
    "data-task": t.file,
    draggable: true,
    tabIndex: 0,
    onDragStart: (e: DragEvent) => {
      e.dataTransfer?.setData("text/plain", t.file);
      setTimeout(() => setDrag(t.file));
    },
    onDragEnd: () => (setDrag(""), setOver("")),
    onClick: (e: MouseEvent) => !(e.target as Element).closest("a,button,.pop") && open(t),
    onKeyDown: (e: KeyboardEvent) => {
      if (e.target !== e.currentTarget) return;
      if (e.key === "Enter") return (e.preventDefault(), void open(t));
      const step = e.shiftKey ? (e.key === "ArrowRight" ? 1 : e.key === "ArrowLeft" ? -1 : 0) : 0;
      const to = step && next(t.status, step);
      if (!to) return;
      e.preventDefault();
      move(t, to, t.file);
    },
  });
  const zone = (c: string, cls: string) => ({
    class: `zone ${cls} ${over === c && drag ? "over" : ""}`,
    "aria-label": NAME[c],
    onDragOver: (e: DragEvent) => {
      e.preventDefault();
      e.stopPropagation();
      if (over !== c) setOver(c);
    },
    onDrop: (e: DragEvent) => {
      e.preventDefault();
      e.stopPropagation();
      const t = list.tasks.find((x) => x.file === e.dataTransfer?.getData("text/plain"));
      if (t) move(t, c);
      else setOver("");
    },
  });
  const menu = (t: TaskCard) => (
    <Menu
      label={"Move or open task " + t.nn}
      of={[
        ...COLUMNS.filter((c) => c.id !== t.status).map(
          (c) =>
            [
              c.id === "doing" ? "play" : c.id === "done" ? "check" : c.id === "dropped" ? "off" : "list",
              "Move to " + NAME[c.id],
              () => move(t, c.id),
            ] as [Icon, string, () => void],
        ),
        ...(prLink(t) ? [["out", "Open the pull request", () => void open(t)] as [Icon, string, () => void]] : []),
      ]}
    />
  );
  const empty = (c: string) => !of(c).length && <p class="nil bo-nil">{COLUMNS.find((x) => x.id === c)!.empty}</p>;
  const head = (c: string) => (
    <h2>
      {NAME[c]}
      <span>{of(c).length}</span>
    </h2>
  );
  return (
    <div
      class="flow bo-flow"
      ref={box}
      role="region"
      aria-label={`Tasks in ${list.name}`}
      aria-description="Shift and an arrow key move the card between columns."
    >
      <section {...zone("doing", "z-now")}>
        {head("doing")}
        <div class="nws">
          {of("doing").map((t) => {
            const u = prLink(t);
            const id = u ? prSession(l.store.changes, u) : undefined;
            const s = id ? l.store.sessions[id] : undefined;
            const ask = s?.status === "needs_you";
            return (
              <article {...card(t)} class={`nw ${ask ? "ask" : ""} ${drag === t.file ? "lift" : ""}`}>
                <div class="top">
                  {s ? (
                    <Who bot={s.bot} agent={s.agent} z={44} state={s.status === "working" ? "work" : ""} />
                  ) : (
                    <span class="ic bo-ic">
                      <I n="list" />
                    </span>
                  )}
                  <div class="tx">
                    <b>{t.title}</b>
                    <span class="d">
                      {s ? (s.bot ?? s.title) : list.name}, task {t.nn}
                    </span>
                  </div>
                  {menu(t)}
                </div>
                <div class="low">
                  <span class="cut">
                    {ask
                      ? "Needs you"
                      : s?.status === "working"
                        ? s.detail || "Working"
                        : u
                          ? "Pull request " + prName(t)
                          : "In progress"}
                  </span>
                  <span class="bo-acts">
                    {u && (
                      <Btn k="g" i="pr" on={() => open(t)}>
                        {prName(t)}
                      </Btn>
                    )}
                    {s && (
                      <a class={`btn ${ask ? "p" : ""}`} href={href({ name: "session", id: s.id })}>
                        <I n="chat" z={16} />
                        {ask ? "Answer" : "Open"}
                      </a>
                    )}
                  </span>
                </div>
              </article>
            );
          })}
          {empty("doing")}
        </div>
      </section>
      <section {...zone("todo", "z-next")}>
        {head("todo")}
        {of("todo").map((t, i) => {
          const stop = blocked(list, t);
          return (
            <article {...card(t)} class={`nx ${drag === t.file ? "lift" : ""}`}>
              <i>{i + 1}</i>
              <div class="tx">
                <b>{t.title}</b>
                <span class="d">{stop ? `Waits for task ${t.blockers.join(", ")}` : "Task " + t.nn}</span>
              </div>
              {!stop && (
                <Btn i="play" on={() => onStart(t)}>
                  Start
                </Btn>
              )}
              {menu(t)}
            </article>
          );
        })}
        {empty("todo")}
        {dropped && (
          <div {...zone("dropped", "bo-dropped")}>
            <h3>Dropped</h3>
            {of("dropped").map((t) => (
              <article {...card(t)} class={`nx gone ${drag === t.file ? "lift" : ""}`}>
                <i>
                  <I n="x" z={13} />
                </i>
                <div class="tx">
                  <b>{t.title}</b>
                  <span class="d">Task {t.nn}</span>
                </div>
                <Btn k="g" i="undo" on={() => move(t, "todo")}>
                  Bring back
                </Btn>
                {menu(t)}
              </article>
            ))}
            {empty("dropped")}
          </div>
        )}
      </section>
      <section {...zone("done", "z-done")}>
        {head("done")}
        {of("done").map((t) => (
          <article {...card(t)} class={`dn ${drag === t.file ? "lift" : ""}`}>
            <I n="check" z={16} />
            <div class="tx">
              <b>{t.title}</b>
              <span class="d">
                {t.pr ? `Pull request ${prName(t)}, ` : ""}task {t.nn}
              </span>
            </div>
            {menu(t)}
          </article>
        ))}
        {empty("done")}
      </section>
    </div>
  );
}

// Board is a project's local task files (`smithy tasks`) as columns by status. Moving a card
// writes the file's Status line through the daemon.
export default function Board() {
  const [projects, setProjects] = useState<Project[]>([]);
  const [all, setAll] = useScope();
  const [project, setProject] = useState(current);
  const [board, setBoard] = useState<TaskBoard | null>(null);
  const [list, setList] = useState("");
  const [err, setErr] = useState("");
  const [browse, setBrowse] = useState(false);
  const [dropped, setDropped] = useState(false);

  useEffect(() => {
    get("/v1/projects")
      .then((l) => setProjects(l.projects ?? []))
      .catch(() => {});
  }, []);
  const load = () => {
    setErr("");
    return loadTasks(all || !project ? "*" : project)
      .then((b) => {
        setBoard(b);
        setList((cur) => [cur, saved()].find((d) => d && b.lists.some((l) => l.dir === d)) ?? latest(b.lists));
      })
      .catch((e) => setErr(String(e.message ?? e)));
  };
  useEffect(() => void load(), [project, all]);

  const move = async (t: TaskCard, status: string, undo?: boolean) => {
    setErr("");
    setBoard((b) => b && moved(b, t.file, status));
    try {
      await moveTask(t.file, status);
      if (undo)
        tell({
          k: "ok",
          t: `Task ${t.nn} moved to ${NAME[status]}`,
          d: t.title,
          act: ["Undo", () => void move({ ...t, status }, t.status)],
        });
    } catch (e) {
      setBoard((b) => b && moved(b, t.file, t.status));
      fails(`Task ${t.nn} was not moved`)(e);
    }
  };

  const add = async (d: string, def: boolean) => {
    const l = await addProject(d, def);
    setProjects(l.projects ?? []);
    setCurrent(d);
    setProject(d);
    return "";
  };

  const reload = (
    <button type="button" class="ib" aria-label="Reload" title="Reload the task files" onClick={() => void load()}>
      <I n="turn" />
    </button>
  );
  const cur: TaskList | undefined = board?.lists.find((l) => l.dir === list);
  const lists = [...(board?.lists ?? [])].sort((a, b) => (Date.parse(b.updated) || 0) - (Date.parse(a.updated) || 0));
  const pickList = (d: string) => (setList(d), save(d));
  const pname = board && (projects.find((p) => p.dir === board.project)?.name ?? board.project.split("/").pop());
  const drops = cur?.tasks.filter((t) => t.status === "dropped").length ?? 0;
  return (
    <Page t="Board" tools={reload}>
      <div class="bar2">
        <ProjScope all={all} set={setAll} />
        {lists.length > 1 && lists.length <= 3 ? (
          <Glide cls="seg bo-lists" label="Task lists">
            {lists.map((l) => (
              <button type="button" key={l.dir} aria-pressed={l.dir === list} onClick={() => pickList(l.dir)}>
                {l.name} {l.tasks.length}
              </button>
            ))}
          </Glide>
        ) : (
          lists.length > 1 && (
            <Pick
              label="Task list"
              w={280}
              v={list}
              of={lists.map((l) => [l.dir, `${l.name}, ${l.tasks.length}`])}
              set={pickList}
            />
          )
        )}
        {cur && lists.length === 1 && <span class="t3 s13">{[pname, cur.name].filter(Boolean).join(" / ")}</span>}
        <span class="sp" />
        {cur && (
          <>
            <Btn k="g" i={dropped ? "off" : "eye"} on={() => setDropped(!dropped)}>
              {dropped ? "Hide" : "Show"} dropped {drops}
            </Btn>
            <Btn i="plus" on={() => go({ name: "new" })}>
              Plan in a session
            </Btn>
          </>
        )}
      </div>
      {!board && !err && <Loading page={false} label="Reading the task files" />}
      {err && (
        <Empty i="warn" t="Could not read the task files" d={err}>
          <Btn i="turn" on={() => void load()}>
            Try again
          </Btn>
        </Empty>
      )}
      {board && !err && !cur && (
        <Empty
          i="board"
          t={board.project || all ? "No task list here" : "No project yet"}
          d={
            <>
              The Board shows the task files <code>smithy tasks</code> reads, in <code>docs/specs/</code>,{" "}
              <code>.docs/specs/</code> or <code>~/.smithy/plans/</code>. Ask an agent to plan the work, or add the
              first task in a terminal: <code>{ADD}</code>
            </>
          }
        >
          {board.project || all ? (
            <Btn k="p" i="plus" on={() => go({ name: "new" })}>
              Plan it in a session
            </Btn>
          ) : (
            <Btn k="p" i="folder" on={() => setBrowse(true)}>
              Add a project
            </Btn>
          )}
        </Empty>
      )}
      {cur && !err && (
        <Columns
          key={cur.dir}
          list={cur}
          dropped={dropped}
          onStart={(t) => (startTask(t, cur.project), go({ name: "new" }))}
          onMove={move}
        />
      )}
      {browse && (
        <Suspense fallback={null}>
          <FolderPicker open={browse} host="this machine" onPick={add} onClose={() => setBrowse(false)} />
        </Suspense>
      )}
    </Page>
  );
}
