import { IconButton } from "@zovaris/sephiro/icon-button";
import { useHashLocation } from "wouter-preact/use-hash-location";
import { botAt, botPath, botState, useBotsNow } from "../lib/bots";
import { useLive } from "../lib/live";
import { short } from "../lib/shellbar";
import { ago } from "../lib/store";
import BotFace from "./botface";
import { I } from "./icons";
import { St } from "./ui";
import "./sidesessions.css";
import "./sidebots.css";

// How many bots the sidebar shows; the rest are on their page, with a search.
export const SIDE_BOTS = 5;

// SideBots is the sidebar's bots: the ones that need you or work first, then the last ones you used. A click
// opens the conversation with it.
export default function SideBots({ cur }: { cur: string }) {
  const bots = useBotsNow();
  const { store } = useLive();
  const loc = useHashLocation()[0];
  const open = store.sessions[cur]?.bot || botAt(loc);
  if (!bots.length) return null;
  // The open one keeps its place in the list, so a click never hides what was clicked.
  const top = bots.slice(0, SIDE_BOTS);
  const here = bots.find((b) => b.name === open);
  if (here && !top.includes(here)) top[top.length - 1] = here;
  return (
    <div class="grp side-bots">
      <h4>
        <a href={"#" + botPath()} aria-current={loc.split("?")[0] === "/bots" ? "page" : undefined}>
          Bots
        </a>
        <span class="mono">{bots.length}</span>
        <span class="sp" />
        <IconButton
          size="sm"
          className="sfilt"
          icon={<I n="plus" sm />}
          label="New bot"
          onClick={() => void (location.hash = "#" + botPath() + "?new")}
        />
      </h4>
      {top.map((b) => {
        const st = botState(b);
        return (
          <a
            class="sess"
            href={"#" + botPath(b.name)}
            aria-current={b.name === open ? "page" : undefined}
            title={b.name + ": " + (b.error || b.about || st.word)}
          >
            <BotFace name={b.name} size={20} busy={b.state === "working"} />
            <span class="t">{b.name}</span>
            {b.state === "idle" ? (
              b.last && <span class="age">{short(ago(b.last))}</span>
            ) : (
              <St s={st.s} word={st.word} />
            )}
          </a>
        );
      })}
      {bots.length > top.length && (
        <a class="sess all" href={"#" + botPath()}>
          All {bots.length} bots
        </a>
      )}
    </div>
  );
}
