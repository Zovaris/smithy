import { Scope, useScope } from "../components/scope";
import { Button } from "@zovaris/sephiro/button";
import { Dialog } from "@zovaris/sephiro/dialog";
import { Notice } from "@zovaris/sephiro/notice";
import { Table } from "@zovaris/sephiro/table";
import { Tabs } from "@zovaris/sephiro/tabs";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/dialog.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/table.css";
import "@zovaris/sephiro/css/tabs.css";
import { useEffect, useState } from "preact/hooks";
import type { StatsReport, StatsRow, StatsView } from "../lib/api.gen";
import { cellsOf, change, loadForge, sections, toneClass, usedCols } from "../lib/forge";
import { EmptyState } from "@zovaris/sephiro/empty-state";
import "@zovaris/sephiro/css/empty-state.css";
import { Skeleton } from "../components/skeleton";
import { LoadError } from "../components/loaderr";
import { PageHead } from "../components/pagehead";
import { LogTable } from "../components/logtable";
import "./stats.css";
import { openExternal, safeHref } from "../lib/href";

const EVERY = 5000;

// Stats is the forge at a glance, the views `smithy stats` had: Overview, Agents, Incoming,
// Decisions, Done, Activity, Worktrees, Plans, System and History, read from GET /v1/stats every
// few seconds. Each row opens its details.
export default function Stats() {
  const [all, setAll] = useScope();
  const [rep, setRep] = useState<StatsReport | null>(null);
  const [err, setErr] = useState("");
  const [n, setN] = useState(0);
  const [tab, setTab] = useState("Overview");
  const [open, setOpen] = useState<StatsRow | null>(null);
  useEffect(() => {
    let live = true;
    const load = () => loadForge(all).then((r) => live && (setRep(r), setErr("")), (e) => live && setErr(String(e?.message ?? e)));
    load();
    const t = setInterval(load, EVERY);
    return () => ((live = false), clearInterval(t));
  }, [all, n]);
  if (!rep) return err ? <section class="page"><PageHead title="Stats" /><LoadError what="stats" err={err} onRetry={() => (setErr(""), setN(n + 1))} /></section> : <Skeleton shape="list" label="Reading the forge" />;
  const view = rep.views.find((v) => v.name === tab) ?? rep.views[0];
  if (!view) return <section class="page"><Notice>The daemon sent no stats views.</Notice></section>;
  return (
    <section class="page fg" aria-label="Stats">
      <PageHead title="Stats" sub={<>{rep.repo} · {rep.watch}{rep.demo ? " · demo" : ""}</>} range={RANGE[view.name]}
        onReload={() => loadForge(all).then((r) => (setRep(r), setErr("")), (e) => setErr(String(e?.message ?? e)))}>
        <Scope all={all} onChange={setAll} />
      </PageHead>
      {err && <Notice variant="danger">{err}</Notice>}
      <Tabs ariaLabel="Stats views" value={view.name} onValueChange={setTab} items={rep.views.map((v) => ({ value: v.name, label: v.name }))}>
        <p class="t3 fg-meaning">{view.meaning}</p>
        <Metrics view={view} />
        <ViewTable view={view} onOpen={setOpen} />
      </Tabs>
      {open && <Detail row={open} onClose={() => setOpen(null)} />}
    </section>
  );
}

type R = Record<string, unknown> & { id: string; row: StatsRow };

// RANGE is the time a view's numbers cover, shown in the head.
const RANGE: Record<string, string> = { Overview: "last 24 h", Activity: "last 7 days", History: "last 30 days" };

