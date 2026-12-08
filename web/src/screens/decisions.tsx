import { PageHead } from "../components/pagehead";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import "@zovaris/sephiro/css/section-header.css";
import { useLive } from "../lib/live";
import { href } from "../lib/router";
import { open } from "../lib/store";
import Decision from "../components/decision";
import { Loading } from "../components/loading";
import { Scope, useScope } from "../components/scope";
import { label, split } from "../components/ui";
import "./decisions.css";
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
    <section class="page dec-page" aria-label="Decisions">
      <PageHead title="Decisions" sub={<>{waiting.length ? `${waiting.length} waiting on you. Any client can answer; the first answer counts.` : "Nothing waits on you here."}{every.length > waiting.length ? ` ${every.length - waiting.length} more in other projects.` : ""}</>}>
        <Scope all={all} onChange={setAll} />
      </PageHead>
      {!l.synced && !waiting.length && <Loading page={false} label="Reading the decisions" />}
      {waiting.map((d) => (
        <div>
          {l.store.sessions[d.session] && <SectionHeader as="h3" title={<a href={href({ name: "session", id: d.session })}>{l.store.sessions[d.session].title}</a>} />}
          <Decision d={d} />
        </div>
      ))}
      {!!done.length && (
        <div>
          <SectionHeader as="h3" title="Answered" />
          <ul class="dec-done">
            {done.map((d) => (
              <li>
                <span class="q">{split(d.question).title}</span>
                <span class="a">{label(d.answer!)}</span>
                <span class="m">{[l.store.sessions[d.session]?.title, d.by && "by " + d.by].filter(Boolean).join(" · ")}</span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}
