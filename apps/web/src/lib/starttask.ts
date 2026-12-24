// Start on a task: the new-session page opens on its project with the task written for you, and the
// card moves to Now once that message really makes a session.
import { draftOf, setDraft } from "./chatstate";
import { fails, tell } from "./notify";
import { pref, setPref } from "./prefs";
import { moveTask, rel, type TaskCard } from "./tasks";

// The task being started is kept as a pref, so a reload does not lose it.
const KEY = "start";
type Started = { file: string; path: string; text: string; title: string; nn: string };
const pending = (): Started | null => JSON.parse(pref(KEY, "") || "null");

/** startTask gets the new-session page ready for task t of project; the caller goes there. */
export function startTask(t: TaskCard, project: string) {
  const path = rel(t.file, project);
  const text = `Do task ${t.nn}, ${t.title}. It is written in ${path}`;
  // What you had typed there stays, under the task; a task started before makes room.
  const typed = draftOf("home")
    .text.replace(pending()?.text ?? "", "")
    .trim();
  setDraft("home", { text: [text, typed].filter(Boolean).join("\n\n") });
  setPref("dir", project);
  setPref("to", "code");
  setPref(KEY, JSON.stringify({ file: t.file, path, text, title: t.title, nn: t.nn } satisfies Started));
}

/** started is called when a session was made with message: when it is about the task, its card moves. */
export async function started(message: string) {
  const p = pending();
  if (!p || !message.includes(p.path)) return;
  setPref(KEY, "");
  await moveTask(p.file, "doing").then(
    () => tell({ k: "ok", t: `Task ${p.nn} moved to Now`, d: p.title }),
    fails(`Task ${p.nn} was not moved`),
  );
}
