// Every bot (#/bots), and the page that starts a conversation with one. #/bots/<name> opens the last
// conversation you had with it here, or the start of the first; #/bots/<name>/new always starts another.
import { useEffect, useState } from "preact/hooks";
import { navigate, useHashLocation } from "wouter-preact/use-hash-location";
import BotAbout from "../components/botabout";
import { Loading } from "../components/loading";
import { Composer } from "../features/chat/composer";
import { useProject } from "../features/chat/projectpick";
import { Badge, Box, Btn, Empty, Face, I, type Icon, Page, Row, Search, Seg, Who } from "../kit/kit";
import {
  botAt,
  botChat,
  type BotNow,
  botPath,
  botWakes,
  editBot,
  newsOf,
  newTopic,
  reloadBots,
  talkPlace,
  talkTitle,
  useBots,
  useBotsNow,
} from "../lib/bots";
import { APP } from "../lib/channels";
import { unreadBy } from "../lib/inbox";
import { startSession, useLive } from "../lib/live";
import { useNews } from "../lib/news";
import { notifyError } from "../lib/notify";
import { href } from "../lib/router";
import { ageShort } from "../lib/sesslist";
import { look } from "../shell/list";
import "./bots.css";

const talk = (id: string) => href({ name: "session", id });

export default function Bots({ onAction }: { onAction: (a: string) => void }) {
  const l = useLive();
  const loc = useHashLocation()[0];
  const name = botAt(loc);
  const { list, error } = useBots();
  const bots = useBotsNow();
  const unread = unreadBy(useNews());
  const bot = bots.find((b) => b.name === name);
  const chat = loc.split("?")[0] === newTopic(name) ? undefined : botChat(bot);
  const [q, setQ] = useState("");
  useEffect(() => {
    if (chat) navigate(talk(chat.id).slice(1), { replace: true });
  }, [chat?.id]);
  // The address the list had for a new bot before the page for it.
  const old = loc.endsWith("?new");
  useEffect(() => {
    if (old) navigate("/newbot", { replace: true });
  }, [old]);
  if (chat || old || (name && !bot && (!l.synced || (!list && !error)))) return <Loading label="Opening it" />;
  if (bot) return <Start b={bot} key={bot.name} edit={!!list?.editable} onAction={onAction} />;
  if (name && !error)
    return (
      <Page t="Bots" up="#/bots">
        <Empty i="bot" t={`There is no bot ${name}`} d="It may have been deleted. Its conversations stay in Sessions.">
          <a class="btn" href="#/bots">
            See all of them
          </a>
        </Empty>
      </Page>
    );
  const text = q.trim().toLowerCase();
  const shown = text ? bots.filter((b) => (b.name + " " + b.about).toLowerCase().includes(text)) : bots;
  return (
    <Page
      t="Bots"
      tools={
        <>
          {bots.length > 3 && <Search v={q} set={setQ} label="Search bots" />}
          {list?.editable && (
            <a class="btn p" href={editBot()}>
              <I n="plus" z={16} />
              New bot
            </a>
          )}
        </>
      }
    >
      {error ? (
        <Empty i="warn" t="Could not read the bots" d={error}>
          <Btn i="turn" on={() => void reloadBots()}>
            Try again
          </Btn>
        </Empty>
      ) : !list ? (
        <Loading page={false} label="Reading the bots" />
      ) : shown.length ? (
        <div class="cast bots-cast">
          {shown.map((b) => (
            <Card b={b} news={newsOf(b, unread).n} key={b.name} />
          ))}
        </div>
      ) : (
        <Empty i="search" t={`No bot matches “${q.trim()}”`}>
          <Btn on={() => setQ("")}>Show all</Btn>
        </Empty>
      )}
    </Page>
  );
}

const STATE: Record<string, ["wait" | "ember" | "fail", string]> = {
  needs_you: ["wait", "needs you"],
  working: ["ember", "working"],
  off: ["fail", "off"],
};

function Card({ b, news }: { b: BotNow; news: number }) {
  const wakes = botWakes(b);
  const on = b.channels.filter((c) => !c.error);
  const st = STATE[b.state];
  return (
    <button type="button" onClick={() => navigate(botPath(b.name))}>
      <Face n={b.name} z={76} mood={b.state === "working" ? "busy" : b.state === "off" ? "off" : ""} />
      <b>
        {b.name}
        {st ? <Badge k={st[0]}>{st[1]}</Badge> : news > 0 && <Badge>{news} new</Badge>}
      </b>
      <span class="bots-about">{b.error || b.about}</span>
      {(on.length > 0 || wakes) && (
        <span class="bots-facts">
          {on.map((c) => (
            <span key={c.app + c.name} title={(APP[c.app] ?? c.app) + ", " + c.name}>
              <I n="hash" z={13} />
              <span class="cut">{c.name}</span>
            </span>
          ))}
          {wakes && (
            <span title={"Works by itself: " + wakes}>
              <I n="clock" z={13} />
              <span>{wakes}</span>
            </span>
          )}
        </span>
      )}
    </button>
  );
}

