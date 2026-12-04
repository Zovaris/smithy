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
import { cellsOf, loadForge, toneClass } from "../lib/forge";
import { Skeleton } from "../components/skeleton";
import "./stats.css";

const EVERY = 5000;

// Stats is the forge at a glance, the views `smithy stats` had: Overview, Agents, Incoming,
// Decisions, Done, Activity, Worktrees, Plans, System and History, read from GET /v1/stats every
// few seconds. Each row opens its details.
export default function Stats() {
  const [all, setAll] = useScope();
  const [rep, setRep] = useState<StatsReport | null>(null);
  const [err, setErr] = useState("");
  const [tab, setTab] = useState("Overview");
  const [open, setOpen] = useState<StatsRow | null>(null);
  useEffect(() => {
    let live = true;
    const load = () => loadForge(all).then((r) => live && (setRep(r), setErr("")), (e) => live && setErr(String(e?.message ?? e)));
    load();
    const t = setInterval(load, EVERY);
    return () => ((live = false), clearInterval(t));
  }, [all]);
  if (!rep) return err ? <section class="page"><Notice variant="danger">{err}</Notice></section> : <Skeleton shape="list" label="Reading the forge" />;
  const view = rep.views.find((v) => v.name === tab) ?? rep.views[0];
  return (
    <section class="page fg" aria-label="Stats">
      <header>
        <h2>Stats</h2>
        <p>{rep.repo} · {rep.watch}{rep.demo ? " · demo" : ""}</p>
        <Scope all={all} onChange={setAll} />
      </header>
      {err && <Notice variant="danger">{err}</Notice>}
      <Tabs ariaLabel="Stats views" value={view.name} onValueChange={setTab} items={rep.views.map((v) => ({ value: v.name, label: v.name }))}>
        <p class="t3 fg-meaning">{view.meaning}</p>
        <ViewTable view={view} onOpen={setOpen} />
      </Tabs>
      {open && <Detail row={open} onClose={() => setOpen(null)} />}
    </section>
  );
}

type R = Record<string, unknown> & { id: string; row: StatsRow };

function ViewTable({ view, onOpen }: { view: StatsView; onOpen: (r: StatsRow) => void }) {
  const n = view.cols.length;
  const rows: R[] = view.rows.map((r, i) => ({ id: String(i), row: r, ...cellsOf(r, n) }));
  const status = (c: string) => c === "" || ["stage", "result", "outcome", "state", "kind"].includes(c);
  const columns = view.cols.map((c, i) => ({
    key: "c" + i,
    label: c,
    render: (r: R) => {
      const s = String(r["c" + i] ?? "");
      if (r.row.head) return i === 0 ? <strong class="fg-head">{r.row.cells.filter(Boolean).join("  ")}</strong> : null;
      const cls = (i === 0 || status(c)) ? toneClass(r.row.tone) : "";
      if (i === 0 && r.row.detail?.length) return <Button variant="quiet" size="sm" className={"fg-open " + cls} onClick={() => onOpen(r.row)}>{s}</Button>;
      if (r.row.url && /^#\d+$/.test(s)) return <a href={r.row.url} target="_blank" rel="noreferrer">{s}</a>;
      return <span class={cls}>{s}</span>;
    },
  }));
  return (
    <div class="card scrollx">
      <Table density="compact" rowKey="id" rows={rows} columns={columns} emptyMessage="Nothing here yet." />
    </div>
  );
}

function Detail({ row, onClose }: { row: StatsRow; onClose: () => void }) {
  const title = row.cells.slice(0, 2).filter(Boolean).join(" · ");
  return (
    <Dialog open onClose={onClose} title={title} escHint
      footer={<span class="btns">{row.url && <Button onClick={() => window.open(row.url, "_blank", "noreferrer")}>Open link</Button>}<Button onClick={onClose}>Close</Button></span>}>
      <dl class="fg-detail">
        {(row.detail ?? []).map(([k, v], i) => (
          <div key={i}><dt>{String(k)}</dt><dd>{String(v)}</dd></div>
        ))}
      </dl>
    </Dialog>
  );
}
