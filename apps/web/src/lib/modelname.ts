// What a model is called: the name its agent gives it, asked once for each agent, else its id without
// the provider before it.
import { useEffect, useState } from "preact/hooks";
import { loadModels, type Model } from "./setup";

/** nameOf is a model's name among those its agent reports; with no id, the one the agent starts with, if it says. */
export function nameOf(models: Model[], id: string): string {
  const m = models.find((x) => (id ? x.id === id : x.default));
  return m?.name || (m?.id ?? id).split("/").pop()!;
}

const asked = new Map<string, Promise<Model[]>>();
const ask = (agent: string) => {
  if (!asked.has(agent))
    asked.set(
      agent,
      loadModels(agent).then(
        (l) => l.models ?? [],
        () => (asked.delete(agent), []),
      ),
    );
  return asked.get(agent)!;
};

/** useModelName is nameOf for an agent's model; it asks the agent only while on. */
export function useModelName(agent: string, id: string, on = true): string {
  const [l, set] = useState<Model[]>([]);
  useEffect(() => {
    let here = on && !!agent;
    set([]);
    if (here) void ask(agent).then((x) => here && set(x));
    return () => void (here = false);
  }, [agent, on]);
  return nameOf(l, id);
}
