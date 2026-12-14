import { Dialog } from "@zovaris/sephiro/dialog";
import "@zovaris/sephiro/css/dialog.css";
import { useEffect, useRef, useState } from "preact/hooks";
import type { CommitRefs, CommitRow } from "../../lib/api.gen";
import { ago, loadLog, loadRefs, refKind, refOptions, type Query } from "../../lib/commits";
import { openTool, type LogAt } from "../../lib/jump";
import { at as place, useRows } from "../../lib/virtual";
import "../files/explorer.css";
import "../pr/pr.css";
import "./log.css";

// CommitLog is /commits: the session repo's history, read-only, the way the TUI's /commits shows
// it: graph, short hash, refs, subject, author and age, a page at a time as the list scrolls. The
// bar picks the ref and filters by path and message text. A commit opens in the PR viewer (its
// message, files and diff); esc there comes back here. Keys: j/k move, enter open, / text.

// A commit's signature as git checks it: a mark for signed, bad and unknown; unsigned is blank.
const sigMark: Record<string, string> = { signed: "✓", bad: "✗", unknown: "?" };
const sigTitle: Record<string, string> = {
  signed: "Signed",
  bad: "Bad signature",
  unknown: "Signed, but git can't check it (expired, revoked or no key)",
};

export default function CommitLog({ id, at, onClose }: { id: string; at?: LogAt; onClose: () => void }) {
  const [q, setQ] = useState<Query>({ ref: at?.ref ?? "", path: at?.path ?? "", text: at?.text ?? "" });
  const [path, setPath] = useState(q.path),
    [text, setText] = useState(q.text);
  const [log, setLog] = useState<CommitRow[]>([]);
  const [more, setMore] = useState(false),
    [busy, setBusy] = useState(true);
  const [err, setErr] = useState(""),
    [notice, setNotice] = useState("");
  const [refs, setRefs] = useState<CommitRefs | null>(null);
  const [sel, setSel] = useState(at?.sel ?? 0);
  const gen = useRef(0);
  const scroller = useRef<HTMLDivElement>(null),
    list = useRef<HTMLDivElement>(null),
    find = useRef<HTMLInputElement>(null);

  // page reads the next page of the query; a reply for an older query is dropped.
  const page = (skip: number, query = q) => {
    const g = ++gen.current;
    setBusy(true);
    loadLog(id, query, skip).then(
      (lg) => {
        if (g !== gen.current) return;
        setLog((l) => (skip ? [...l, ...lg.commits] : lg.commits));
        setMore(lg.more);
        setNotice(lg.notice ?? "");
        setErr("");
        setBusy(false);
      },
      (e) => {
        if (g === gen.current) {
          setErr(String((e as Error).message ?? e));
          setBusy(false);
        }
      },
    );
  };
  useEffect(() => {
    page(0);
  }, [id, q]);
  useEffect(() => {
    loadRefs(id).then(setRefs, () => {});
  }, [id]);

  const virt = useRows({ count: log.length, scroller, list, estimate: () => 32, overscan: 20 });
  const last = virt.on ? (virt.items[virt.items.length - 1]?.index ?? 0) : log.length;
  useEffect(() => {
    if (more && !busy && last >= log.length - 30) page(log.length);
  }, [last, more, busy, log.length]);

  const go = (i: number) => {
    const j = Math.max(0, Math.min(i, log.length - 1));
    setSel(j);
    if (virt.on) virt.v.scrollToIndex(j, { align: "auto" });
    else list.current?.querySelector(`[data-index="${j}"]`)?.scrollIntoView({ block: "nearest" });
  };
  const open = (i: number) => {
    const c = log[i];
    if (c) openTool({ kind: "pr", id, sha: c.sha, back: { kind: "commits", id, at: { ...q, sel: i } } });
  };
  const apply = (n: Partial<Query>) => {
    setSel(0);
    setQ({ ...q, ...n });
  };

  useEffect(() => {
    const k = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement;
      if (t?.closest?.("input, textarea, select") || e.ctrlKey || e.metaKey || e.altKey) return;
      const act: Record<string, () => void> = {
        j: () => go(sel + 1),
        ArrowDown: () => go(sel + 1),
        k: () => go(sel - 1),
        ArrowUp: () => go(sel - 1),
        g: () => go(0),
        G: () => go(log.length - 1),
        Enter: () => open(sel),
        "/": () => find.current?.focus(),
      };
      const f = act[e.key];
      if (f) {
        e.preventDefault();
        f();
      }
    };
    addEventListener("keydown", k);
    return () => removeEventListener("keydown", k);
  });

  const now = Date.now();
  const row = (i: number) => {
    const c = log[i];
    return (
      <button
        type="button"
        class={"cm-row mono" + (i === sel ? " on" : "")}
        onClick={() => (i === sel ? open(i) : setSel(i))}
        onDblClick={() => open(i)}
        title={c.subject}
      >
        <span class="cm-sha">{c.short}</span>
        <span class={"cm-sig s-" + c.sig} title={sigTitle[c.sig] ?? ""}>
          {sigMark[c.sig] ?? ""}
        </span>
        <span class="cm-graph">{c.graph}</span>
        <span class="cm-subj">
          {c.refs.map((r) => (
            <span class={"cm-ref r-" + refKind(r)}>{r}</span>
          ))}
          <span class="cm-text">{c.subject}</span>
        </span>
        <span class="cm-who">{c.author}</span>
        <span class="cm-age">{ago(c.date, now)}</span>
      </button>
    );
  };
  const filter = (e: KeyboardEvent, n: Partial<Query>) => {
    if (e.key === "Enter") {
      e.preventDefault();
      apply(n);
    } else if (e.key === "Escape") {
      e.stopPropagation();
      (e.target as HTMLInputElement).blur();
    }
  };

  return (
    <Dialog
      open
      onClose={onClose}
      title={
        <span>
          Commits <span class="mono">{q.ref || refs?.head || "HEAD"}</span>
        </span>
      }
      className="fx-dialog pr-dialog cm-dialog"
      keys={[
        { key: "j k", label: "move" },
        { key: "enter", label: "open" },
        { key: "/", label: "text" },
        { key: "esc", label: "close" },
      ]}
    >
      <div class="pr-bar">
        <span class="pr-status">
          {err && <span class="m-D">Can't read the history: {err}</span>}
          {notice && <span class="fx-notice">{notice}</span>}
          {!err && !notice && (
            <span class="t3">
              {busy && !log.length
                ? "Reading…"
                : log.length + (more ? "+" : "") + " commit" + (log.length === 1 ? "" : "s")}
            </span>
          )}
        </span>
        <span class="fx-acts">
          <select
            class="cm-pick mono"
            aria-label="Branch or tag"
            value={q.ref}
            onChange={(e) => apply({ ref: (e.target as HTMLSelectElement).value })}
          >
            {refOptions(refs).map((o) => (
              <option value={o.v}>{o.l}</option>
            ))}
            {q.ref && !refOptions(refs).some((o) => o.v === q.ref) && <option value={q.ref}>{q.ref}</option>}
          </select>
          <input
            class="pr-find mono"
            placeholder="Path"
            aria-label="Filter by path"
            value={path}
            onInput={(e) => setPath((e.target as HTMLInputElement).value)}
            onKeyDown={(e) => filter(e, { path: path.trim().replace(/^\.\//, "") })}
          />
          <input
            ref={find}
            class="pr-find mono"
            placeholder="Message text"
            aria-label="Filter by message"
            value={text}
            onInput={(e) => setText((e.target as HTMLInputElement).value)}
            onKeyDown={(e) => filter(e, { text: text.trim() })}
          />
          {(q.ref || q.path || q.text) && (
            <button
              type="button"
              class="fx-btn"
              onClick={() => {
                setPath("");
                setText("");
                apply({ ref: "", path: "", text: "" });
              }}
            >
              Clear
            </button>
          )}
        </span>
      </div>
      <div class="fx cm-log">
        <section class="fx-pane" aria-label="Commits">
          <div class="fx-scroll" ref={scroller} tabIndex={0}>
            {!busy && !err && !notice && !log.length && <p class="t3 fx-pad">No commits match.</p>}
            <div ref={list} style={virt.on ? { height: virt.size + "px", position: "relative" } : undefined}>
              {virt.on
                ? virt.items.map((it) => (
                    <div key={it.key} data-index={it.index} ref={virt.v.measureElement} style={place(it, 0)}>
                      {row(it.index)}
                    </div>
                  ))
                : log.map((_, i) => (
                    <div key={i} data-index={i}>
                      {row(i)}
                    </div>
                  ))}
            </div>
            {busy && log.length > 0 && <p class="t3 fx-pad">Reading…</p>}
          </div>
        </section>
      </div>
    </Dialog>
  );
}
