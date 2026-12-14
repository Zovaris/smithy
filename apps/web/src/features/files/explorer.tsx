import { Dialog } from "@zovaris/sephiro/dialog";
import "@zovaris/sephiro/css/dialog.css";
import { useEffect, useMemo, useRef, useState } from "preact/hooks";
import {
  CHUNK,
  diff,
  diffClass,
  find,
  isMd,
  listDir,
  search,
  mark,
  marks as loadMarks,
  missing,
  readChunk,
  rows as flatten,
  split,
  type Entry,
  type Span,
  type Win,
} from "../../lib/files";
import { at, useRows } from "../../lib/virtual";
import type { FileHit } from "../../lib/api.gen";
import "./explorer.css";
import { Md } from "../../components/md";
import { keys } from "../../lib/keys";

// Explorer is /files: the open session's folder, read-only. The tree loads one level per opened
// folder; each open file is a tab that loads its lines in windows as you scroll, highlighted by
// the daemon; changed files carry their git mark and open their diff. Nothing here writes.

type Tab = {
  path: string;
  goto?: number;
  mark?: number;
  total?: number;
  notice?: string;
  chunks: Record<number, Win>;
  asked: Set<number>;
  diff?: string[];
  showDiff: boolean;
  split?: boolean;
  rendered?: boolean;
};

const base = (p: string) => p.slice(p.lastIndexOf("/") + 1);
const LINE = 20;

function Code({ spans, line }: { spans?: Span[]; line: string }) {
  if (!spans) return <>{line || " "}</>;
  return <>{spans.length ? spans.map(([c, t]) => (c ? <span class={"hl-" + c}>{t}</span> : t)) : " "}</>;
}

function Lines({ id, tab, bump }: { id: string; tab: Tab; bump: () => void }) {
  const scroller = useRef<HTMLDivElement>(null),
    list = useRef<HTMLDivElement>(null);
  const total = tab.total ?? 0;
  const v = useRows({ count: total, scroller, list, estimate: () => LINE, overscan: 30 });
  const first = v.on ? (v.items[0]?.index ?? 0) : 0,
    last = v.on ? (v.items[v.items.length - 1]?.index ?? 0) + 1 : total;
  useEffect(() => {
    for (const c of missing(first, last, tab.asked)) {
      tab.asked.add(c);
      readChunk(id, tab.path, c).then(
        (w) => {
          tab.chunks[c] = w;
          bump();
        },
        () => tab.asked.delete(c),
      );
    }
  }, [first, last, tab]);
  useEffect(() => {
    const g = tab.goto;
    if (!g || !total) return;
    tab.goto = undefined;
    if (v.on) v.v.scrollToIndex(g - 1, { align: "center" });
    else if (scroller.current)
      scroller.current.scrollTop = Math.max((g - 1) * LINE - scroller.current.clientHeight / 3, 0);
  }, [total, v.on]);
  const line = (i: number) => {
    const w = tab.chunks[Math.floor(i / CHUNK)],
      k = i - (w?.offset ?? 0);
    return (
      <div class={"fx-line" + (i === tab.mark ? " on" : "")} data-index={i}>
        <span class="fx-num">{i + 1}</span>
        <span class="fx-code">{w ? <Code spans={w.spans?.[k]} line={w.lines[k] ?? ""} /> : " "}</span>
      </div>
    );
  };
  const gutter = String(Math.max(total, 1)).length;
  return (
    <div class="fx-scroll mono" ref={scroller} style={{ "--gutter": gutter + 1 + "ch" }}>
      <div ref={list} style={v.on ? { height: v.size + "px", position: "relative" } : undefined}>
        {v.on
          ? v.items.map((it) => (
              <div key={it.key} style={at(it, 0) + `;height:${LINE}px`}>
                {line(it.index)}
              </div>
            ))
          : Array.from({ length: total }, (_, i) => line(i))}
      </div>
    </div>
  );
}

