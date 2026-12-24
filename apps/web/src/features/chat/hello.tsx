// An empty chat: who is there and a few ways to start.
import { Face, Harness, I, type Icon } from "../../kit/kit";
import { botPath, useBots } from "../../lib/bots";
import { useLive } from "../../lib/live";
import { agentName, background, place, type Sess, sessionModel, STATUS_WORD } from "../../lib/store";
import { dur } from "../../lib/timeline";

const CODE: [string, Icon][] = [
  ["Fix the failing checks on this branch", "pulse"],
  ["Explain how this project is laid out", "folder"],
  ["Get my open pull requests green", "merge"],
  ["Record the last decision", "book"],
];
export default function Hello({ s, send }: { s: Sess; send: (t: string) => void }) {
  const { store, setup } = useLive();
  const { list } = useBots();
  const about = list?.bots.find((b) => b.name === s.bot)?.about;
  const branch = store.changes?.[s.id]?.branch;
  const n = setup?.skills?.length ?? 0;
  const start: [string, Icon][] = s.bot
    ? [
        [`What do you do, ${s.bot}?`, "info"],
        ["What changed since we last spoke?", "cal"],
      ]
    : CODE;
  if (background(s)) {
    const busy = s.status === "working";
    const word = s.status === "cancelled" ? "stopped" : (STATUS_WORD[s.status] ?? s.status);
    return (
      <div class="hello">
        <Harness a={s.agent} z={84} state={busy ? "work" : ""} />
        <h2>{s.title}</h2>
        <p>{busy ? "It runs in the background and keeps" : "It ran in the background and kept"} no conversation.</p>
        <div class="facts">
          <span>
            <I n={busy ? "clock" : s.status === "done" ? "check" : "warn"} z={14} />
            {busy
              ? "Working"
              : `${word.replace(/^./, (c) => c.toUpperCase())} after ${dur(Date.parse(s.updated) - Date.parse(s.created))}`}
          </span>
          {[s.role, sessionModel(s.agent, s.model) || agentName(s.agent), place(s)].filter(Boolean).map((x) => (
            <span key={x}>{x}</span>
          ))}
        </div>
      </div>
    );
  }
  return (
    <div class="hello">
      {s.bot ? <Face n={s.bot} z={104} cls="in" fly="work" /> : <Harness a={s.agent} z={84} />}
      <h2>{s.bot || "What do we change?"}</h2>
      <p>{s.bot ? about : `${agentName(s.agent)} is ready in ${place(s) || "this folder"}.`}</p>
      {!s.bot && (branch || n > 0) && (
        <div class="facts">
          {branch && (
            <span>
              <I n="branch" z={14} />
              {branch}
            </span>
          )}
          {n > 0 && (
            <a href="#/skills">
              <I n="spark" z={14} />
              {n} {n === 1 ? "skill" : "skills"}
            </a>
          )}
        </div>
      )}
      {s.bot && (
        <div class="facts">
          <a href={"#" + botPath(s.bot)}>
            <I n="bot" z={14} />
            About it
          </a>
        </div>
      )}
      <div>
        {start.map(([t, i]) => (
          <button type="button" onClick={() => send(t)}>
            <I n={i} z={17} />
            {t}
          </button>
        ))}
      </div>
    </div>
  );
}
