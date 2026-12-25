import { useEffect, useMemo, useRef, useState } from "preact/hooks";
import type { CommitDetail, PRFileDiff, PRList, PRThread, PRView } from "../../lib/api.gen";
import { loadCommit } from "../../lib/commits";
import { diffClass } from "../../lib/files";
import { openFiles, openTool, type PRAt, type Tool } from "../../lib/jump";
import { useLive } from "../../lib/live";
import { fileAt, loadPage, loadPR, loadPRs, needsPick, next, PAGE, pages, rows, text, type Row } from "../../lib/pr";
import { at, useRows } from "../../lib/virtual";
import { openExternal, safeHref } from "../../lib/href";
import { Badge, Btn, Empty, I, type Icon, Seg } from "../../kit/kit";
import { ago } from "../../lib/store";
import { Layer } from "../review/layer";
import "../commits/log.css";
import "./pr.css";

const open_ = openExternal;

// The branch of the session against its base, read only: every file's diff in one scroll, a page of
// files at a time, the review threads under their line. The list at the left goes to a file or a
// thread, and narrows the diff to one commit. With sha it shows that one commit.

// RESTORE_MS is how long a return from /files holds the scroll it left.
const RESTORE_MS = 3000;

const plural = (n: number, w: string) => n + " " + w + (n === 1 ? "" : "s");

