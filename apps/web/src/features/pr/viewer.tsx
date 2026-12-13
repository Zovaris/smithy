import { Dialog } from "@zovaris/sephiro/dialog";
import "@zovaris/sephiro/css/dialog.css";
import { useEffect, useMemo, useRef, useState } from "preact/hooks";
import type { CommitDetail, PRFileDiff, PRList, PRThread, PRView } from "../../lib/api.gen";
import { loadCommit } from "../../lib/commits";
import { diffClass } from "../../lib/files";
import { openFiles, openTool, type PRAt, type Tool } from "../../lib/jump";
import { useLive } from "../../lib/live";
import { fileAt, loadPage, loadPR, loadPRs, needsPick, next, PAGE, pages, rows, text, type Row } from "../../lib/pr";
import { at, useRows } from "../../lib/virtual";
import "../files/explorer.css";
import "./pr.css";
import { openExternal, safeHref } from "../../lib/href";

const open_ = openExternal;

// PRViewer is /pr: the open session's branch against its base, read-only, the way the TUI's /pr
// shows it. Every file's diff sits in one scroll (a page of files loads as it comes into view)
// with review threads under their line, resolved ones folded; the left list goes to a file,
// filters the diff to one commit, and opens a check's log. A line opens its file in /files.
// Keys: j/k move, { } file, [ ] hunk, / search and n/N, s split, o open in Files.
// With sha (opened from /commits) it shows that one commit: its message on top, its files, and
// p goes to its PR; esc goes back to the log.

// RESTORE_MS is how long a return from /files holds the scroll it left.
const RESTORE_MS = 3000;

const plural = (n: number, w: string) => n + " " + w + (n === 1 ? "" : "s");

function Thread({ t }: { t: PRThread }) {
  const state = t.resolved ? "resolved" : t.outdated ? "outdated" : "open";
  return (
    <details class={"pr-thread " + state} open={!t.resolved}>
      <summary>
        {state} thread · {t.side === "LEFT" ? "old " : ""}line {t.line}
        {t.comments[0] ? " · " + t.comments[0].author : ""} · {plural(t.comments.length, "comment")}
      </summary>
      {t.comments.map((c) => (
        <div class="pr-comment">
          <b>{c.author}</b> <span class="t3">{c.at?.slice(0, 10)}</span>
          <p>{c.body}</p>
        </div>
      ))}
    </details>
  );
}

