import { useEffect, useRef, useState } from "preact/hooks";
import type { CommitRefs, CommitRow } from "../../lib/api.gen";
import { ago, loadLog, loadRefs, refKind, refOptions, type Query } from "../../lib/commits";
import { openTool, type LogAt } from "../../lib/jump";
import { at as place, useRows } from "../../lib/virtual";
import { Btn, Empty, Select } from "../../kit/kit";
import { Layer } from "../review/layer";
import "./log.css";

// The history of the session's project, read only: a page at a time as the list scrolls. A commit
// opens in the view of the change, and closing that comes back here.

// A commit's signature as git checks it: a mark for signed, bad and unknown; unsigned is blank.
const clean = (p: string) => p.trim().replace(/^\.\//, "");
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

  const virt = useRows({ count: log.length, scroller, list, estimate: () => 38, overscan: 20 });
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
        class={"ct-row" + (i === sel ? " on" : "")}
        onClick={() => (i === sel ? open(i) : setSel(i))}
        onDblClick={() => open(i)}
        title={c.subject}
      >
        <span class="ct-sha">{c.short}</span>
        <span class={"ct-sig s-" + c.sig} title={sigTitle[c.sig] ?? ""}>
          {sigMark[c.sig] ?? ""}
        </span>
        <span class="ct-graph">{c.graph}</span>
        <span class="ct-subj">
          {c.refs.map((r) => (
            <span class={"ct-ref r-" + refKind(r)}>{r}</span>
          ))}
          <span class="ct-text">{c.subject}</span>
        </span>
        <span class="ct-who">{c.author}</span>
        <span class="ct-age">{ago(c.date, now)}</span>
      </button>
    );
  };
  const filter = (e: KeyboardEvent, n: Partial<Query>) => {
    if (e.key === "Enter") {
      e.preventDefault();
      apply(n);
    } else if (e.key === "Escape") {
      e.preventDefault();
      (e.target as HTMLInputElement).blur();
    }
  };

  const ref = q.ref || refs?.head || "HEAD";
  const opts = refOptions(refs);
  const names = Object.fromEntries(opts.map((o) => [o.l, o.v]));
  return (
    <Layer
      id={id}
      kind="commits"
      close={onClose}
      t={ref}
      sub={
        busy && !log.length ? "Reading" : `${log.length}${more ? "+" : ""} ${log.length === 1 ? "commit" : "commits"}`
      }
      keys={[
        ["j k", "move"],
        ["enter", "open"],
        ["/", "search"],
        ["esc", "close"],
      ]}
    >
      <div class="ly-bar">
        {opts.length > 0 && (
          <Select
            v={opts.find((o) => o.v === q.ref)?.l ?? q.ref}
            of={opts.map((o) => o.l)}
            label="Branch or tag"
            set={(l) => apply({ ref: names[l] ?? l })}
          />
        )}
        <input
          ref={find}
          class="ly-find"
          placeholder="Words in the message"
          aria-label="Words in the message"
          value={text}
          onInput={(e) => setText((e.target as HTMLInputElement).value)}
          onBlur={() => text.trim() !== q.text && apply({ text: text.trim() })}
          onKeyDown={(e) => filter(e, { text: text.trim() })}
        />
        <input
          class="ly-find"
          placeholder="A file or folder"
          aria-label="A file or folder"
          value={path}
          onInput={(e) => setPath((e.target as HTMLInputElement).value)}
          onBlur={() => clean(path) !== q.path && apply({ path: clean(path) })}
          onKeyDown={(e) => filter(e, { path: clean(path) })}
        />
        {(q.ref || q.path || q.text) && (
          <Btn
            s
            k="g"
            i="x"
            on={() => {
              setPath("");
              setText("");
              apply({ ref: "", path: "", text: "" });
            }}
          >
            Clear
          </Btn>
        )}
        {err && <span class="ly-no">Could not read the history: {err}</span>}
        {notice && <span class="t3">{notice}</span>}
      </div>
      <section class="ly-pane" aria-label="Commits">
        <div class="ly-scroll" ref={scroller} tabIndex={0}>
          {!busy && !err && !notice && !log.length && (
            <Empty i="commit" t="No commits match" d="Try other words, or clear the search." />
          )}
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
          {busy && log.length > 0 && <p class="ly-pad">Reading</p>}
        </div>
      </section>
    </Layer>
  );
}
