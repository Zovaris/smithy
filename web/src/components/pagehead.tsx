import type { ComponentChildren } from "preact";
import { createPortal } from "preact/compat";
import { useState } from "preact/hooks";
import { IconButton } from "@zovaris/sephiro/icon-button";
import "@zovaris/sephiro/css/icon-button.css";
import { G } from "./glyphs";
import "./pagehead.css";
import { fails } from "../lib/notify";

export type HeadTabs = { label: string; value: string; items: { value: string; label: string }[]; onChange: (v: string) => void };

// Left and Right move between the tabs, Home and End jump to the ends; the tab under the keyboard
// is chosen at once (the panel is already loaded).
function rove(e: KeyboardEvent, t: HeadTabs) {
  const i = t.items.findIndex((x) => x.value === t.value), n = t.items.length;
  const to = e.key === "ArrowRight" ? (i + 1) % n : e.key === "ArrowLeft" ? (i - 1 + n) % n : e.key === "Home" ? 0 : e.key === "End" ? n - 1 : -1;
  if (to < 0) return;
  e.preventDefault();
  t.onChange(t.items[to].value);
  ((e.currentTarget as HTMLElement).children[to] as HTMLElement).focus();
}

// PageHead is a page's part of the sheet head (main.tsx names the page there, once): its tabs,
// one quiet line about it, then its controls (the scope, the time range the numbers cover, and
// Reload, an icon that spins while the daemon answers). It draws into the head's slot, so a page
// has no title row of its own.
export function PageHead({ sub, range, onReload, tabs, children }: {
  title?: string; sub?: ComponentChildren; range?: string; onReload?: () => Promise<unknown>; tabs?: HeadTabs; children?: ComponentChildren;
}) {
  const [busy, setBusy] = useState(false);
  const reload = onReload && (() => (setBusy(true), onReload().catch(fails("Could not reload")).finally(() => setBusy(false))));
  const slot = document.getElementById("head-slot");
  return slot && createPortal(
    <>
      {tabs && (
        <div class="ph-tabs" role="tablist" aria-label={tabs.label} onKeyDown={(e) => rove(e, tabs)}>
          {tabs.items.map((t) => <button type="button" role="tab" aria-selected={t.value === tabs.value} tabIndex={t.value === tabs.value ? 0 : -1} onClick={() => tabs.onChange(t.value)}>{t.label}</button>)}
        </div>
      )}
      {sub && <p class="ph-sub">{sub}</p>}
      <span class="sp" data-tauri-drag-region />
      <div class="ph-r">
        {children}
        {range && <span class="ph-range">{range}</span>}
        {reload && <IconButton className={"ph-reload" + (busy ? " busy" : "")} label={busy ? "Reloading" : "Reload"} title="Reload" aria-busy={busy} onClick={reload} icon={<G n="refresh" />} />}
      </div>
    </>, slot);
}

