import type { ComponentChildren } from "preact";
import { createPortal } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { Skeleton as Sk } from "@zovaris/sephiro/skeleton";
import "@zovaris/sephiro/css/skeleton.css";
import { SKELETON_DELAY } from "./skeleton";
import "./pagesk.css";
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

// PageHead is a page's head: the sheet head names the page (main.tsx, once, in 22px) and this
// draws one quiet line about it and its controls into the head's slot (the scope, the time range
// the numbers cover, Reload, an icon that spins while the daemon answers, and at most one primary
// action, always last). A page's tabs sit in the page itself, on a 32px row right under the head.
export function PageHead({ sub, range, onReload, tabs, children }: {
  title?: string; sub?: ComponentChildren; range?: string; onReload?: () => Promise<unknown>; tabs?: HeadTabs; children?: ComponentChildren;
}) {
  const [busy, setBusy] = useState(false);
  const reload = onReload && (() => (setBusy(true), onReload().catch(fails("Could not reload")).finally(() => setBusy(false))));
  const slot = document.getElementById("head-slot");
  return (
    <>
      {tabs && (
        <div class="ph-tabs" role="tablist" aria-label={tabs.label} onKeyDown={(e) => rove(e, tabs)}>
          {tabs.items.map((t) => <button type="button" role="tab" aria-selected={t.value === tabs.value} tabIndex={t.value === tabs.value ? 0 : -1} onClick={() => tabs.onChange(t.value)}>{t.label}</button>)}
        </div>
      )}
      {slot && createPortal(
        <>
          {sub && <p class="ph-sub">{sub}</p>}
          <span class="sp" data-tauri-drag-region />
          <div class="ph-r">
            {range && <span class="ph-range">{range}</span>}
            {reload && <IconButton className={"ph-reload" + (busy ? " busy" : "")} label={busy ? "Reloading" : "Reload"} title="Reload" aria-busy={busy} onClick={reload} icon={<G n="refresh" />} />}
            {children}
          </div>
        </>, slot)}
    </>
  );
}


// A page's loading view in the shape of that page: the real head (its title is known before any
// data) and placeholder blocks at the sizes and places the loaded blocks take, so nothing moves
// when the data lands. The blocks take their room at once; their shimmer shows after
// SKELETON_DELAY, so a fast load shows only the head.
function useOn() {
  const [on, set] = useState(false);
  useEffect(() => {
    const t = setTimeout(() => set(true), SKELETON_DELAY);
    return () => clearTimeout(t);
  }, []);
  return on;
}

export const Ln = ({ w, h = 12 }: { w: number | string; h?: number }) => <Sk width={w} height={h} />;

// Shell is a loading block of a page; Page is a whole page with its head.
export function Shell({ cls = "", label, children }: { cls?: string; label: string; children: ComponentChildren }) {
  const on = useOn();
  return <div class={"skp " + cls + (on ? " on" : "")} role="status" aria-busy="true" aria-label={label}>{children}</div>;
}

export function Page({ title, label, cls = "", sub = 240, ctl = [], head, children }: {
  title: string; label: string; cls?: string; sub?: number | 0; ctl?: number[]; head?: ComponentChildren; children: ComponentChildren;
}) {
  const on = useOn();
  return (
    <section class={"page skp " + cls + (on ? " on" : "")} aria-busy="true" aria-label={label}>
      {head ?? <PageHead title={title} sub={sub ? <Ln w={sub} /> : undefined}>{ctl.map((w) => <Sk width={w} height={32} />)}</PageHead>}
      {children}
    </section>
  );
}

// Tbl is n table rows of height h, one placeholder per column width.
export function Tbl({ n, h = 33, cols, cls = "" }: { n: number; h?: number; cols: (number | string)[]; cls?: string }) {
  return (
    <div class={"sk-tbl " + cls}>
      {Array.from({ length: n }, (_, i) => (
        <div class="sk-tr" style={{ height: h + "px" }} key={i}>
          {cols.map((w, j) => <span class="sk-td" key={j}>{w !== "" && <Ln w={typeof w === "number" ? Math.max(Math.min(w, 16), w - ((i * 7 + j * 13) % 3) * 8) : w} />}</span>)}
        </div>
      ))}
    </div>
  );
}

// The pages' own shapes.

