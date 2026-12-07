import type { ComponentChildren } from "preact";
import { useState } from "preact/hooks";
import { I } from "./icons";
import "./logtable.css";

// LogRow is one line of a log-style table: its cells, how loud it is, and what opening it shows.
export type LogRow = { key: string; cells: ComponentChildren[]; level?: "warn" | "err" | ""; detail?: ComponentChildren };

// LogTable lists rows the way a log reads: monospace data on hairline rows, a 2px edge in the
// warning or error colour (error rows tinted too), a chevron that opens a row's detail, and the
// count of items under the list. cols are the headings; a "" heading hides the head row.
export function LogTable({ cols, rows, label, noun = "item", empty = "Nothing here yet." }: {
  cols: string[]; rows: LogRow[]; label: string; noun?: string; empty?: string;
}) {
  const [open, setOpen] = useState<Set<string>>(new Set());
  const flip = (k: string) => setOpen((o) => { const n = new Set(o); if (!n.delete(k)) n.add(k); return n; });
  const any = rows.some((r) => r.detail != null);
  return (
    <div class="lt" role="table" aria-label={label} style={`--lt-cols:${any ? "24px " : ""}${cols.map((_, i) => (i === cols.length - 1 ? "minmax(0,1fr)" : "auto")).join(" ")}`}>
      {cols.some(Boolean) && (
        <div class="lt-r lt-h" role="row">{any && <span role="columnheader" />}{cols.map((c) => <span role="columnheader">{c}</span>)}</div>
      )}
      {!rows.length && <p class="lt-empty t3">{empty}</p>}
      {rows.map((r) => {
        const on = open.has(r.key);
        return (
          <>
            <div class={"lt-r" + (r.level ? " " + r.level : "") + (r.detail != null ? " can" : "")} role="row" key={r.key}
              onClick={r.detail != null ? (e) => !(e.target as HTMLElement).closest("a, button") && flip(r.key) : undefined}>
              {any && (
                <span role="cell">{r.detail != null && (
                  <button type="button" class="lt-ch" aria-expanded={on} aria-label={(on ? "Close " : "Open ") + "details"} onClick={(e) => (e.stopPropagation(), flip(r.key))}><I n="chev" sm /></button>
                )}</span>
              )}
              {r.cells.map((c) => <span role="cell">{c}</span>)}
            </div>
            {on && <div class={"lt-d" + (r.level ? " " + r.level : "")} role="row"><span role="cell">{r.detail}</span></div>}
          </>
        );
      })}
      <div class="lt-f" role="row"><span role="cell">{rows.length} {rows.length === 1 ? noun : noun + "s"}</span></div>
    </div>
  );
}