function Thread({ t }: { t: PRThread }) {
  const state = t.resolved ? "Resolved" : t.outdated ? "Outdated" : "Open";
  return (
    <details class={"pr-thread" + (t.resolved || t.outdated ? "" : " open")} open={!t.resolved}>
      <summary>
        <I n="chat" z={15} />
        {state}, {t.side === "LEFT" ? "old " : ""}line {t.line}
        <span class="t3">{plural(t.comments.length, "comment")}</span>
      </summary>
      {t.comments.map((c) => (
        <div class="pr-comment">
          <b>{c.author}</b> <span class="t3">{c.at && ago(c.at)}</span>
          <p>{c.body}</p>
        </div>
      ))}
    </details>
  );
}
const CHECK: Record<string, [Icon, string]> = { pass: ["check", "ly-ok"], fail: ["x", "ly-no"], skip: ["fwd", "t3"] };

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
  const [more, setMore] = useState(false);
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
      setPick({ prs: [], github: "Could not read the list: " + String((e as Error).message ?? e) }),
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
        setNote("Could not read the diff: " + String((e as Error).message ?? e));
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
      setNote("Reading every file to search");
      await Promise.all(Array.from({ length: Math.ceil(v.files.length / PAGE) }, (_, p) => fetch(p)));
    }
    const all = rows(v, diffs.current, splitOn),
      from = here ? cur - step : cur;
    const j = next(all, from, step, (r) => text(r, v).toLowerCase().includes(q));
    if (j === from) setNote("Nothing more for " + query);
    else {
      setNote("");
      go(j, all.length);
    }
  };
  const open = (r: Row | undefined, i: number) => {
    const f = fileAt(rs, i),
      file = v?.files[f];
    if (!file) return;
    if (file.status === "D") return setNote("This branch deletes that file");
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
        d?.pr ? "It names pull request " + d.pr + ", but not in which project" : "This commit has no pull request",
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
            <span class={"ly-mk m-" + f.status}>{f.status}</span>
            <span class="pr-path">
              {f.path}
              {f.old ? " ← " + f.old : ""}
            </span>
            <span class="pr-stat">
              <span class="ly-ok">+{f.added}</span> <span class="ly-no">−{f.removed}</span>
            </span>
          </div>
        );
      }
      case "line":
        return (
          <div class={"pr-row" + on} onClick={() => setCur(i)}>
            {num(r.old, r, i)}
            {num(r.new, r, i)}
            <div class={"ly-line " + diffClass(r.text)}>{r.text || " "}</div>
          </div>
        );
      case "pair":
        return (
          <div class={"pr-row pr-pair" + on} onClick={() => setCur(i)}>
            {num(r.old, r, i)}
            <div class={"ly-line " + (r.a.startsWith("+") ? "" : diffClass(r.a))}>{r.a || " "}</div>
            {num(r.new, r, i)}
            <div class={"ly-line " + (r.b.startsWith("-") ? "" : diffClass(r.b))}>{r.b || " "}</div>
          </div>
        );
      case "thread":
        return (
          <div class={"pr-trow" + on} onClick={() => setCur(i)}>
            <Thread t={r.t} />
          </div>
        );
      case "note":
        return <p class={"ly-pad" + on}>{r.text}</p>;
      default:
        return (
          <div class={"ly-line pr-indent " + (r.k === "hunk" ? "hunk" : "meta") + on} onClick={() => setCur(i)}>
            {r.text}
          </div>
        );
    }
  };

  // A thread of a file not read yet has no row: its file is the way to it.
  const toThread = (t: PRThread) => {
    const at = rs.findIndex((r) => r.k === "thread" && r.t === t);
    if (at >= 0) go(at);
    else toFile(v!.files.findIndex((f) => f.path === t.path));
  };
  const state = (p: { draft?: boolean; state: string }) => (
    <Badge k={p.draft ? "" : p.state === "OPEN" ? "ok" : p.state === "CLOSED" ? "fail" : "ember"}>
      {p.draft ? "draft" : p.state.toLowerCase()}
    </Badge>
  );
  return (
    <Layer
      id={id}
      kind="pr"
      close={onClose}
      t={d ? d.subject : pr ? `${pr.number} ${pr.title}` : v?.branch || "Changes"}
      sub={
        d
          ? `${d.short}, ${d.author}, ${ago(d.date)}`
          : v?.base && (
              <span title={dir}>
                {pr ? `${v.branch} into ${v.base}` : `into ${v.base}`}, {plural(v.ahead, "commit")}
                {v.behind ? `, ${v.behind} behind` : ""}
              </span>
            )
      }
      acts={
        <>
          <span class="pr-split">
            <Seg v={splitOn ? "Split" : "Unified"} of={["Unified", "Split"]} set={(x) => setSplit(x === "Split")} />
          </span>
          {!sha && <Btn s k="g" i="turn" label="Read it again" on={() => void load(true)} />}
          {d ? (
            <Btn s i="merge" on={toPR}>
              {d.pr ? `Pull request ${d.pr}` : "Its pull request"}
            </Btn>
          ) : (
            pr && (
              <Btn s i="out" on={() => open_(pr.url)}>
                GitHub
              </Btn>
            )
          )}
        </>
      }
      keys={[
        ["j k", "move"],
        ["{ }", "file"],
        ["[ ]", "part"],
        ["/ n", "search"],
        ["s", "split"],
        ["o", "open the file"],
        ...(sha ? [["p", "pull request"] as [string, string]] : []),
        ["esc", sha ? "back" : "close"],
      ]}
    >
      <div class="ly-bar">
        {pr && state(pr)}
        {pr && pr.threads.length > 0 && (
          <Badge k={openThreads ? "wait" : ""}>{plural(openThreads, "open thread")}</Badge>
        )}
        {d?.refs.map((x) => (
          <span class="ct-ref">{x}</span>
        ))}
        {err && <span class="ly-no">Could not read the branch: {err}</span>}
        {(v?.notice || v?.github) && <span class="t3">{v.notice || v.github}</span>}
        {v && !d && !pr && !v.github && !v.notice && <span class="t3">No pull request for this branch yet</span>}
        <span class="sp" />
        {note && (
          <span class="t3" role="status">
            {note}
          </span>
        )}
        <input
          ref={find}
          class="ly-find"
          placeholder="Find in the diff"
          value={query}
          aria-label="Find in the diff"
          onInput={(e) => setQuery((e.target as HTMLInputElement).value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              void search(e.shiftKey ? -1 : 1, true);
            } else if (e.key === "Escape") {
              e.preventDefault();
              (e.target as HTMLInputElement).blur();
            }
          }}
        />
        {!sha && (
          <Btn s i={pick === null ? "pr" : "back"} on={() => (pick ? setPick(null) : openPick())}>
            {pick === null ? "Others" : "Back"}
          </Btn>
        )}
      </div>
      {pick !== null && (
        <section class="ly-pane" aria-label="Choose a pull request">
          <div class="ly-scroll pr-pick">
            {pick === "loading" && <p class="ly-pad">Reading the project's pull requests</p>}
            {pick !== "loading" && pick.prs.length === 0 && (
              <Empty
                i="merge"
                t="No pull requests"
                d={pick.github || "The open ones and those merged lately show here."}
              />
            )}
            {pick !== "loading" &&
              pick.prs.map((p) => (
                <button
                  type="button"
                  class={"ly-row" + (p.number === number ? " on" : "")}
                  onClick={() => choose(p.number)}
                  title={`${p.head} into ${p.base}`}
                >
                  <I n="merge" z={15} />
                  <span class="t3">{p.number}</span>
                  <span class="cut">{p.title}</span>
                  <span class="t3 pr-who">{p.author}</span>
                  {state(p)}
                </button>
              ))}
          </div>
        </section>
      )}
      <div class="ly-in pr-in" hidden={pick !== null}>
        {/* On a phone the change comes first and what it is made of opens over it. */}
        {!!v?.files.length && (
          <button type="button" class="pr-more" aria-expanded={more} onClick={() => setMore(!more)}>
            <I n="list" z={16} />
            <span class="cut">
              {[
                plural(v.files.length, "file"),
                v.commits.length > 0 && plural(v.commits.length, "commit"),
                pr && pr.threads.length > 0 && plural(pr.threads.length, "thread"),
                pr && pr.checks.length > 0 && plural(pr.checks.length, "check"),
              ]
                .filter(Boolean)
                .join(", ")}
            </span>
            <I n="chev" z={14} />
          </button>
        )}
        <nav
          class={more ? "ly-nav pr-nav open" : "ly-nav pr-nav"}
          aria-label="Files, talk, checks and commits"
          onClick={(e) => (e.target as Element).closest("button") && setMore(false)}
        >
          {!!v?.files.length && <h3>Files</h3>}
          {v?.files.map((f, i) => (
            <button type="button" class={"ly-row" + (i === cf ? " on" : "")} onClick={() => toFile(i)} title={f.path}>
              <span class={"ly-mk m-" + f.status}>{f.status}</span>
              <span class="cut">{f.path}</span>
            </button>
          ))}
          {pr && pr.threads.length > 0 && <h3>Talk</h3>}
          {pr?.threads.map((t) => (
            <button type="button" class="ly-row" onClick={() => toThread(t)} title={t.path}>
              <I n={t.resolved ? "check" : "chat"} z={15} />
              <span class="cut">{t.comments[0]?.body ?? t.path}</span>
              <span class="t3">{t.comments[0]?.author}</span>
            </button>
          ))}
          {pr && (pr.checks.length > 0 || pr.unseen) && <h3>Checks</h3>}
          {pr?.checks.map((c) => {
            const [i, k] = CHECK[c.state] ?? ["clock", "t3"];
            return (
              <a class="ly-row" href={safeHref(c.url) || undefined} target="_blank" rel="noopener noreferrer">
                <span class={k} title={c.state}>
                  <I n={i} z={15} />
                </span>
                <span class="cut">{c.name}</span>
              </a>
            );
          })}
          {pr?.unseen && <p class="t3 ly-unseen">{pr.unseen[0].toUpperCase() + pr.unseen.slice(1)}.</p>}
          {!sha && !!v?.commits.length && <h3>Commits</h3>}
          {!sha &&
            !!v?.commits.length &&
            [{ sha: "", short: "", subject: "All of them" }, ...v.commits].map((c) => (
              <button
                type="button"
                class={"ly-row" + (c.sha === commit ? " on" : "")}
                aria-pressed={c.sha === commit}
                onClick={() => {
                  setCommit(c.sha);
                  setCur(0);
                }}
                title={c.subject}
              >
                <I n="commit" z={15} />
                <span class="cut">{c.subject}</span>
              </button>
            ))}
        </nav>
        <section class="ly-pane" aria-label="Diff">
          <div class="ly-scroll ly-code" ref={scroller} tabIndex={0}>
            {!v && !err && <p class="ly-pad">Reading</p>}
            {d?.body && <p class="ct-msg">{d.body}</p>}
            {v && !rs.length && (
              <Empty i="file" t="Nothing changed" d="What this branch changes against its base shows here." />
            )}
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
    </Layer>
  );
}
