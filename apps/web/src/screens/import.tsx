import { useEffect, useState } from "preact/hooks";
import { useHashLocation } from "wouter-preact/use-hash-location";
import { Loading } from "../components/loading";
import { Pick } from "../components/pick";
import { found, groups, harnessName, targets } from "../features/import/importlist";
import { Box, Btn, Empty, Glide, Harness, Page, Row, Search } from "../kit/kit";
import type { ImportableSession, ImportedSession } from "../lib/api.gen";
import { getJSON, postJSON } from "../lib/client";
import { tell } from "../lib/notify";
import { go } from "../lib/router";
import type { Setup } from "../lib/setup";
import { ago } from "../lib/commits";
import "./import.css";

// Import brings in a conversation another harness left on this machine: pick it, pick the agent
// that goes on with it, and it opens as a smithy session. /import <agent> opens it at #/import?to=.
export default function Import() {
  const [loc] = useHashLocation();
  const first = new URLSearchParams(loc.split("?")[1] ?? "").get("to") ?? "";
  const [list, setList] = useState<ImportableSession[] | null>(null);
  const [agents, setAgents] = useState(targets([]));
  const [to, setTo] = useState(first);
  const [from, setFrom] = useState("");
  const [q, setQ] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState("");
  const load = () => {
    setErr("");
    getJSON<{ sessions: ImportableSession[] }>("/v1/migrate/sessions?limit=30").then(
      (r) => setList(r.sessions ?? []),
      (e) => setErr(String((e as Error).message ?? e)),
    );
  };
  useEffect(() => {
    load();
    getJSON<Setup>("/v1/setup").then(
      (s) => setAgents(targets(s.agents)),
      () => {},
    );
  }, []);
  const pick = (s: ImportableSession) => {
    setBusy(s.id);
    setErr("");
    postJSON<ImportedSession>("/v1/migrate/import", { harness: s.harness, ref: s.id, to }).then(
      (r) => {
        go({ name: "session", id: r.session });
        tell({
          k: "ok",
          t: `Brought in from ${harnessName(s.harness)}`,
          d: "Resume it there with: " + r.resume,
          ms: 9000,
        });
      },
      (e) => (setBusy(""), setErr(String((e as Error).message ?? e))),
    );
  };
  const opts = agents.some((a) => a.value === to) ? agents : [...agents, { value: to, label: to }];
  const sources = groups(list ?? []);
  const rows = found(list ?? [], from, q);
  return (
    <Page t="Bring in a session" up="#/sessions">
      <p class="why">
        Go on here with a conversation from another agent. It starts in the same folder, with a short summary of that
        conversation as the first message.
      </p>
      {!!list?.length && (
        <>
          <div class="bar2">
            {sources.length > 1 && (
              <Glide cls="seg imp-from" label="Where it comes from">
                {[["", "All"], ...sources.map((g) => [g.harness, g.name])].map(([h, n]) => (
                  <button type="button" key={h} aria-pressed={from === h} onClick={() => setFrom(h)}>
                    {n}
                  </button>
                ))}
              </Glide>
            )}
            <span class="sp" />
            <span class="imp-to">
              <span class="t3 s13">Start it on</span>
              <Pick label="Agent to start the session on" v={to} of={opts.map((a) => [a.value, a.label])} set={setTo} />
            </span>
          </div>
          <div class="bar2 imp-find">
            <Search v={q} set={setQ} label="Search title or folder" />
          </div>
        </>
      )}
      {err && (
        <Empty i="warn" t={list ? "Could not bring it in" : "Could not read the sessions"} d={err}>
          {!list && (
            <Btn i="turn" on={load}>
              Try again
            </Btn>
          )}
        </Empty>
      )}
      {!list && !err && <Loading page={false} label="Reading the sessions" />}
      {list && !list.length && (
        <Empty
          i="down"
          t="No sessions from Claude Code, Codex or OpenCode on this machine."
          d="What you do in those programs shows up here, ready to bring in."
        >
          <Btn k="p" i="plus" on={() => go({ name: "new" })}>
            New session
          </Btn>
        </Empty>
      )}
      {!!rows.length && (
        <Box>
          {rows.map((s) => (
            <Row
              key={s.harness + s.id}
              lead={<Harness a={s.harness} z={36} />}
              t={s.title || s.id}
              d={[harnessName(s.harness), ago(s.updated), s.dir].filter(Boolean).join(" · ")}
              right={
                <Btn i="down" load={busy === s.id} off={!!busy && busy !== s.id} on={() => pick(s)}>
                  Bring it in
                </Btn>
              }
            />
          ))}
        </Box>
      )}
      {!!list?.length && !rows.length && <Empty i="search" t="No session matches." />}
    </Page>
  );
}
