import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { I, Pop, Row } from "../../kit/kit";
import { setPref, usePref } from "../../lib/prefs";
import { addProject, loadProjects, startDir, type ProjectList } from "../../lib/projects";

const FolderPicker = lazy(() => import("../../components/folderpicker"));
const home = (dir: string) => dir.replace(/^\/(Users|home)\/[^/]+/, "~");

// useProject is the folder a new conversation works in: the page's current project, so the bar shows
// the same one. pick is its chip in a composer and sheet the folder dialog that add opens.
export function useProject(host: string) {
  const [list, setList] = useState<ProjectList | null>(null);
  const [error, setError] = useState("");
  const [open, setOpen] = useState(false);
  const [browse, setBrowse] = useState(false);
  const kept = usePref("dir", "");
  const dir = list ? startDir(list, kept) : "";
  const choose = (d: string) => (setOpen(false), d && setPref("dir", d));
  const fail = (e: unknown) => setError(String((e as Error)?.message ?? e));
  useEffect(() => void loadProjects().then(setList, fail), []);
  useEffect(() => void (dir && dir !== kept && setPref("dir", dir)), [dir, kept]);
  const save = async (d: string, def: boolean) => {
    const l = await addProject(d, def);
    choose(l.projects.find((p) => p.dir === d)?.dir ?? l.projects[l.projects.length - 1]?.dir ?? d);
    setList(l);
    return "";
  };
  const all = list?.projects ?? [];
  const name = [...all, ...(list?.known ?? [])].find((p) => p.dir === dir)?.name ?? "";
  const none = !!list && !all.length;
  const add = () => (setOpen(false), setBrowse(true));
  const pick = (
    <span class="an">
      <button
        type="button"
        class="ch pj"
        aria-label={name ? "Project " + name : "Add a project"}
        aria-expanded={none ? undefined : open}
        disabled={!list}
        onClick={() => (none ? add() : setOpen(!open))}
      >
        <I n="folder" z={15} />
        <span class="cut">{none ? "Add a project" : name || "Project"}</span>
        {!none && <I n="chev" z={13} />}
      </button>
      <Pop open={open} close={() => setOpen(false)} at="start" w={290} cls="up">
        <h3>Project</h3>
        {all.map((p) => (
          <Row
            key={p.dir}
            t={p.name}
            d={list?.default === p.dir ? "The default" : home(p.dir)}
            on={() => choose(p.dir)}
            right={p.dir === dir && <I n="check" z={16} />}
          />
        ))}
        <div class="foot">
          <button type="button" class="btn sm" onClick={add}>
            <I n="plus" z={15} />
            Add a folder
          </button>
          {!!dir && list?.default !== dir && (
            <button
              type="button"
              class="btn sm g"
              onClick={() => (setOpen(false), void addProject(dir, true).then(setList, fail))}
            >
              Make {name} the default
            </button>
          )}
        </div>
      </Pop>
    </span>
  );
  const sheet = browse && (
    <Suspense fallback={null}>
      <FolderPicker
        open={browse}
        host={host}
        start={dir ? dir.replace(/[\\/][^\\/]+$/, "") || "/" : ""}
        onPick={save}
        onClose={() => setBrowse(false)}
      />
    </Suspense>
  );
  return { dir, name, none, error, all, pick, sheet, add };
}