// Metrics puts a label/value view's plain counts (a whole number, nothing else) in one row of
// big numbers split by hairlines, up to six. A count the daemon also sends for the period before
// shows its change under it.
function Metrics({ view }: { view: StatsView }) {
  if (!view.cols.every((c) => c === "")) return null;
  const m = view.rows.filter((r) => !r.head && /^\d[\d,]*$/.test(String(r.cells[1] ?? "").trim())).slice(0, 6);
  if (m.length < 2) return null;
  return (
    <dl class="fg-metrics">
      {m.map((r, i) => (
        <div key={i}><dt>{r.cells[0]}</dt><dd class={r.tone === "err" ? toneClass(r.tone) : ""}>{r.cells[1]}</dd>
          {r.prev != null && <dd class="fg-prev">{change(Number(String(r.cells[1]).replace(/,/g, "")), Number(r.prev))}</dd>}</div>
      ))}
    </dl>
  );
}

// ViewTable shows a view as one card per section (the rows under each heading row, the heading as
// the card's title and count), leaving out the columns no row fills. A view with no rows says so.
function ViewTable({ view, onOpen }: { view: StatsView; onOpen: (r: StatsRow) => void }) {
  const parts = sections(view.rows);
  if (view.name === "Activity" && parts.length) return <Activity view={view} />;
  if (!parts.length) return <EmptyState className="card fg-empty" compact title={"Nothing in " + view.name + " yet"} description="It fills in as the forge works." />;
  const keep = usedCols(view.cols, view.rows.filter((r) => !r.head));
  const status = (c: string) => c === "" || ["stage", "result", "outcome", "state", "kind"].includes(c);
  const columns = keep.map((i) => {
    const c = view.cols[i];
    return {
      key: "c" + i,
      label: c,
      render: (r: R) => {
        const s = String(r["c" + i] ?? "");
        const cls = (i === 0 || status(c)) ? toneClass(r.row.tone) : "";
        if (i === 0 && r.row.detail?.length) return <Button variant="quiet" size="sm" className={"fg-open " + cls} onClick={() => onOpen(r.row)}>{s}</Button>;
        if (r.row.url && /^#\d+$/.test(s)) return <a href={safeHref(r.row.url)} target="_blank" rel="noreferrer">{s}</a>;
        return <span class={cls}>{s === "-" ? "" : s}</span>;
      },
    };
  });
  const labels = view.cols.every((c) => c === "");
  return (
    <div class={"fg-parts" + (labels ? " kv" : "")}>
      {parts.map((p, k) => (
        <section class="fg-part" key={k} aria-label={p.title || view.name}>
          {(p.title || parts.length > 1) && <h3 class="fg-title">{p.title || view.name}<span class="t3">{p.rows.length}</span></h3>}
          <div class={"card scrollx" + (labels ? " fg-kv" : "")}>
            <Table density="compact" rowKey="id" rows={p.rows.map((r, j) => ({ id: String(j), row: r, ...cellsOf(r, view.cols.length) }))} columns={columns} emptyMessage="Nothing here yet." />
          </div>
        </section>
      ))}
    </div>
  );
}

// Activity is the event log as a log: one mono line per event, warnings and errors marked at the
// edge, a row's details under it.
function Activity({ view }: { view: StatsView }) {
  const rows = view.rows.filter((r) => !r.head);
  return (
    <LogTable label="Activity" noun="event" cols={view.cols} grow={view.cols.indexOf("what")} rows={rows.map((r, i) => ({
      key: String(i),
      level: r.tone === "err" ? "err" : r.tone === "warn" ? "warn" : "",
      cells: r.cells.map((c) => (c === "-" ? "" : c)),
      detail: r.detail?.length ? r.detail.map(([k, v]) => String(k) + ": " + String(v)).join("\n") : undefined,
    }))} />
  );
}

function Detail({ row, onClose }: { row: StatsRow; onClose: () => void }) {
  const title = row.cells.slice(0, 2).filter(Boolean).join(" · ");
  return (
    <Dialog open onClose={onClose} title={title} escHint
      footer={<span class="btns">{row.url && <Button onClick={() => openExternal(row.url)}>Open link</Button>}<Button onClick={onClose}>Close</Button></span>}>
      <dl class="fg-detail">
        {(row.detail ?? []).map(([k, v], i) => (
          <div key={i}><dt>{String(k)}</dt><dd>{String(v)}</dd></div>
        ))}
      </dl>
    </Dialog>
  );
}
