import type { ComponentChildren } from "preact";
import { useState } from "preact/hooks";
import { IconButton } from "@zovaris/sephiro/icon-button";
import "@zovaris/sephiro/css/icon-button.css";
import { G } from "./glyphs";
import "./pagehead.css";
import { fails } from "../lib/notify";

// PageHead is a list page's head: a large title with its controls on the same row (the scope,
// the time range the numbers cover, and Reload, an icon that spins while the daemon answers),
// and one line under it.
export function PageHead({ title, sub, range, onReload, children }: {
  title: string; sub?: ComponentChildren; range?: string; onReload?: () => Promise<unknown>; children?: ComponentChildren;
}) {
  const [busy, setBusy] = useState(false);
  const reload = onReload && (() => (setBusy(true), onReload().catch(fails("Could not reload")).finally(() => setBusy(false))));
  return (
    <header class="page-head">
      <h2>{title}</h2>
      <div class="ph-r">
        {children}
        {range && <span class="ph-range">{range}</span>}
        {reload && <IconButton className={"ph-reload" + (busy ? " busy" : "")} label={busy ? "Reloading" : "Reload"} title="Reload" aria-busy={busy} onClick={reload} icon={<G n="refresh" />} />}
      </div>
      {sub && <p>{sub}</p>}
    </header>
  );
}
