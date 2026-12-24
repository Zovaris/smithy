import { Button } from "@zovaris/sephiro/button";
import { Input } from "@zovaris/sephiro/input";
import { Notice } from "@zovaris/sephiro/notice";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/input.css";
import "@zovaris/sephiro/css/notice.css";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { navigate, useHashLocation } from "wouter-preact/use-hash-location";
import BotAbout from "../components/botabout";
import BotFace from "../components/botface";
import { Loading } from "../components/loading";
import { PageHead } from "../components/pagehead";
import { St } from "../components/ui";
import { Composer } from "../features/chat/composer";
import { useProject } from "../features/chat/projectpick";
import {
  botAt,
  botChat,
  botFacts,
  botPath,
  botState,
  newTopic,
  reloadBots,
  useBots,
  useBotsNow,
  type BotNow,
} from "../lib/bots";
import { startSession, useLive } from "../lib/live";
import { href } from "../lib/router";
import { ageShort } from "../lib/sesslist";
import "./bots.css";

const BotEditor = lazy(() => import("../components/boteditor"));
// From this many bots on, the list has a search.
const MANY = 8;

// Bots is every bot (#/bots). A bot opens in the conversation you have with it; #/bots/<name> is that, or
// the page to start one when there is none yet, as #/bots/<name>/new always is.
export default function Bots({ onAction }: { onAction: (a: string) => void }) {
  const l = useLive();
  const loc = useHashLocation()[0];
  const name = botAt(loc);
  const { list, error } = useBots();
  const bots = useBotsNow();
  const [q, setQ] = useState("");
  const [edit, setEdit] = useState<import("../components/boteditor").Edit | null>(null);
  const bot = bots.find((b) => b.name === name);
  const chat = loc.split("?")[0] === newTopic(name) ? undefined : botChat(bot);
  useEffect(() => {
    if (chat) navigate(href({ name: "session", id: chat.id }).slice(1), { replace: true });
  }, [chat?.id]);
  const create = () => void import("../components/boteditor").then((m) => setEdit(m.newBot));
  const wantsNew = loc.endsWith("?new");
  useEffect(() => {
    if (wantsNew && list?.editable) create();
  }, [wantsNew, list?.editable]);
  if (chat || (name && !l.synced && !bot)) return <Loading label="Opening the conversation" />;
  const waiting = bots.reduce((n, b) => n + b.asks.length, 0);
  const text = q.trim().toLowerCase();
  const shown = text ? bots.filter((b) => (b.name + " " + b.about).toLowerCase().includes(text)) : bots;
  return (
    <section class="page narrow bots-page" aria-label="Bots">
      <PageHead
        title="Bots"
        sub={
          bot
            ? ""
            : waiting
              ? `${waiting} ${waiting === 1 ? "question waits" : "questions wait"} on you.`
              : "Pick one to talk to it."
        }
        onReload={name ? undefined : reloadBots}
      >
        {list?.editable && !bot && (
          <Button variant="primary" size="sm" onClick={create}>
            New bot
          </Button>
        )}
      </PageHead>
      {error && <Notice variant="danger">Could not read the bots: {error}</Notice>}
      {!list && !error && <Loading page={false} label="Reading the bots" />}
      {list && name && !bot && (
        <p class="hint">
          There is no bot {name}. <a href={"#" + botPath()}>See all of them</a>.
        </p>
      )}
      {!name && bots.length > MANY && (
        <Input
          type="search"
          aria-label="Search bots"
          placeholder={`Search ${bots.length} bots`}
          value={q}
          onInput={(e) => setQ(e.currentTarget.value)}
          spellcheck={false}
        />
      )}
      {!name && !!list && (
        <div class="bot-list">
          {shown.map((b) => (
            <Row b={b} key={b.name} />
          ))}
          {!shown.length && <p class="hint">No bot matches “{q.trim()}”.</p>}
        </div>
      )}
      {bot && <Start b={bot} key={bot.name} onAction={onAction} />}
      {edit && (
        <Suspense fallback={null}>
          <BotEditor
            e={edit}
            open
            onClose={() => (setEdit(null), wantsNew && navigate(botPath(), { replace: true }))}
            onSaved={(n) => (setEdit(null), navigate(botPath(n)))}
          />
        </Suspense>
      )}
    </section>
  );
}

function Row({ b }: { b: BotNow }) {
  const st = botState(b);
  return (
    <a class="bot-row" href={"#" + botPath(b.name)}>
      <BotFace name={b.name} size={44} busy={b.state === "working"} />
      <span class="bot-t">
        <strong>{b.name}</strong>
        <span>{b.error || b.about}</span>
      </span>
      <span class="bot-m">
        {b.state !== "idle" && <St s={st.s} word={st.word} />}
        <span>{[...botFacts(b), b.last ? ageShort(b.last) : ""].filter(Boolean).join(" · ")}</span>
      </span>
    </a>
  );
}

// Start is a bot you have no conversation with yet, or a new topic with it: who it is, the box to write in,
// and all there is to know about it.
function Start({ b, onAction }: { b: BotNow; onAction: (a: string) => void }) {
  const l = useLive();
  const project = useProject(l.host);
  return (
    <>
      <div class="bot-hi">
        <BotFace name={b.name} size={72} busy={b.state === "working"} />
        <h2>{b.name}</h2>
        <p>{b.about}</p>
      </div>
      <div class="ns-panel ns-compose">
        <Composer
          placeholder={"Message " + b.name}
          skills={l.setup?.skills ?? []}
          paths={l.setup?.paths}
          descs={l.setup?.descs}
          canSend={!!project.dir && b.state !== "off"}
          pills={project.pick}
          onSend={async (message) => {
            const s = await startSession({ bot: b.name, dir: project.dir, message });
            navigate(href({ name: "session", id: s.id }).slice(1));
            return "";
          }}
          onAction={onAction}
        />
      </div>
      {project.error && <Notice variant="danger">{project.error}</Notice>}
      <BotAbout b={b} />
      {project.sheet}
    </>
  );
}
