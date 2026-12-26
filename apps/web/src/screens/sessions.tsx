import { useEffect, useState } from "preact/hooks";
import { Loading } from "../components/loading";
import { Pick } from "../components/pick";
import { Work } from "../components/work";
import { Badge, Box, Btn, Empty, Glide, I, Menu, Page, Row, Search, Who } from "../kit/kit";
import { look } from "../shell/list";
import type { SessionList } from "../lib/api.gen";
import { getJSON } from "../lib/client";
import { lastSaid } from "../lib/home";
import { archiveSession, stopSession, useLive } from "../lib/live";
import { fails, tell } from "../lib/notify";
import { loadProjects, type ProjectList } from "../lib/projects";
import { go, href } from "../lib/router";
import { current, inside, projectName, scopeAll, setScopeAll } from "../lib/scope";
import { ageShort, firstPage, nextPage, PAGE_SIZE, pageURL, prevPage, runsOf, type Filter } from "../lib/sesslist";
import { agentName, alone, background, place, sessions, STATUS_WORD, type Sess } from "../lib/store";
import "./sessions.css";

const TABS = [
  ["", "All"],
  ["working", "Working"],
  ["needs_you", "Needs you"],
  ["archived", "Archived"],
] as const;
const busy = (st: string) => st === "working" || st === "needs_you";
// How many background runs show before you ask for the rest.
const RUNS = 5;
const ENDED: [string, string][] = [
  ["", "Any state"],
  ["done", "Done"],
  ["failed", "Failed"],
  ["cancelled", "Stopped"],
];

export function archive(s: Sess, on: boolean, after?: () => void) {
  const name = s.title || "The session";
  archiveSession(s.id, on).then(
    () => {
      after?.();
      tell({
        k: "ok",
        icon: "archive",
        t: on ? `${name} archived` : `${name} restored`,
        act: [
          "Undo",
          () => void archiveSession(s.id, !on).then(after, fails(on ? "Could not restore" : "Could not archive")),
        ],
      });
    },
    fails(on ? "Could not archive" : "Could not restore"),
  );
}

/** SessionRow is one session in a list: its picture, what it does now, and its values in columns. */
export function SessionRow({ s, after }: { s: Sess & { prs?: string[] }; after?: () => void }) {
  const { store } = useLive();
  const c = store.changes?.[s.id];
  const pr = c?.pr?.number ? "#" + c.pr.number : s.prs?.length ? "#" + s.prs[s.prs.length - 1].split("/").pop() : "";
  const bg = background(s);
  const to = href({ name: "session", id: s.id });
  return (
    <Row
      cls="cols"
      href={to}
      lead={<Who bot={s.bot} agent={s.agent} z={36} state={look(s)} />}
      t={s.title || "New session"}
      d={[s.bot, bg && s.role, bg && place(s), lastSaid(store, s), s.model || agentName(s.agent)]
        .filter(Boolean)
        .join(" · ")}
      right={
        <>
          <span class="c1">
            {!!c?.files && !bg && alone(store, s) && (
              <>
                <em>+{c.added}</em> <s>−{c.removed}</s>
              </>
            )}
          </span>
          <span class="c2">
            {pr && (
              <>
                <I n="merge" z={14} />
                {pr}
              </>
            )}
          </span>
          <span class="c3">
            {s.status === "needs_you" ? (
              <Badge k="wait">needs you</Badge>
            ) : s.status === "working" ? (
              <Badge k="ember">working</Badge>
            ) : s.status === "failed" ? (
              <Badge k="fail">failed</Badge>
            ) : (
              <span class="t3">{s.status === "cancelled" ? "stopped" : (STATUS_WORD[s.status] ?? s.status)}</span>
            )}
          </span>
          <span class="c4 t3" title={new Date(s.updated).toLocaleString()}>
            {ageShort(s.updated)}
          </span>
          <Menu
            label={"More for " + (s.title || "this session")}
            of={[
              [
                "chat",
                s.status === "cancelled" || s.status === "failed" ? "Resume" : "Open",
                () => (location.hash = to),
              ],
              ...(busy(s.status)
                ? [
                    ["stop", "Stop", () => void stopSession(s.id).then(after, fails("Could not stop"))] as [
                      "stop",
                      string,
                      () => void,
                    ],
                  ]
                : []),
              s.archived
                ? ["undo", "Restore", () => archive(s, false, after)]
                : ["archive", "Archive", () => archive(s, true, after)],
            ]}
          />
        </>
      }
    />
  );
}