export function StatsSk() {
  return (
    <Page title="Stats" label="Reading the forge" cls="fg" sub={160} ctl={[96, 64, 32]}>
      <div>
      <p class="fg-meaning"><Ln w={420} /></p>
      <dl class="fg-metrics">
        {[56, 52, 40, 40, 64, 96].map((w) => <div><dt><Ln w={w} /></dt><dd><Ln w={20} h={22} /></dd><dd class="fg-prev"><Ln w={0} h={16} /></dd></div>)}
      </dl>
      <div class="fg-parts kv">
        {[6, 7, 1, 2].map((n) => (
          <section class="fg-part">
            <h3 class="fg-title"><Ln w={72} /></h3>
            <Tbl n={n} cls="sk-box sk-kv" cols={[72, 120]} />
          </section>
        ))}
      </div>
      </div>
    </Page>
  );
}

export function BoardSk() {
  return (
    <Page title="Board" label="Reading the task files" cls="bd" sub={200} ctl={[200, 120, 32]}>
      <div class="sph-task-board">
        {[2, 1, 2, 0].map((n) => (
          <section class="sph-task-board__column">
            <header class="sph-task-board__head"><Ln w={40} /><Ln w={10} /></header>
            {n ? <ul class="sph-task-board__list">{Array.from({ length: n }, (_, i) => <li class="sph-task-board__card sk-card"><Ln w={i ? "70%" : "85%"} h={13} /><Ln w={56} h={13} /></li>)}</ul>
              : <p class="sph-task-board__column-empty"><Ln w={96} /></p>}
          </section>
        ))}
      </div>
    </Page>
  );
}

export function PlansSk() {
  return (
    <Page title="Plans" label="Reading the plans" sub={260} ctl={[96]}>
      <div><Tbl cls="sk-box" n={8} h={35} cols={[180, "36%", 72, 24, 24, 24, 48]} /></div>
    </Page>
  );
}

export function PlanSk({ crumbs, title }: { crumbs: ComponentChildren; title?: string }) {
  return (
    <Page title="" label="Reading the plan" cls="pl" head={<header>{crumbs}<h2>{title ?? <Ln w={220} h={20} />}</h2><p><Ln w={280} /></p></header>}>
      <section class="pl-sec">
        <h3><Ln w={40} /></h3>
        <div><Tbl n={6} h={32} cols={[24, 56, 40, "50%"]} /></div>
      </section>
    </Page>
  );
}

export function FileSk({ crumbs }: { crumbs: ComponentChildren }) {
  return (
    <Page title="" label="Reading the file" cls="pl" head={<header>{crumbs}<h2><Ln w={260} h={20} /></h2></header>}>
      <div class="card pl-fields"><Tbl n={3} h={20} cols={[96, 160]} /></div>
      <div class="card pl-doc"><Tbl n={6} h={22} cols={["70%"]} /></div>
    </Page>
  );
}

export function ProjectsRowsSk() {
  return (
    <Shell cls="sk-pj" label="Reading the projects">
      <ul class="pj-list">{[120, 96, 140].map((w) => <li class="pj-row"><span class="pj-main"><span><Ln w={w} /></span><span><Ln w="60%" /></span><span><Ln w={64} /></span><span><Ln w={48} /></span><span><Ln w={24} /></span><span /></span><span class="pj-acts" /></li>)}</ul>
    </Shell>
  );
}

export function ChartsSk() {
  return (
    <Shell cls="charts" label="Reading the sessions">
      {[0, 1, 2, 3].map(() => <div class="gc sk-gc"><Ln w={140} /><Ln w="100%" h={72} /></div>)}
    </Shell>
  );
}

export function LifetimeSk() {
  return (
    <Shell cls="lifetime" label="Reading the events log">
      <div class="life-stats">{[0, 1, 2, 3, 4, 5].map(() => <div class="card sk-stat"><Ln w={56} /><Ln w={72} h={18} /></div>)}</div>
      <div><div class="sk-sh"><Ln w={64} /></div><div class="card life-heat"><Ln w="100%" h={180} /><Ln w={260} /></div></div>
      <div><div class="sk-sh"><Ln w={80} /></div><Tbl n={9} h={36} cols={[64, 64, 64, 64, 64, 48]} /></div>
    </Shell>
  );
}

export function ConvSk() {
  return (
    <Shell cls="sk-conv" label="Reading the conversation">
      <div class="sk-you"><Ln w={140} h={44} /></div>
      <div class="sk-agent"><Ln w={24} h={24} /><div><Ln w={160} /><Ln w="80%" /><Ln w="64%" /><Ln w="100%" h={112} /></div></div>
    </Shell>
  );
}
