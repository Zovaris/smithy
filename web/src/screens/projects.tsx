import { Button } from "@zovaris/sephiro/button";
import { Notice } from "@zovaris/sephiro/notice";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/section-header.css";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { addProject, currentOf, loadProjects, nestKnown, PROJECT, removeProject, type Known, type ProjectList } from "../lib/projects";
import { go } from "../lib/router";
import { plural } from "../lib/text";
import { Skeleton } from "../components/skeleton";
import { Empty } from "../components/empty";
import "./projects.css";

const FolderPicker = lazy(() => import("../components/folderpicker"));

function read(): string {
  try {
    return localStorage.getItem(PROJECT) ?? "";
  } catch {
    return "";
  }
}

function since(at?: string): string {
  if (!at) return "";
  const m = Math.max(0, (Date.now() - Date.parse(at)) / 60000);
  return m < 1 ? "just now" : m < 60 ? Math.floor(m) + "m ago" : m < 2880 ? Math.floor(m / 60) + "h ago" : Math.floor(m / 1440) + "d ago";
}

function hint(k: Known): string {
  const parts = [k.sessions ? plural(k.sessions, "session", "sessions") : "", since(k.last), k.repos?.length ? plural(k.repos.length, "repo", "repos") : k.git ? "" : "no git", k.saved ? "pinned" : ""];
  return parts.filter(Boolean).join(" · ");
}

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
  const remove = (dir: string) => removeProject(dir).then(setL, (e) => setErr(String(e.message ?? e)));
  const add = (dir: string) => addProject(dir).then((n) => (setL(n), setBrowse(false), ""), (e) => String(e.message ?? e));
  return (
    <section class="page" aria-label="Projects">
      <SectionHeader as="h2" title="Projects" meta={here ? "Current: " + here : "Pick the project new sessions start in"} actions={<Button size="sm" onClick={() => setBrowse(true)}>Add a folder</Button>} />
      {err && <Notice variant="danger">{err}</Notice>}
      {!l && !err && <Skeleton shape="list" label="Reading the projects" />}
      {l && known.length === 0 && <Empty title="No projects yet" action="Add a folder" onAction={() => setBrowse(true)} command="smithy">Open smithy in a folder, or add one: it shows up here.</Empty>}
      <ul class="pj-list">
        {nestKnown(known).map(({ k, nested }) => (
          <li class={"card pj-row" + (nested ? " pj-nested" : "")} aria-current={k.dir === here ? "true" : undefined}>
            <div class="pj-main">
              <strong>{nested ? "└ " : ""}{k.name}</strong>
              <span class="pj-hint">{hint(k)}</span>
              <span class="pj-dir">{k.dir}</span>
            </div>
            {k.dir === here ? <span class="pj-cur">current</span> : <Button size="sm" variant="secondary" onClick={() => pick(k.dir)}>Switch</Button>}
            <Button size="sm" variant="quiet" title="Remove from the list (files stay)" onClick={() => remove(k.dir)}>Remove</Button>
          </li>
        ))}
      </ul>
      {browse && <Suspense fallback={null}><FolderPicker open={browse} host="" onPick={add} onClose={() => setBrowse(false)} /></Suspense>}
    </section>
  );
}
