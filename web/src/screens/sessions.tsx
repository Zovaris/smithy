import { PageHead } from "../components/pagehead";
import { Rows } from "../components/skeleton";
import { Button } from "@zovaris/sephiro/button";
import { Input } from "@zovaris/sephiro/input";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import { Select } from "@zovaris/sephiro/select";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/input.css";
import "@zovaris/sephiro/css/section-header.css";
import "@zovaris/sephiro/css/select.css";
import { useEffect, useState } from "preact/hooks";
import "./sessions.css";
import type { SessionList } from "../lib/api.gen";
import { getJSON } from "../lib/client";
import { useLive } from "../lib/live";
import { loadProjects, type ProjectList } from "../lib/projects";
import { current, projectName, scopeAll, setScopeAll } from "../lib/scope";
import { go, href } from "../lib/router";
import { firstPage, nextPage, ageShort, PAGE_SIZE, runWord, pageURL, prevPage, type Filter } from "../lib/sesslist";
import { agentName, place, sessions, STATUS_WORD, type Sess } from "../lib/store";
import { St } from "../components/ui";
import { Work } from "../components/work";

const STATUSES = [{ value: "", label: "Any status" }, ...Object.entries(STATUS_WORD).map(([value, label]) => ({ value, label })), { value: "archived", label: "archived" }];

// Sessions lists every session (the sidebar keeps the recent ones), a page at a time from the
// daemon: filtered by status, agent, project and text, newest first. A session opens at #/s/<id>;
// this is #/sessions. The page reads again when a session starts or changes.
export default function Sessions() {
  const l = useLive();
  const live = sessions(l.store);
  const [f, setF] = useState<Filter>(() => ({ q: "", status: "", agent: "", project: scopeAll() ? "" : current() }));
  const [pg, setPg] = useState(firstPage);
  const [gen, setGen] = useState(0);
  const [res, setRes] = useState<SessionList | null>(null);
  const [err, setErr] = useState("");
  const [pl, setPl] = useState<ProjectList | null>(null);
  useEffect(() => void loadProjects().then(setPl, () => {}), []);
  const cursor = pg.cursors[pg.at];
  const stamp = live.map((s) => s.updated).sort().pop() ?? "";
  useEffect(() => {
    let on = true;
    const t = setTimeout(() => getJSON<SessionList>(pageURL(f, cursor)).then((r) => on && (setRes(r), setErr("")), (e) => on && setErr(String((e as Error).message ?? e))), f.q ? 200 : 0);
    return () => ((on = false), clearTimeout(t));
  }, [f, cursor, live.length, stamp, gen]);
  const set = (p: Partial<Filter>) => (setF({ ...f, ...p }), setPg(firstPage()));
  const rows = (res?.sessions ?? []) as Sess[];
  const total = res?.total ?? rows.length;
  const from = pg.at * PAGE_SIZE;
  const agents = [...new Set(live.map((s) => s.agent))].sort();
  const working = live.filter((s) => s.status === "working" || s.status === "needs_you").length;
  return (
    <section class="page sess-page" aria-label="Sessions">
      <PageHead title="Sessions" sub={<>{live.length} sessions · {working} running</>} onReload={async () => setGen(gen + 1)}>
        <Button variant="primary" size="sm" onClick={() => go({ name: "new" })}>New session</Button>
      </PageHead>
      <div class="sess-filters" role="search">
        <Input type="search" aria-label="Search sessions" placeholder="Search title, project or agent" value={f.q} onInput={(e) => set({ q: e.currentTarget.value })} spellcheck={false} />
        <Select ariaLabel="Status" value={f.status} onValueChange={(status) => set({ status })} options={STATUSES} />
        <Select ariaLabel="Agent" value={f.agent} onValueChange={(agent) => set({ agent })} options={[{ value: "", label: "Any agent" }, ...agents.map((a) => ({ value: a, label: agentName(a) }))]} />
        <Select ariaLabel="Project" value={f.project} onValueChange={(project) => (setScopeAll(!project), set({ project }))} options={[{ value: "", label: "All projects" }, ...[...new Set([current(), ...(pl?.known ?? pl?.projects ?? []).map((x) => x.dir)])].filter(Boolean).map((d) => ({ value: d, label: projectName(d) }))]} />
      </div>
      <div class="card sess-list" aria-busy={!res} style={res || err ? undefined : `min-height:${Math.min(live.length, PAGE_SIZE) * 37}px`}>
        {!res && !err && <Rows n={Math.min(live.length || 6, 12)} label="Reading the sessions" />}
        {err && <p class="hint">Could not read the sessions: {err}</p>}
        {res && !rows.length && <p class="hint">{live.length ? "No session matches these filters." : <>No sessions yet. <a href="#/new">Start one</a>.</>}</p>}
        {rows.map((s) => (
          <a class="row1 sess-row" href={href({ name: "session", id: s.id })}>
            <St s={s.status} />
            <span class="title">{s.title}</span>
            <span class="sp" />
            <span class="meta t3 small">{place(s)} · {agentName(s.agent)}{s.model ? " · " + s.model : ""}</span>
            <span class="age t3 small">{ageShort(s.updated)}</span>
          </a>
        ))}
      </div>
      {(pg.at > 0 || !!res?.next_cursor) && (
        <nav class="pager" aria-label="Pages of sessions">
          <span class="t3 small">{from + 1}–{from + rows.length} of {total}</span>
          <span class="sp" />
          <Button size="sm" disabled={pg.at === 0} onClick={() => setPg(prevPage(pg))}>Previous</Button>
          <Button size="sm" disabled={!res?.next_cursor} onClick={() => res?.next_cursor && setPg(nextPage(pg, res.next_cursor))}>Next</Button>
        </nav>
      )}
      {res && <Work />}
      {!!l.auto.sessions.length && (
        <div>
          <SectionHeader as="h3" title="Background runs" />
          <div class="card">
            {l.auto.sessions.map((s) => (
              <a class="row1" href={href({ name: "session", id: s.id })}><span class="title">{l.store.sessions[s.id]?.title || s.id}</span><span class="sp" /><span class="t3 small">{runWord(s.state)}</span><span class="age t3 small">{s.at}</span></a>
            ))}
          </div>
        </div>
      )}
    </section>
  );
}
