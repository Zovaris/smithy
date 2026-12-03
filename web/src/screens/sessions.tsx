import { Button } from "@zovaris/sephiro/button";
import { Input } from "@zovaris/sephiro/input";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import { Select } from "@zovaris/sephiro/select";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/input.css";
import "@zovaris/sephiro/css/section-header.css";
import "@zovaris/sephiro/css/select.css";
import { useMemo, useState } from "preact/hooks";
import "./sessions.css";
import { useLive } from "../lib/live";
import { go, href } from "../lib/router";
import { facets, pageOf, query, type Filter } from "../lib/sesslist";
import { agentName, ago, place, sessions, STATUS_WORD } from "../lib/store";
import { St } from "../components/ui";
import { Work } from "../components/work";

const STATUSES = [{ value: "", label: "Any status" }, ...Object.entries(STATUS_WORD).map(([value, label]) => ({ value, label })), { value: "archived", label: "archived" }];

// Sessions lists every session (the sidebar keeps the recent ones): filtered by status, agent,
// project and text, newest first, 50 to a page. A session opens at #/s/<id>; this is #/sessions.
export default function Sessions() {
  const l = useLive();
  const all = sessions(l.store);
  const [f, setF] = useState<Filter>({ q: "", status: "", agent: "", project: "" });
  const [page, setPage] = useState(0);
  const set = (p: Partial<Filter>) => (setF({ ...f, ...p }), setPage(0));
  const found = useMemo(() => query(all, f), [all, f]);
  const fc = useMemo(() => facets(all), [all]);
  const p = pageOf(found, page);
  const working = all.filter((s) => s.status === "working" || s.status === "needs_you").length;
  return (
    <section class="page sess-page" aria-label="Sessions">
      <header class="sched-top">
        <div>
          <h2>Sessions</h2>
          <p>{all.length} sessions · {working} running</p>
        </div>
        <Button variant="primary" onClick={() => go({ name: "new" })}>New session</Button>
      </header>
      <div class="sess-filters" role="search">
        <Input type="search" aria-label="Search sessions" placeholder="Search title, project or agent" value={f.q} onInput={(e) => set({ q: e.currentTarget.value })} spellcheck={false} />
        <Select ariaLabel="Status" value={f.status} onValueChange={(status) => set({ status })} options={STATUSES} />
        <Select ariaLabel="Agent" value={f.agent} onValueChange={(agent) => set({ agent })} options={[{ value: "", label: "Any agent" }, ...fc.agents.map((a) => ({ value: a, label: agentName(a) }))]} />
        <Select ariaLabel="Project" value={f.project} onValueChange={(project) => set({ project })} options={[{ value: "", label: "Any project" }, ...fc.projects.map((x) => ({ value: x, label: x }))]} />
      </div>
      <div class="card">
        {!p.rows.length && <p class="hint">{all.length ? "No session matches these filters." : <>No sessions yet. <a href="#/new">Start one</a>.</>}</p>}
        {p.rows.map((s) => (
          <a class="row1 sess-row" href={href({ name: "session", id: s.id })}>
            <St s={s.status} />
            <span class="title">{s.title}</span>
            <span class="sp" />
            <span class="t3 small hide-xs">{place(s)} · {agentName(s.agent)}{s.model ? " · " + s.model : ""}</span>
            <span class="mono t3 small">{ago(s.active || s.updated)}</span>
          </a>
        ))}
      </div>
      {p.pages > 1 && (
        <nav class="pager" aria-label="Pages of sessions">
          <span class="t3 small">{p.from}–{p.to} of {p.total}</span>
          <span class="sp" />
          <Button size="sm" disabled={p.page === 0} onClick={() => setPage(p.page - 1)}>Previous</Button>
          <span class="mono t3 small" aria-live="polite">{p.page + 1} / {p.pages}</span>
          <Button size="sm" disabled={p.page >= p.pages - 1} onClick={() => setPage(p.page + 1)}>Next</Button>
        </nav>
      )}
      <Work />
      {!!l.auto.sessions.length && (
        <div>
          <SectionHeader as="h3" title="Background runs" />
          <div class="card">
            {l.auto.sessions.map((s) => (
              <div class="row1"><span class="mono">{s.id}</span><span class="t3">{s.kind}</span><span class="sp" /><span class="mono t3 small">{s.at}</span></div>
            ))}
          </div>
        </div>
      )}
    </section>
  );
}