function Tree({
  kids,
  open,
  sel,
  marks,
  onPick,
}: {
  kids: Record<string, Entry[]>;
  open: Set<string>;
  sel: string;
  marks: Record<string, string>;
  onPick: (p: string, dir: boolean) => void;
}) {
  const scroller = useRef<HTMLDivElement>(null),
    list = useRef<HTMLDivElement>(null);
  const all = useMemo(() => flatten(kids, open), [kids, open]);
  const v = useRows({
    count: all.length,
    scroller,
    list,
    estimate: () => 32,
    key: (i) => all[i]?.path ?? i,
    overscan: 12,
  });
  const row = (i: number) => {
    const r = all[i],
      m = mark(r, marks);
    return (
      <button
        type="button"
        class={"fx-row" + (r.path === sel ? " on" : "")}
        data-index={i}
        style={{ paddingLeft: 8 + r.depth * 14 + "px" }}
        aria-expanded={r.dir ? open.has(r.path) : undefined}
        onClick={() => onPick(r.path, r.dir)}
        title={r.path}
      >
        <span class="fx-twist" aria-hidden="true">
          {r.dir ? (open.has(r.path) ? "▾" : "▸") : ""}
        </span>
        <span class={"fx-name" + (r.dir ? " dir" : "")}>{r.name}</span>
        {m && (
          <span class={"fx-mark m-" + (m === "•" ? "dot" : m)} aria-label={m === "•" ? "has changes" : "change " + m}>
            {m}
          </span>
        )}
      </button>
    );
  };
  return (
    <nav class="fx-tree" ref={scroller} aria-label="Files">
      <div ref={list} style={v.on ? { height: v.size + "px", position: "relative" } : undefined}>
        {!kids[""] && <p class="t3 fx-pad">Reading…</p>}
        {kids[""]?.length === 0 && <p class="t3 fx-pad">Empty folder.</p>}
        {v.on
          ? v.items.map((it) => (
              <div key={it.key} style={at(it, 0)}>
                {row(it.index)}
              </div>
            ))
          : all.map((_, i) => row(i))}
      </div>
    </nav>
  );
}

function Jump({ id, onOpen, onClose }: { id: string; onOpen: (p: string) => void; onClose: () => void }) {
  const [query, setQuery] = useState(""),
    [hits, setHits] = useState<string[]>([]),
    [i, setI] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    setTimeout(() => input.current?.focus());
  }, []);
  useEffect(() => {
    let live = true;
    const t = setTimeout(
      () =>
        find(id, query).then(
          (p) => {
            if (live) {
              setHits(p);
              setI(0);
            }
          },
          () => {},
        ),
      80,
    );
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, [query]);
  const key = (e: KeyboardEvent) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setI((n) => Math.min(n + 1, hits.length - 1));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setI((n) => Math.max(n - 1, 0));
    } else if (e.key === "Enter" && hits[i]) {
      e.preventDefault();
      onOpen(hits[i]);
    } else if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      onClose();
    }
  };
  return (
    <div class="fx-jump" role="dialog" aria-label="Go to file">
      <input
        ref={input}
        class="mono"
        placeholder="Go to file"
        value={query}
        onInput={(e) => setQuery((e.target as HTMLInputElement).value)}
        onKeyDown={key}
        role="combobox"
        aria-expanded="true"
        aria-controls="fx-hits"
      />
      <ul id="fx-hits" role="listbox">
        {hits.map((p, n) => (
          <li
            role="option"
            aria-selected={n === i}
            class={n === i ? "on" : ""}
            onMouseDown={(e) => {
              e.preventDefault();
              onOpen(p);
            }}
          >
            <b>{base(p)}</b> <span class="t3">{p}</span>
          </li>
        ))}
        {!hits.length && <li class="t3">No matching files.</li>}
      </ul>
    </div>
  );
}

function Grep({ id, onOpen, onClose }: { id: string; onOpen: (h: FileHit) => void; onClose: () => void }) {
  const [query, setQuery] = useState(""),
    [res, setRes] = useState<{
      q: string;
      hits: FileHit[];
      hidden?: number;
      truncated?: boolean;
      notice?: string;
    } | null>(null),
    [i, setI] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    setTimeout(() => input.current?.focus());
  }, []);
  useEffect(() => {
    if (!query.trim()) return setRes(null);
    let live = true;
    const t = setTimeout(
      () =>
        search(id, query).then(
          (r) => {
            if (live) {
              setRes({ q: query, ...r });
              setI(0);
            }
          },
          (e) => {
            if (live) {
              setRes({ q: query, hits: [], notice: "can't search: " + String((e as Error).message ?? e) });
              setI(0);
            }
          },
        ),
      200,
    );
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, [query]);
  const hits = res?.hits ?? [];
  const key = (e: KeyboardEvent) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setI((n) => Math.min(n + 1, hits.length - 1));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setI((n) => Math.max(n - 1, 0));
    } else if (e.key === "Enter" && hits[i]) {
      e.preventDefault();
      onOpen(hits[i]);
    } else if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      onClose();
    }
  };
  const foot = [
    res?.truncated ? "only the first " + hits.length + " matches" : "",
    res?.hidden ? res.hidden + " sensitive file" + (res.hidden === 1 ? "" : "s") + " hidden" : "",
    res?.notice ?? "",
  ]
    .filter(Boolean)
    .join(" · ");
  return (
    <div class="fx-jump" role="dialog" aria-label="Search the folder">
      <input
        ref={input}
        class="mono"
        placeholder="Search every file"
        value={query}
        onInput={(e) => setQuery((e.target as HTMLInputElement).value)}
        onKeyDown={key}
        role="combobox"
        aria-expanded="true"
        aria-controls="fx-grep"
      />
      <ul id="fx-grep" role="listbox">
        {hits.map((h, n) => (
          <li
            role="option"
            aria-selected={n === i}
            class={n === i ? "on" : ""}
            onMouseDown={(e) => {
              e.preventDefault();
              onOpen(h);
            }}
          >
            <span class="mono fx-hit">
              {h.path}:{h.line}
            </span>{" "}
            <span class="mono t3">{h.text.trim()}</span>
          </li>
        ))}
        {res && !hits.length && <li class="t3">No matching lines.</li>}
        {foot && <li class="t3">{foot}</li>}
      </ul>
    </div>
  );
}

