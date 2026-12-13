import type { Item } from "./store";

// fallbacks are the role-fallback notes (the daemon's "<agent> <why> → using <entry> (role <r>)")
// at or after since, so the open conversation toasts each new one once and a replay toasts nothing.
export const fallbacks = (items: Item[], since: number): string[] =>
  items.flatMap((i) =>
    i.kind === "note" && / → using \S+ \(role \w+\)$/.test(i.text) && Date.parse(i.at) >= since ? [i.text] : [],
  );
