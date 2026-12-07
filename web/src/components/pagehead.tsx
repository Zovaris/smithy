import type { ComponentChildren } from "preact";
import { useState } from "preact/hooks";
import { Button } from "@zovaris/sephiro/button";
import "@zovaris/sephiro/css/button.css";
import "./pagehead.css";

// PageHead is a list page's head: a large title and one line under it on the left; on the right
// the scope, the time range the numbers cover, and Reload, which spins while the daemon answers.
export function PageHead({ title, sub, range, onReload, children }: {
  title: string; sub?: ComponentChildren; range?: string; onReload?: () => Promise<unknown>; children?: ComponentChildren;
}) {
  const [busy, setBusy] = useState(false);
  const reload = onReload && (() => (setBusy(true), onReload().catch(() => {}).finally(() => setBusy(false))));
  return (
    <header class="page-head">
      <div class="ph-l">
        <h2>{title}</h2>
        {sub && <p>{sub}</p>}
      </div>
      <span class="sp" />
      <div class="ph-r">
        {children}
        {range && <span class="ph-range mono">{range}</span>}
        {reload && <Button variant="secondary" size="sm" loading={busy} labels={{ loading: "Reloading" }} onClick={reload}>Reload</Button>}
      </div>
    </header>
  );
}