const SMITHY: [Icon, string][] = [
  ["info", "What can you do here?"],
  ["bot", "Make a bot that reviews my pull requests"],
  ["clock", "Every weekday at nine, tell me what merged"],
];
const FEW = 4;
// The composer takes a draft when it changes: the same one again has to differ.
const again = (d: string | undefined, t: string) => (d === t ? t + " " : t);

function Start({ b, edit, onAction }: { b: BotNow; edit: boolean; onAction: (a: string) => void }) {
  const l = useLive();
  const project = useProject(l.host);
  const [tab, setTab] = useState("Talk");
  const [busy, setBusy] = useState(false);
  const [draft, setDraft] = useState<string>();
  const can = !!project.dir && b.state !== "off";
  const say = async (message: string) => {
    const s = await startSession({ bot: b.name, dir: project.dir, message });
    navigate(talk(s.id).slice(1));
    return "";
  };
  // What it is for already: what its routines ask of it, then its skills, else what it says of itself.
  const asked = b.routines
    .map((r) => r.task?.prompt.trim() ?? "")
    .filter((t) => t && t.length <= 90 && !t.includes("\n"));
  const asks: [Icon, string][] =
    b.name === "smithy"
      ? SMITHY
      : [
          ["info", `What do you do, ${b.name}?`],
          ...[...new Set(asked)].slice(0, 2).map((t): [Icon, string] => ["clock", t]),
        ];
  const tell = (t: string) => {
    if (busy || !can) return;
    setBusy(true);
    say(t).catch((e) => (setBusy(false), notifyError("Could not start it", e)));
  };
  const away = b.talks.filter((s) => s.channel && s.channel !== "web" && !s.parent);
  const apps = [...new Set(away.map((s) => APP[s.channel!.split("/")[0]] ?? s.channel!.split("/")[0]))];
  return (
    <Page
      t={b.name}
      up="#/bots"
      tools={
        <>
          <Seg v={tab} of={["Talk", "About"]} set={setTab} />
          {edit && (
            <a class="btn bots-edit" href={editBot(b.name)} aria-label={"Edit " + b.name}>
              <I n="edit" z={16} />
              <span>Edit</span>
            </a>
          )}
        </>
      }
    >
      {tab === "About" ? (
        <div class="bots-info">
          <BotAbout b={b} />
        </div>
      ) : (
        <div class="bots-start">
          <div class="hello">
            <Face n={b.name} z={104} cls="in" mood={b.state === "working" ? "busy" : b.state === "off" ? "off" : ""} />
            <p class="bots-does">{b.about || "It answers what you write to it."}</p>
            {b.error && (
              <p class="bots-off" role="alert">
                It is off: {b.error}
              </p>
            )}
            <div>
              {asks.map(([i, t]) => (
                <button type="button" key={t} disabled={!can || busy} onClick={() => tell(t)}>
                  <I n={i} z={17} />
                  {t}
                </button>
              ))}
              {b.name !== "smithy" && !b.routines.length && (
                <button
                  type="button"
                  disabled={!!b.error}
                  onClick={() => (location.hash = "#/automations?bot=" + b.name)}
                >
                  <I n="clock" z={17} />
                  Give it something to do by itself
                </button>
              )}
              {(b.skills ?? []).slice(0, FEW - asks.length).map((k) => (
                <button type="button" key={k} disabled={!can} onClick={() => setDraft((d) => again(d, `/${k} `))}>
                  <I n="spark" z={17} />
                  Use {k}
                </button>
              ))}
            </div>
          </div>
          {away.length > 0 && (
            <Box t={"On " + apps.join(" and ")}>
              {away.slice(0, FEW).map((s) => (
                <Row
                  key={s.id}
                  lead={<Who bot={b.name} z={30} state={look(s)} />}
                  t={talkTitle(s)}
                  d={talkPlace(s, b)}
                  href={talk(s.id)}
                  right={<span class="t3">{ageShort(s.active || s.updated)}</span>}
                />
              ))}
            </Box>
          )}
          <div class="slot bots-comp">
            {project.error && (
              <p class="bots-off" role="alert">
                Could not read the projects: {project.error}
              </p>
            )}
            <Composer
              placeholder={project.none ? "Add a project first" : "Write to " + b.name}
              skills={l.setup?.skills ?? []}
              paths={l.setup?.paths}
              descs={l.setup?.descs}
              draft={draft}
              canSend={can}
              pills={project.pick}
              onSend={say}
              onAction={onAction}
            />
          </div>
        </div>
      )}
      {project.sheet}
    </Page>
  );
}
