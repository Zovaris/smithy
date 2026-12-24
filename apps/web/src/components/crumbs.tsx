import { crumbs } from "../lib/agenttree";
import { href } from "../lib/router";
import type { Store } from "../lib/store";
import { newTopic } from "../lib/bots";
import BotFace from "./botface";
import { createPortal } from "preact/compat";
import "./agenttree.css";

// OfBot is the head of a conversation with a bot: who it is, and another topic with it.
function OfBot({ bot }: { bot: string }) {
  const slot = document.getElementById("head-slot");
  return (
    <>
      <nav class="crumbs t3 of-bot" aria-label="Bot">
        <BotFace name={bot} size={22} />
        <a href="#/bots" title="All bots">
          {bot}
        </a>
        <span class="crumb-sep" aria-hidden="true">
          ›
        </span>
      </nav>
      {slot &&
        createPortal(
          <>
            <span class="sp" data-tauri-drag-region />
            <a class="new-topic" href={"#" + newTopic(bot)}>
              New topic
            </a>
          </>,
          slot,
        )}
    </>
  );
}

/** Crumbs is the path from the root agent down to this child, each link a session; nothing for a root. */
export default function Crumbs({ store, id }: { store: Store; id: string }) {
  const up = crumbs(store, id);
  const bot = store.sessions[id]?.bot;
  if (bot && !up.length) return <OfBot bot={bot} />;
  if (!up.length) return null;
  return (
    <nav class="crumbs t3" aria-label="Parent agents">
      {up.map((x) => (
        <>
          <a href={href({ name: "session", id: x.id })} title={x.title}>
            {x.title}
          </a>
          <span class="crumb-sep" aria-hidden="true">
            ›
          </span>
        </>
      ))}
    </nav>
  );
}
