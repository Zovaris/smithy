import { Glide } from "../kit/kit";
import { current, projectName } from "../lib/scope";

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
