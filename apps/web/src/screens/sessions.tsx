import { PageHead } from "../components/pagehead";
import { Loading } from "../components/loading";
import { Button } from "@zovaris/sephiro/button";
import { Input } from "@zovaris/sephiro/input";
import { Select } from "@zovaris/sephiro/select";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/input.css";
import "@zovaris/sephiro/css/select.css";
import { useEffect, useState } from "preact/hooks";
import "../components/ledger.css";
import "./sessions.css";
import type { SessionList } from "../lib/api.gen";
import { getJSON } from "../lib/client";
import { useLive } from "../lib/live";
import { loadProjects, type ProjectList } from "../lib/projects";
import { current, projectName, scopeAll, setScopeAll } from "../lib/scope";
import { go, href } from "../lib/router";
import { firstPage, nextPage, ageShort, PAGE_SIZE, runWord, pageURL, prevPage, type Filter } from "../lib/sesslist";
import { agentName, place, sessions, STATUS_CLASS, STATUS_WORD, type Sess } from "../lib/store";
import { Work } from "../components/work";

const STATUSES = [
  { value: "", label: "Any status" },
  ...Object.entries(STATUS_WORD).map(([value, label]) => ({ value, label })),
  { value: "archived", label: "archived" },
];

// Sessions lists every session (the sidebar keeps the recent ones), a page at a time from the
// daemon: filtered by status, agent, project and text, newest first. A session opens at #/s/<id>;
// this is #/sessions. The page reads again when a session starts or changes.
export default function Sessions() {
  const l = useLive();
  const live = sessions(l.store);
  // The project in use, unless nothing was ever started in it: an empty page would hide the others.
  const [f, setF] = useState<Filter>(() => ({
    q: "",
    status: "",
    agent: "",
    project: scopeAll() || !live.some((s) => s.dir === current()) ? "" : current(),
  }));
  const [pg, setPg] = useState(firstPage);
  const [gen, setGen] = useState(0);
  const [res, setRes] = useState<SessionList | null>(null);
  const [err, setErr] = useState("");
  const [pl, setPl] = useState<ProjectList | null>(null);
  useEffect(() => void loadProjects().then(setPl, () => {}), []);
  const cursor = pg.cursors[pg.at];
  const stamp =
    live
      .map((s) => s.updated)
      .sort()
      .pop() ?? "";
  useEffect(() => {
    let on = true;
    const t = setTimeout(
      () =>
        getJSON<SessionList>(pageURL(f, cursor)).then(
          (r) => on && (setRes(r), setErr("")),
          (e) => on && setErr(String((e as Error).message ?? e)),
        ),
      f.q ? 200 : 0,
    );
    return () => ((on = false), clearTimeout(t));
  }, [f, cursor, live.length, stamp, gen]);
  const set = (p: Partial<Filter>) => (setF({ ...f, ...p }), setPg(firstPage()));
  const rows = (res?.sessions ?? []) as Sess[];
  const total = res?.total ?? rows.length;
  const from = pg.at * PAGE_SIZE;
  const agents = [...new Set(live.map((s) => s.agent))].sort();
  const working = live.filter((s) => s.status === "working" || s.status === "needs_you").length;
  return (
    <section class="page narrow sess-page" aria-label="Sessions">
      <PageHead
        title="Sessions"
        sub={
          <>
            {live.length} sessions · {working} running
          </>
        }
        onReload={async () => setGen(gen + 1)}
      >
        <Button variant="primary" size="sm" onClick={() => go({ name: "new" })}>
          New session
        </Button>
      </PageHead>
      <div class="sess-filters" role="search">
        <Input
          type="search"
          aria-label="Search sessions"
          placeholder="Search title, project or agent"
          value={f.q}
          onInput={(e) => set({ q: e.currentTarget.value })}
          spellcheck={false}
        />
        <Select ariaLabel="Status" value={f.status} onValueChange={(status) => set({ status })} options={STATUSES} />
        <Select
          ariaLabel="Agent"
          value={f.agent}
          onValueChange={(agent) => set({ agent })}
          options={[{ value: "", label: "Any agent" }, ...agents.map((a) => ({ value: a, label: agentName(a) }))]}
        />
        <Select
          ariaLabel="Project"
          value={f.project}
          onValueChange={(project) => (setScopeAll(!project), set({ project }))}
          options={[
            { value: "", label: "All projects" },
            ...[...new Set([current(), ...(pl?.known ?? pl?.projects ?? []).map((x) => x.dir)])]
              .filter(Boolean)
              .map((d) => ({ value: d, label: projectName(d) })),
          ]}
        />
      </div>
      <div class="sess-list" aria-busy={!res}>
        {!res && !err && <Loading page={false} label="Reading the sessions" />}
        {err && <p class="hint">Could not read the sessions: {err}</p>}
        {res && !rows.length && (
          <p class="hint">
            {live.length ? (
              "No session matches these filters."
            ) : (
              <>
                No sessions yet. <a href="#/new">Start one</a>.
              </>
            )}
          </p>
        )}
        {rows.map((s) => (
          <a class={"sess-row " + (STATUS_CLASS[s.status] ?? "")} href={href({ name: "session", id: s.id })}>
            <span class={"mk " + (STATUS_CLASS[s.status] ?? "idle")} />
            <span class="title">{s.title}</span>
            <span class="meta">
              <span class="w">{STATUS_WORD[s.status] ?? s.status}</span> · {place(s)} · {s.bot || agentName(s.agent)}
              {s.model ? " · " + s.model : ""}
            </span>
            <span class="age">{ageShort(s.updated)}</span>
          </a>
        ))}
      </div>
      {(pg.at > 0 || !!res?.next_cursor) && (
        <nav class="pager" aria-label="Pages of sessions">
          <span class="t3 small">
            {from + 1}–{from + rows.length} of {total}
          </span>
          <span class="sp" />
          <Button size="sm" disabled={pg.at === 0} onClick={() => setPg(prevPage(pg))}>
            Previous
          </Button>
          <Button
            size="sm"
            disabled={!res?.next_cursor}
            onClick={() => res?.next_cursor && setPg(nextPage(pg, res.next_cursor))}
          >
            Next
          </Button>
        </nav>
      )}
      {res && !!l.auto.sessions.length && (
        <div>
          <h3 class="lg-h">
            Background runs <span class="n">{l.auto.sessions.length}</span>
          </h3>
          {l.auto.sessions.map((s) => (
            <a class="lg-r" href={href({ name: "session", id: s.id })}>
              <span class="t">{l.store.sessions[s.id]?.title || s.id}</span>
              <span class="c">{runWord(s.state)}</span>
              <span class="c lg-mono">{s.at}</span>
            </a>
          ))}
        </div>
      )}
      {res && <Work />}
    </section>
  );
}
