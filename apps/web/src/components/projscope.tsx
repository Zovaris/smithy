import { useState } from "preact/hooks";
import { Glide } from "../kit/kit";
import { current, projectName, scopeAll, setScopeAll } from "../lib/scope";

/** useScope is whether a project view shows every project; changing it changes it for every view. */
export function useScope(): [boolean, (all: boolean) => void] {
  const [all, set] = useState(scopeAll);
  return [all, (a) => (setScopeAll(a), set(a))];
}

// ProjScope is a project view's scope: the project in use, or all of them.
export function ProjScope({ all, set }: { all: boolean; set: (all: boolean) => void }) {
  const d = current();
  if (!d) return null;
  return (
    <Glide cls="seg" label="Scope">
      <button type="button" aria-pressed={!all} onClick={() => set(false)}>
        {projectName(d)}
      </button>
      <button type="button" aria-pressed={all} onClick={() => set(true)}>
        All projects
      </button>
    </Glide>
  );
}
