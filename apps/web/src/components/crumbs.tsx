import { crumbs } from "../lib/agenttree";
import { href } from "../lib/router";
import type { Store } from "../lib/store";
import "./agenttree.css";

/** Crumbs is the path from the root agent down to this child, each link a session; nothing for a root. */
export default function Crumbs({ store, id }: { store: Store; id: string }) {
  const up = crumbs(store, id);
  if (!up.length) return null;
  return (
    <nav class="crumbs t3" aria-label="Parent agents">
      {up.map((x) => (
        <>
          <a href={href({ name: "session", id: x.id })} title={x.title}>
            {x.title}
          </a>
          <span class="crumb-sep" aria-hidden="true">
            ›
          </span>
        </>
      ))}
    </nav>
  );
}
