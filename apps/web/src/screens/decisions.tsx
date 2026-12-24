// Everything that waits on you, by project, answered in place; then the keys something asks for, and what
// was answered lately (#/decisions).
import { useState } from "preact/hooks";
import { Loading } from "../components/loading";
import { label, split } from "../components/ui";
import AskPanel from "../features/chat/ask";
import { DecisionRow, kindIcon, short } from "../kit/decision";
import { Box, Btn, Empty, Fold, I, Page, Row, Seg } from "../kit/kit";
import { option } from "../lib/askview";
import { APP } from "../lib/channels";
import { useLive } from "../lib/live";
import { byProject, current, decisionHere, scopeAll, setScopeAll } from "../lib/scope";
import { ageShort } from "../lib/sesslist";
import { ago, type Dec, open, type Sess } from "../lib/store";
import "./decisions.css";

const LATELY = 10;
const secret = (d: Dec) => d.id.startsWith("secret:");

export default function Decisions() {
  const { store, synced } = useLive();
  const [all, set] = useState(scopeAll);
  const setAll = (v: boolean) => (setScopeAll(v), set(v));
  const cur = current();
  const every = open(store).sort((a, b) => b.asked.localeCompare(a.asked));
  const here = every.filter((d) => decisionHere(cur, store.sessions, d.session));
  const shown = all || !cur ? every : here;
  const keys = shown.filter(secret);
  const groups = byProject(
    shown.filter((d) => !secret(d)),
    store.sessions,
    cur,
  );
  const done = store.decisions
    .filter((d) => d.answer != null)
    .slice(-LATELY)
    .reverse();
  const away = every.length - shown.length;
  return (
    <Page
      t="Decisions"
      tools={
        cur && (
          <Seg
            v={all ? "All projects" : "This project"}
            of={["This project", "All projects"]}
            set={(v) => setAll(v === "All projects")}
          />
        )
      }
    >
      {!synced && !shown.length ? (
        <Loading page={false} label="Reading the decisions" />
      ) : (
        !shown.length && (
          <Empty
            n="smithy"
            t={away ? "Nothing waits on you in this project" : "Nothing waits on you"}
            d="When a bot or a session needs you, the question shows here and in your chat app."
          >
            {away > 0 && (
              <Btn i="inbox" on={() => setAll(true)}>
                See {away} in other projects
              </Btn>
            )}
          </Empty>
        )
      )}
      {groups.map(([p, l]) => (
        <Box
          key={p}
          t={p || (groups.length > 1 ? "Bots and tasks" : "Waiting on you")}
          r={<span class="t3">{l.length}</span>}
        >
          {l.map((d) => (
            <Ask key={d.id} d={d} sessions={store.sessions} />
          ))}
        </Box>
      ))}
      {keys.length > 0 && (
        <Box t="Stored keys" r={<span class="t3">Something wants to use one</span>}>
          {keys.map((d) => (
            <div key={d.id} class="decs-key">
              <DecisionRow d={d} sessions={store.sessions} />
              <p class="decs-how">
                A browser can only deny it. To approve, answer in smithy on the machine that asks or in a chat app
                connected there, or run <code>smithy proxy approve {d.id.slice(7)}</code>.
              </p>
            </div>
          ))}
        </Box>
      )}
      {shown.length > 0 && away > 0 && (
        <p class="decs-away">
          <Btn k="g" i="inbox" on={() => setAll(true)}>
            {away} more in other projects
          </Btn>
        </p>
      )}
      {done.length > 0 && (
        <Box t="Answered">
          {done.map((d) => (
            <Done key={d.id} d={d} s={store.sessions[d.session]} />
          ))}
        </Box>
      )}
    </Page>
  );
}

// Ask is one question: on its line when its answers are short, else opened under it.
function Ask({ d, sessions }: { d: Dec; sessions: Record<string, Sess> }) {
  const [show, setShow] = useState(false);
  if (short(d)) return <DecisionRow d={d} sessions={sessions} />;
  return (
    <div class="decs-ask">
      <DecisionRow d={d} sessions={sessions} open={show} onOpen={() => setShow(!show)} />
      <Fold open={show}>
        <AskPanel d={d} solo later={() => setShow(false)} />
      </Fold>
    </div>
  );
}

function Done({ d, s }: { d: Dec; s?: Sess }) {
  const app = APP[d.by?.split(":")[0] ?? ""];
  const by = app ? " on " + app : d.by && !/^(web|local)$/.test(d.by) ? " by " + d.by : "";
  const said = option(label(d.answer!)).label;
  return (
    <Row
      lead={
        <span class="ic s">
          <I n={kindIcon(d)} z={16} />
        </span>
      }
      t={split(d.question).title.split("\n")[0]}
      d={[s?.bot || s?.title, (said ? `${said}, answered` : "Skipped") + by].filter(Boolean).join(" · ")}
      href={s && "#/s/" + encodeURIComponent(s.id)}
      right={
        <span class="t3" title={ago(d.asked)}>
          {ageShort(d.asked)}
        </span>
      }
    />
  );
}
