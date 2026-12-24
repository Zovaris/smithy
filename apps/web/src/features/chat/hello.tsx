// An empty chat: who is there and a few ways to start.
import { Face, Harness, I, type Icon } from "../../kit/kit";
import { botPath, useBots } from "../../lib/bots";
import { useLive } from "../../lib/live";
import { agentName, place, type Sess } from "../../lib/store";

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
