import { PageHead } from "../components/pagehead";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import "@zovaris/sephiro/css/section-header.css";
import { useLive } from "../lib/live";
import { href } from "../lib/router";
import { open } from "../lib/store";
import Decision from "../components/decision";
import { Rows } from "../components/skeleton";
import { Scope, useScope } from "../components/scope";
import { current, decisionHere } from "../lib/scope";

// Decisions lists every question waiting on you across sessions, then the ones answered lately.
export default function Decisions() {
  const l = useLive();
  const [all, setAll] = useScope();
  const cur = current();
  const every = open(l.store);
  const waiting = all || !cur ? every : every.filter((d) => decisionHere(cur, l.store.sessions, d.session));
  const done = l.store.decisions.filter((d) => d.answer != null).slice(-10).reverse();
  return (
    <section class="page" aria-label="Decisions">
      <PageHead title="Decisions" sub={<>{waiting.length ? `${waiting.length} waiting on you. Any client can answer; the first answer counts.` : "Nothing waits on you here."}{every.length > waiting.length ? ` ${every.length - waiting.length} more in other projects.` : ""}</>}>
        <Scope all={all} onChange={setAll} />
      </PageHead>
      {!l.synced && !waiting.length && <Rows n={4} label="Reading the decisions" />}
      {waiting.map((d) => (
        <div>
          {l.store.sessions[d.session] && <SectionHeader as="h3" title={<a href={href({ name: "session", id: d.session })}>{l.store.sessions[d.session].title}</a>} />}
          <Decision d={d} />
        </div>
      ))}
      {!!done.length && (
        <div>
          <SectionHeader as="h3" title="Answered" />
          <div style="display:flex;flex-direction:column;gap:8px">{done.map((d) => <Decision d={d} />)}</div>
        </div>
      )}
    </section>
  );
}