// at, when coming back from /files, is the cursor, scroll, commit and layout to restore.
export default function PRViewer({
  id,
  dir,
  at: back,
  sha,
  back: from,
  onClose,
}: {
  id: string;
  dir?: string;
  at?: PRAt;
  sha?: string;
  back?: Tool;
  onClose: () => void;
}) {
  const [v, setV] = useState<PRView | null>(null);
  const [err, setErr] = useState("");
  const [commit, setCommit] = useState(back?.commit ?? sha ?? "");
  const [d, setD] = useState<CommitDetail | null>(null);
  const [splitOn, setSplit] = useState(back?.split ?? false);
  const [cur, setCur] = useState(back?.cur ?? 0);
  const [query, setQuery] = useState("");
  const [note, setNote] = useState("");
  const [tick, setTick] = useState(0);
  const [number, setNumber] = useState(0);
  const [pick, setPick] = useState<PRList | "loading" | null>(null);
  const picked = useRef(false);
  const diffs = useRef<Record<number, PRFileDiff>>({}),
    asked = useRef(new Set<number>()),
    key = useRef("");
  const scroller = useRef<HTMLDivElement>(null),
    list = useRef<HTMLDivElement>(null),
    find = useRef<HTMLInputElement>(null);
  const checked = (useLive().store.changes?.[id] as { checked?: string } | undefined)?.checked;

  const one = (x: CommitDetail): PRView => (
    setD(x),
    {
      branch: "",
      head: x.sha,
      base: "",
      base_sha: x.sha,
      ahead: 0,
      behind: 0,
      commits: [],
      files: x.files,
      checked: "",
    }
  );
  const load = (refresh = false) =>
    (sha ? loadCommit(id, sha).then(one) : loadPR(id, commit, refresh, number)).then(
      (nv) => {
        const k = nv.base_sha + nv.head + commit + nv.files.length;
        if (k !== key.current) {
          key.current = k;
          diffs.current = {};
          asked.current = new Set();
        }
        setErr("");
        setV(nv);
        setTick((n) => n + 1);
        if (!sha && !picked.current && needsPick(nv, number)) openPick();
      },
      (e) => setErr(String((e as Error).message ?? e)),
    );
  useEffect(() => {
    load();
  }, [id, commit, checked, number]);
  // openPick shows the repo's PRs over the diff; choosing one reviews it (fetched read-only).
  function openPick() {
    picked.current = true;
    setPick("loading");
    loadPRs(id).then(setPick, (e) =>
      setPick({ prs: [], github: "Can't list PRs: " + String((e as Error).message ?? e) }),
    );
  }
  const choose = (n: number) => {
    setPick(null);
    setCommit("");
    setCur(0);
    setV(null);
    setNumber(n);
  };

  const rs = useMemo(() => (v ? rows(v, diffs.current, splitOn) : []), [v, splitOn, tick]);
  const virt = useRows({
    count: rs.length,
    scroller,
    list,
    estimate: (i) => (rs[i]?.k === "thread" ? 64 : rs[i]?.k === "file" ? 32 : 20),
    overscan: 40,
  });
  const first = virt.on ? (virt.items[0]?.index ?? 0) : 0,
    last = virt.on ? (virt.items[virt.items.length - 1]?.index ?? 0) + 1 : rs.length;
  // fetch reads one page of diffs unless it is asked already; a reply for an older view is dropped.
  const fetch = (p: number): Promise<void> => {
    if (!v || asked.current.has(p)) return Promise.resolve();
    const k = key.current;
    asked.current.add(p);
    return loadPage(id, v, commit, p).then(
      (pg) => {
        if (k !== key.current) return;
        pg.files.forEach((f, i) => (diffs.current[pg.offset + i] = f));
        setTick((n) => n + 1);
      },
      (e) => {
        asked.current.delete(p);
        setNote("Can't read the diff: " + String((e as Error).message ?? e));
      },
    );
  };
  useEffect(() => {
    for (const p of pages(rs, first - 40, last + 40, asked.current)) void fetch(p);
  }, [rs, first, last]);

  // go moves the cursor to row i (of n rows) and scrolls it into view once that row is drawn.
  const pend = useRef(-1);
  const go = (i: number, n = rs.length) => {
    const j = Math.max(0, Math.min(i, n - 1));
    pend.current = j;
    setCur(j);
  };
  useEffect(() => {
    const j = pend.current;
    if (j < 0 || j >= rs.length) return;
    pend.current = -1;
    if (virt.on) virt.v.scrollToIndex(j, { align: "center" });
    else list.current?.querySelector(`[data-index="${j}"]`)?.scrollIntoView({ block: "nearest" });
  }, [rs, cur]);
  // The scroll a return from /files left is held while the diff pages it shows load and the rows
  // take their measured heights (they move it), until the user scrolls, clicks or types, or
  // RESTORE_MS pass. A virtual list scrolls through its virtualizer, which would put back its own
  // offset otherwise.
  const ready = rs.length > 0;
  const vNow = useRef(virt);
  vNow.current = virt;
  useEffect(() => {
    if (!back || !ready) return;
    let f = 0,
      stop = false;
    const quit = () => void (stop = true);
    const end = performance.now() + RESTORE_MS;
    const tick = () => {
      const s = scroller.current,
        vr = vNow.current;
      if (stop || !s || performance.now() > end) return;
      if (Math.abs(s.scrollTop - back.top) > 1) {
        if (vr.on) vr.v.scrollToOffset(back.top);
        else s.scrollTop = back.top;
      }
      f = requestAnimationFrame(tick);
    };
    const evs = ["wheel", "pointerdown", "keydown", "touchstart"] as const;
    evs.forEach((e) => addEventListener(e, quit, { capture: true, passive: true }));
    tick();
    return () => {
      cancelAnimationFrame(f);
      evs.forEach((e) => removeEventListener(e, quit, { capture: true }));
    };
  }, [ready]);
  const toFile = (f: number) => go(rs.findIndex((r) => r.k === "file" && r.f === f));
  // search finds the next row holding the query; files not read yet are read first, so it
  // covers the whole PR.
  const search = async (step: 1 | -1, here = false) => {
    const q = query.toLowerCase();
    if (!q || !v) return;
    if (v.files.some((_, f) => !diffs.current[f])) {
      setNote("Reading every file to search…");
      await Promise.all(Array.from({ length: Math.ceil(v.files.length / PAGE) }, (_, p) => fetch(p)));
    }
    const all = rows(v, diffs.current, splitOn),
      from = here ? cur - step : cur;
    const j = next(all, from, step, (r) => text(r, v).toLowerCase().includes(q));
    if (j === from) setNote("No more matches for " + query + ".");
    else {
      setNote("");
      go(j, all.length);
    }
  };
  const open = (r: Row | undefined, i: number) => {
    const f = fileAt(rs, i),
      file = v?.files[f];
    if (!file) return;
    if (file.status === "D") return setNote("This file is deleted on the branch.");
    const line = r && (r.k === "line" || r.k === "pair") ? r.new || r.old : r?.k === "thread" ? r.t.line : 1;
    openFiles(id, file.path, line, {
      kind: "pr",
      id,
      sha,
      back: from,
      at: { cur: i, top: scroller.current?.scrollTop ?? 0, commit, split: splitOn },
    });
  };

  // toPR goes from the commit to its PR: /pr when it is the session's, else GitHub.
  const toPR = () => {
    if (d?.session_pr) openTool({ kind: "pr", id, back: { kind: "pr", id, sha, back: from } });
    else if (d?.pr_url) open_(d.pr_url);
    else
      setNote(
        d?.pr
          ? "Names PR #" + d.pr + ", but the repo is unknown without the session's own PR."
          : "No PR found for this commit.",
      );
  };
  useEffect(() => {
    const k = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement;
      if (t?.closest?.("input, textarea") || e.ctrlKey || e.metaKey || e.altKey) return;
      const act: Record<string, () => void> = {
        j: () => go(cur + 1),
        k: () => go(cur - 1),
        g: () => go(0),
        G: () => go(rs.length - 1),
        "}": () => go(next(rs, cur, 1, (r) => r.k === "file")),
        "{": () => go(next(rs, cur, -1, (r) => r.k === "file")),
        "]": () => go(next(rs, cur, 1, (r) => r.k === "hunk")),
        "[": () => go(next(rs, cur, -1, (r) => r.k === "hunk")),
        s: () => setSplit((x) => !x),
        "/": () => find.current?.focus(),
        n: () => void search(1),
        N: () => void search(-1),
        o: () => open(rs[cur], cur),
        ...(sha ? { p: toPR } : {}),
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

  const pr = v?.pr;
  const openThreads = pr?.threads.filter((t) => !t.resolved).length ?? 0;
  const cf = fileAt(rs, cur);
  const num = (n: number, r: Row, i: number) => (
    <a
      class="pr-ln"
      href="#"
      onClick={(e) => {
        e.preventDefault();
        setCur(i);
        open(r, i);
      }}
      title="Open in Files"
    >
      {n || ""}
    </a>
  );
  const row = (i: number) => {
    const r = rs[i],
      on = i === cur ? " on" : "";
    switch (r.k) {
      case "file": {
        const f = v!.files[r.f];
        return (
          <div class={"pr-file" + on} onClick={() => setCur(i)}>
            <span class={"fx-mark m-" + f.status}>{f.status}</span>
            <span class="pr-path mono">
              {f.path}
              {f.old ? " ← " + f.old : ""}
            </span>
            <span class="pr-stat mono">
              <span class="m-A">+{f.added}</span> <span class="m-D">−{f.removed}</span>
            </span>
          </div>
        );
      }
      case "line":
        return (
          <div class={"pr-row mono" + on} onClick={() => setCur(i)}>
            {num(r.old, r, i)}
            {num(r.new, r, i)}
            <div class={"fx-dline " + diffClass(r.text)}>{r.text || " "}</div>
          </div>
        );
      case "pair":
        return (
          <div class={"pr-row pr-pair mono" + on} onClick={() => setCur(i)}>
            {num(r.old, r, i)}
            <div class={"fx-dline " + (r.a.startsWith("+") ? "" : diffClass(r.a))}>{r.a || " "}</div>
            {num(r.new, r, i)}
            <div class={"fx-dline " + (r.b.startsWith("-") ? "" : diffClass(r.b))}>{r.b || " "}</div>
          </div>
        );
      case "thread":
        return (
          <div class={"pr-trow" + on} onClick={() => setCur(i)}>
            <Thread t={r.t} />
          </div>
        );
      case "note":
        return <p class={"t3 fx-pad" + on}>{r.text}</p>;
      default:
        return (
          <div class={"fx-dline mono pr-indent " + (r.k === "hunk" ? "hunk" : "meta") + on} onClick={() => setCur(i)}>
            {r.text}
          </div>
        );
    }
  };

  const title = d ? (
    <span>
      Commit <span class="mono">{d.short}</span>
    </span>
  ) : (
    <span>
      PR <span class="mono">{v?.branch || "…"}</span>
      {v?.base && (
        <span class="t3 fx-dir mono" title={dir}>
          → {v.base} ↑{v.ahead} ↓{v.behind}
        </span>
      )}
    </span>
  );
  return (
    <Dialog
      open
      onClose={onClose}
      title={title}
      className="fx-dialog pr-dialog"
      keys={[
        { key: "j k", label: "move" },
        { key: "{ }", label: "file" },
        { key: "[ ]", label: "hunk" },
        { key: "/ n", label: "search" },
        { key: "s", label: "split" },
        { key: "o", label: "open in Files" },
        ...(sha ? [{ key: "p", label: "PR" }] : []),
        { key: "esc", label: sha ? "back" : "close" },
      ]}
    >
      <div class="pr-bar">
        <span class="pr-status">
          {err && <span class="m-D">Can't read the branch: {err}</span>}
          {v?.notice && <span class="fx-notice">{v.notice}</span>}
          {d && (
            <>
              <b>{d.author}</b> <span class="t3 mono">{d.date.replace("T", " ").slice(0, 16)}</span>
              {d.refs.map((x) => (
                <span class="mono cm-ref">{x}</span>
              ))}
              <button type="button" class="fx-btn" onClick={toPR}>
                {d.pr ? "PR #" + d.pr : "Find PR"}
              </button>
            </>
          )}
          {pr && (
            <>
              <a href={safeHref(pr.url)} target="_blank" rel="noopener noreferrer">
                #{pr.number} {pr.title}
              </a>{" "}
              <span class={"pr-state s-" + (pr.draft ? "draft" : pr.state.toLowerCase())}>
                {pr.draft ? "draft" : pr.state.toLowerCase()}
              </span>
            </>
          )}
          {pr && pr.threads.length > 0 && (
            <span class={openThreads ? "m-M" : "t3"}>{plural(openThreads, "open thread")}</span>
          )}
          {v && !d && !pr && !v.github && !v.notice && <span class="t3">No PR for this branch yet.</span>}
          {v?.github && <span class="fx-notice">{v.github}</span>}
          {note && <span class="fx-notice">{note}</span>}
        </span>
        <span class="fx-acts">
          <input
            ref={find}
            class="pr-find mono"
            placeholder="Search the diff"
            value={query}
            aria-label="Search the diff"
            onInput={(e) => setQuery((e.target as HTMLInputElement).value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                void search(e.shiftKey ? -1 : 1, true);
              } else if (e.key === "Escape") {
                e.stopPropagation();
                (e.target as HTMLInputElement).blur();
              }
            }}
          />
          <button type="button" class="fx-btn" aria-pressed={splitOn} onClick={() => setSplit(!splitOn)}>
            {splitOn ? "Unified" : "Split"}
          </button>
          {!sha && (
            <button
              type="button"
              class="fx-btn"
              aria-pressed={pick !== null}
              onClick={() => (pick ? setPick(null) : openPick())}
            >
              PRs
            </button>
          )}
          {!sha && (
            <button type="button" class="fx-btn" onClick={() => load(true)}>
              Refresh
            </button>
          )}
        </span>
      </div>
      {pick !== null && (
        <section class="pr-pick" aria-label="Pick a PR">
          <p class="pr-head">Pick a PR to review · open first, then recently merged</p>
          {pick === "loading" && <p class="t3 fx-pad">Reading the repo's PRs…</p>}
          {pick !== "loading" && pick.prs.length === 0 && (
            <p class="t3 fx-pad">{pick.github || "No open or recently merged PRs."}</p>
          )}
          {pick !== "loading" &&
            pick.prs.map((p) => (
              <button
                type="button"
                class={"fx-row pr-pick-row" + (p.number === number ? " on" : "")}
                onClick={() => choose(p.number)}
                title={p.head + " → " + p.base}
              >
                <span class="mono">#{p.number}</span>
                <span class="fx-name">{p.title}</span>
                <span class="t3 mono">
                  {p.head} → {p.base}
                </span>
                <span class={"pr-state s-" + (p.draft ? "draft" : p.state.toLowerCase())}>
                  {p.draft ? "draft" : p.state.toLowerCase()}
                </span>
                <span class="t3">{p.author}</span>
              </button>
            ))}
        </section>
      )}
      <div class="fx pr" hidden={pick !== null}>
        <nav class="fx-tree" aria-label="Files, commits and checks">
          <p class="pr-head">Files {v?.files.length ?? ""}</p>
          {v?.files.map((f, i) => (
            <button type="button" class={"fx-row" + (i === cf ? " on" : "")} onClick={() => toFile(i)} title={f.path}>
              <span class={"fx-mark m-" + f.status}>{f.status}</span>
              <span class="fx-name">{f.path}</span>
            </button>
          ))}
          {pr && pr.checks.length > 0 && <p class="pr-head">Checks {pr.checks.length}</p>}
          {pr?.checks.map((c) => (
            <a
              class={"fx-row pr-check c-" + c.state}
              href={safeHref(c.url) || undefined}
              target="_blank"
              rel="noopener noreferrer"
              title={c.state}
            >
              <span class="pr-glyph" aria-label={c.state}>
                {{ pass: "✓", fail: "✗", skip: "–" }[c.state] ?? "…"}
              </span>
              <span class="fx-name">{c.name}</span>
            </a>
          ))}
          {!sha && <p class="pr-head">Commits {v?.commits.length ?? ""}</p>}
          {v &&
            !sha &&
            [{ sha: "", short: "", subject: "All commits" }, ...v.commits].map((c) => (
              <button
                type="button"
                class={"fx-row" + (c.sha === commit ? " on" : "")}
                aria-pressed={c.sha === commit}
                onClick={() => {
                  setCommit(c.sha);
                  setCur(0);
                }}
                title={c.subject}
              >
                <span class="fx-name">
                  <span class="mono t3">{c.short}</span> {c.subject}
                </span>
              </button>
            ))}
        </nav>
        <section class="fx-pane" aria-label="Diff">
          <div class="fx-scroll fx-diff" ref={scroller} tabIndex={0}>
            {!v && !err && <p class="t3 fx-pad">Reading…</p>}
            {d && (
              <pre class="cm-msg">
                <b>{d.subject}</b>
                {d.body && "\n\n" + d.body}
              </pre>
            )}
            {v && !rs.length && <p class="t3 fx-pad">Nothing changes against the base.</p>}
            <div ref={list} style={virt.on ? { height: virt.size + "px", position: "relative" } : undefined}>
              {virt.on
                ? virt.items.map((it) => (
                    <div
                      key={it.key}
                      data-index={it.index}
                      ref={virt.v.measureElement}
                      style={at(it, virt.v.options.scrollMargin)}
                    >
                      {row(it.index)}
                    </div>
                  ))
                : rs.map((_, i) => (
                    <div key={i} data-index={i}>
                      {row(i)}
                    </div>
                  ))}
            </div>
          </div>
        </section>
      </div>
    </Dialog>
  );
}
