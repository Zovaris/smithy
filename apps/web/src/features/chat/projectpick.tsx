import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { Button } from "@zovaris/sephiro/button";
import { Menu } from "@zovaris/sephiro/menu";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/menu.css";
import { G } from "../../components/glyphs";
import { pref, setPref } from "../../lib/prefs";
import { addProject, loadProjects, startDir, type ProjectList } from "../../lib/projects";

const FolderPicker = lazy(() => import("../../components/folderpicker"));

// useProject is the folder a new conversation works in: the page's current project, so the sidebar
// shows the same one. pick is its button in a composer and sheet the folder dialog it opens.
export function useProject(host: string) {
  const [list, setList] = useState<ProjectList | null>(null);
  const [error, setError] = useState("");
  const [dir, setDir] = useState("");
  const [browse, setBrowse] = useState(false);
  const choose = (d: string) => (setDir(d), d && setPref("dir", d));
  useEffect(() => {
    loadProjects()
      .then((l) => {
        setList(l);
        choose(startDir(l, pref("dir", "")));
      })
      .catch((e) => setError(String(e.message ?? e)));
  }, []);
  const add = async (d: string, def: boolean) => {
    const l = await addProject(d, def);
    setList(l);
    choose(l.projects.find((p) => p.dir === d)?.dir ?? l.projects[l.projects.length - 1]?.dir ?? d);
    return "";
  };
  const all = list?.projects ?? [];
  const name = all.find((p) => p.dir === dir)?.name ?? "";
  const none = !!list && !all.length;
  const pick = none ? (
    <Button variant="primary" size="sm" onClick={() => setBrowse(true)}>
      <G n="folder" />
      Add project
    </Button>
  ) : (
    <Menu
      label="Project"
      asChild
      trigger={
        <Button variant="quiet" size="sm" className="ns-pick" title="Project: where it works" disabled={!list}>
          <G n="folder" />
          {name || "Pick a project"}
          <G n="down" />
        </Button>
      }
      items={[
        ...all.map((p) => ({
          value: p.dir,
          label: p.name + (list?.default === p.dir ? " · default" : ""),
          icon: p.dir === dir ? <G n="check" /> : undefined,
        })),
        { separator: true },
        ...(dir && list?.default !== dir ? [{ value: "*default", label: "Make " + name + " the default" }] : []),
        { value: "*add", label: "Add project…" },
      ]}
      onSelect={(v) =>
        v === "*add" ? setBrowse(true) : v === "*default" ? void addProject(dir, true).then(setList) : choose(v)
      }
    />
  );
  const sheet = browse && (
    <Suspense fallback={null}>
      <FolderPicker
        open={browse}
        host={host}
        start={dir ? dir.replace(/[\\/][^\\/]+$/, "") || "/" : ""}
        onPick={add}
        onClose={() => setBrowse(false)}
      />
    </Suspense>
  );
  return { dir, name, none, error, pick, sheet };
}