// Sessions lists every session, a page at a time from the daemon: filtered by status, agent,
// project and text, newest first. The page reads again when a session starts or changes.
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
  const put = live.filter((s) => s.archived).length;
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
  }, [f, cursor, live.length, stamp, put, gen]);
  const set = (p: Partial<Filter>) => (setF({ ...f, ...p }), setPg(firstPage()));
  const again = () => setGen((g) => g + 1);
  const old = f.status === "archived";
  const tab = TABS.some(([v]) => v === f.status) ? f.status : "";
  // The live state wins over the page read before it, so a row leaves the moment it is put away.
  const rows = ((res?.sessions ?? []) as Sess[])
    .map((s) => ({ ...s, ...l.store.sessions[s.id] }))
    .filter((s) => !!s.archived === old);
  const code = rows.filter((s) => !s.bot);
  const bots = rows.filter((s) => s.bot);
  const total = res?.total ?? rows.length;
  const from = pg.at * PAGE_SIZE;
  const agents = [...new Set(live.map((s) => s.agent))].sort();
  const count = (st: string) =>
    live.filter(
      (s) =>
        !s.archived &&
        !background(s) &&
        s.status === st &&
        (!f.agent || s.agent === f.agent) &&
        (!f.project || inside(s.dir, f.project)),
    ).length;
  const runs = pg.at ? [] : runsOf(live, f);
  const [every, setEvery] = useState(false);
  // A tab with nothing in it is good news, not a search that failed.
  const idle =
    f.q || f.agent || f.project
      ? null
      : f.status === "needs_you"
        ? "No session needs you"
        : f.status === "working"
          ? "No session is working"
          : null;
  const filtered = !!(f.q || f.status || f.agent || f.project);
  return (
    <Page
      t="Sessions"
      tools={
        <>
          <a
            class="btn ses-in"
            href="#/import"
            aria-label="Bring one in from another agent"
            title="Bring one in from another agent"
          >
            <I n="down" z={16} />
            <span>Bring one in</span>
          </a>
          <Btn k="p" i="plus" on={() => go({ name: "new" })}>
            New session
          </Btn>
        </>
      }
    >
      <div class="bar2 ses-tabs">
        <Glide cls="seg" label="Which sessions">
          {TABS.map(([v, t]) => (
            <button type="button" key={t} aria-pressed={tab === v} onClick={() => set({ status: v })}>
              {t}
              {busy(v) && count(v) > 0 && <span class="ses-n">{count(v)}</span>}
            </button>
          ))}
        </Glide>
        <span class="sp" />
        <button type="button" class="ib" aria-label="Reload" title="Reload" onClick={again}>
          <I n="turn" />
        </button>
      </div>
      <div class="bar2 ses-filters" role="search">
        <Search v={f.q} set={(q) => set({ q })} label="Search title, project or agent" />
        {!old && (
          <Pick
            label="State"
            v={ENDED.some(([v]) => v === f.status) ? f.status : ""}
            of={ENDED}
            set={(status) => set({ status })}
          />
        )}
        <Pick
          label="Agent"
          v={f.agent}
          of={[["", "Any agent"], ...agents.map((a) => [a, agentName(a)] as [string, string])]}
          set={(agent) => set({ agent })}
        />
        <Pick
          label="Project"
          v={f.project}
          of={[
            ["", "All projects"],
            ...[...new Set([current(), ...(pl?.known ?? pl?.projects ?? []).map((x) => x.dir)])]
              .filter(Boolean)
              .map((d) => [d, projectName(d)] as [string, string]),
          ]}
          set={(project) => (setScopeAll(!project), set({ project }))}
        />
      </div>
      {!res && !err && <Loading page={false} label="Reading the sessions" />}
      {err && (
        <Empty i="warn" t="Could not read the sessions" d={err}>
          <Btn i="turn" on={again}>
            Try again
          </Btn>
        </Empty>
      )}
      {[...new Set(code.map(place))].map((p) => {
        const of = code.filter((s) => place(s) === p);
        return (
          <Box key={p} t={p || "No folder"} r={<span class="t3">{of.length}</span>}>
            {of.map((s) => (
              <SessionRow key={s.id} s={s} after={again} />
            ))}
          </Box>
        );
      })}
      {!!bots.length && (
        <Box t="With your bots" r={<span class="t3">{bots.length}</span>}>
          {bots.map((s) => (
            <SessionRow key={s.id} s={s} after={again} />
          ))}
        </Box>
      )}
      {res &&
        !err &&
        !rows.length &&
        !runs.length &&
        (old && !f.q && !f.agent && !f.project ? (
          <Empty i="archive" t="Nothing archived" d="Sessions you put away stay here, with everything they did." />
        ) : filtered ? (
          <Empty i={idle ? "chat" : "search"} t={idle ?? "No session matches these filters"}>
            <Btn
              i={idle ? "list" : "x"}
              on={() => (setScopeAll(true), set({ q: "", status: "", agent: "", project: "" }))}
            >
              {idle ? "All sessions" : "Clear the filters"}
            </Btn>
          </Empty>
        ) : (
          <Empty i="chat" t="No sessions yet" d="Ask for a change in your code and it opens here.">
            <Btn k="p" i="plus" on={() => go({ name: "new" })}>
              New session
            </Btn>
          </Empty>
        ))}
      {(pg.at > 0 || !!res?.next_cursor) && (
        <nav class="ses-pager" aria-label="Pages of sessions">
          <span class="t3 s13">
            {from + 1} to {from + (res?.sessions.length ?? 0)} of {total}
          </span>
          <span class="sp" />
          <Btn off={pg.at === 0} on={() => setPg(prevPage(pg))}>
            Previous
          </Btn>
          <Btn off={!res?.next_cursor} on={() => res?.next_cursor && setPg(nextPage(pg, res.next_cursor))}>
            Next
          </Btn>
        </nav>
      )}
      {res && !!runs.length && (
        <Box t="Background runs" r={<span class="t3">{runs.length}</span>}>
          {(every ? runs : runs.slice(0, RUNS)).map((s) => (
            <SessionRow key={s.id} s={s} after={again} />
          ))}
          {runs.length > RUNS && (
            <Btn s k="g" on={() => setEvery(!every)}>
              {every ? `The last ${RUNS}` : `Show all ${runs.length}`}
            </Btn>
          )}
        </Box>
      )}
      {res && <Work dir={f.project} />}
    </Page>
  );
}