export default function Explorer({
  id,
  dir,
  path,
  line,
  onClose,
}: {
  id: string;
  dir?: string;
  path?: string;
  line?: number;
  onClose: () => void;
}) {
  const [kids, setKids] = useState<Record<string, Entry[]>>({});
  const [open, setOpen] = useState<Set<string>>(new Set());
  const [marks, setMarks] = useState<Record<string, string>>({});
  const [tabs, setTabs] = useState<Tab[]>([]);
  const [cur, setCur] = useState(0);
  const [jump, setJump] = useState(false);
  const [grep, setGrep] = useState(false);
  const pane = useRef<HTMLElement>(null);
  const back = () => (setJump(false), setGrep(false), setTimeout(() => pane.current?.focus()));
  const [, setTick] = useState(0);
  const bump = () => setTick((n) => n + 1);
  const load = (p: string) =>
    listDir(id, p).then(
      (e) => setKids((k) => ({ ...k, [p]: e })),
      () => setKids((k) => ({ ...k, [p]: [] })),
    );
  useEffect(() => {
    load("");
    loadMarks(id).then(setMarks, () => {});
    if (path) openFile(path, false, line);
  }, [id]);
  useEffect(() => {
    const k = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "p") {
        e.preventDefault();
        setGrep(false);
        setJump(true);
      }
      if ((e.ctrlKey || e.metaKey) && e.shiftKey && e.key.toLowerCase() === "f") {
        e.preventDefault();
        setJump(false);
        setGrep(true);
      }
    };
    addEventListener("keydown", k, true);
    return () => removeEventListener("keydown", k, true);
  }, []);
  const openFile = (p: string, withDiff = false, ln?: number) => {
    setJump(false);
    setGrep(false);
    const at = tabs.findIndex((t) => t.path === p);
    if (at >= 0) {
      if (ln) {
        tabs[at].mark = ln - 1;
        tabs[at].showDiff = false;
        tabs[at].rendered = false;
        tabs[at] = { ...tabs[at], goto: ln };
        setTabs([...tabs]);
      }
      setCur(at);
      return;
    }
    const c = ln ? Math.floor((ln - 1) / CHUNK) : 0;
    const t: Tab = {
      path: p,
      goto: ln,
      mark: ln ? ln - 1 : undefined,
      chunks: {},
      asked: new Set([c]),
      showDiff: withDiff,
      rendered: isMd(p) && !ln,
    };
    if (c)
      readChunk(id, p, c).then(
        (w) => {
          t.chunks[c] = w;
          bump();
        },
        () => t.asked.delete(c),
      );
    readChunk(id, p, 0).then(
      (w) => {
        t.chunks[0] = w;
        t.total = w.notice ? 0 : w.total;
        t.notice = w.notice;
        bump();
      },
      (e) => {
        t.notice = "Can't read this file: " + String((e as Error).message ?? e);
        t.total = 0;
        bump();
      },
    );
    if (withDiff) toggleDiff(t, true);
    setTabs([...tabs, t]);
    setCur(tabs.length);
  };
  const toggleDiff = (t: Tab, on = !t.showDiff) => {
    t.showDiff = on;
    if (on && !t.diff)
      diff(id, t.path).then(
        (d) => {
          t.diff = d.trim() ? d.replace(/\n$/, "").split("\n") : [];
          bump();
        },
        () => {
          t.diff = [];
          bump();
        },
      );
    bump();
  };
  const pick = (p: string, isDir: boolean) => {
    if (!isDir) return openFile(p);
    const n = new Set(open);
    if (n.has(p)) n.delete(p);
    else {
      n.add(p);
      if (!kids[p]) load(p);
    }
    setOpen(n);
  };
  const close = (i: number) => {
    const n = tabs.filter((_, j) => j !== i);
    setTabs(n);
    setCur(Math.min(cur, Math.max(n.length - 1, 0)));
  };
  const t = tabs[cur];
  return (
    <Dialog
      open
      onClose={jump || grep ? back : onClose}
      title={
        <span>
          Files{" "}
          <span class="t3 mono fx-dir" title={dir}>
            {dir?.split("/").slice(-2).join("/")}
          </span>
        </span>
      }
      className="fx-dialog"
      keys={[
        { key: keys("ctrl+P"), label: "go to file" },
        { key: keys("ctrl+shift+F"), label: "search" },
        { key: "esc", label: "close" },
      ]}
    >
      <div class="fx">
        <Tree kids={kids} open={open} sel={t?.path ?? ""} marks={marks} onPick={pick} />
        <section class="fx-pane" aria-label="File" ref={pane} tabIndex={-1}>
          {tabs.length > 0 && (
            <div class="fx-tabs" role="tablist">
              {tabs.map((x, i) => (
                <span class={"fx-tab" + (i === cur ? " on" : "")}>
                  <button type="button" role="tab" aria-selected={i === cur} onClick={() => setCur(i)} title={x.path}>
                    {base(x.path)}
                    {marks[x.path] && <span class={"fx-mark m-" + marks[x.path]}>{marks[x.path]}</span>}
                  </button>
                  <button type="button" class="fx-x" aria-label={"Close " + base(x.path)} onClick={() => close(i)}>
                    ×
                  </button>
                </span>
              ))}
            </div>
          )}
          {t && (
            <div class="fx-bar">
              <span class="mono t3 fx-path">
                {t.path}
                {t.total ? " · " + t.total.toLocaleString() + " lines" : ""}
              </span>
              <span class="fx-acts">
                {t.showDiff && (
                  <button
                    type="button"
                    class="fx-btn"
                    aria-pressed={!!t.split}
                    onClick={() => {
                      t.split = !t.split;
                      bump();
                    }}
                  >
                    {t.split ? "Unified" : "Split"}
                  </button>
                )}
                {isMd(t.path) && !t.showDiff && (
                  <button
                    type="button"
                    class="fx-btn"
                    aria-pressed={!t.rendered}
                    onClick={() => {
                      t.rendered = !t.rendered;
                      bump();
                    }}
                  >
                    {t.rendered ? "Source" : "Rendered"}
                  </button>
                )}
                <button type="button" class="fx-btn" aria-pressed={t.showDiff} onClick={() => toggleDiff(t)}>
                  {t.showDiff ? "File" : "Diff"}
                </button>
              </span>
            </div>
          )}
          {!t && (
            <p class="t3 fx-pad">
              Pick a file, press {keys("ctrl+P")} to go to one, or {keys("ctrl+shift+F")} to search every file.{" "}
              <button type="button" class="fx-btn" onClick={() => setGrep(true)}>
                Search
              </button>
            </p>
          )}
          {t && t.showDiff && (
            <div class="fx-scroll mono fx-diff">
              {!t.diff && <p class="t3 fx-pad">Reading the diff…</p>}
              {t.diff?.length === 0 && <p class="t3 fx-pad">No changes against HEAD.</p>}
              {t.diff && !t.split && t.diff.map((l) => <div class={"fx-dline " + diffClass(l)}>{l || " "}</div>)}
              {t.diff &&
                t.split &&
                split(t.diff).map(([a, b]) => (
                  <div class="fx-split">
                    <div class={"fx-dline " + (a.startsWith("+") ? "" : diffClass(a))}>{a || " "}</div>
                    <div class={"fx-dline " + (b.startsWith("-") ? "" : diffClass(b))}>{b || " "}</div>
                  </div>
                ))}
            </div>
          )}
          {t &&
            !t.showDiff &&
            (t.notice ? (
              <p class="fx-notice fx-pad">{t.notice}</p>
            ) : t.total === undefined ? (
              <p class="t3 fx-pad">Reading…</p>
            ) : t.rendered && t.chunks[0] ? (
              <div class="fx-scroll fx-pad fx-md">
                <Md text={t.chunks[0].lines.join("\n")} />
                {t.total > t.chunks[0].lines.length && (
                  <p class="t3">
                    The first {t.chunks[0].lines.length} lines are rendered; Source shows the whole file.
                  </p>
                )}
              </div>
            ) : (
              <Lines key={t.path} id={id} tab={t} bump={bump} />
            ))}
          {jump && <Jump id={id} onOpen={(p) => openFile(p)} onClose={back} />}
          {grep && <Grep id={id} onOpen={(h) => openFile(h.path, false, h.line)} onClose={back} />}
        </section>
      </div>
    </Dialog>
  );
}
