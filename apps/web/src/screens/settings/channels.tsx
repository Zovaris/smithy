// Channels: where your bots talk on Telegram, Slack and Discord. A channel is added, edited, tested
// and removed here; a bot's token goes to the daemon's key store and never comes back.
import { useEffect, useRef, useState } from "preact/hooks";
import { Badge, Box, Brand, Btn, Empty, I, Menu, Row } from "../../kit/kit";
import { connectTest, loadChannels, type Settings } from "../../lib/actions";
import type { Channel, ChannelList, ChannelsSaved, ChatBot } from "../../lib/api.gen";
import {
  appOf,
  type ChannelForm,
  channelFacts,
  channelState,
  formOf,
  removal,
  removeBot,
  removeChannel,
} from "../../lib/channels";
import { testLine } from "../../lib/settingsnav";
import { ChannelDialog, TokenDialog } from "./channelform";
import { Ask, type Question, say, why } from "./parts";
import { Failed } from "../failed";

export const Mark = ({ app }: { app: string }) => (
  <span class="ic">{app === "slack" ? <I n="hash" /> : <Brand n={app} />}</span>
);

type Open = { kind: "form"; form: ChannelForm } | { kind: "token"; bot: ChatBot };

export default function Channels({ st }: { st: Settings | null }) {
  const [list, setList] = useState<ChannelList | null>(null);
  const [lost, setLost] = useState("");
  const [sent, setSent] = useState<{ key: string; lines: string[] } | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [open, setOpen] = useState<Open | null>(null);
  const [q, setQ] = useState<Question | null>(null);
  const [restart, setRestart] = useState(false);
  const later = useRef(0);
  const read = () =>
    loadChannels().then(
      (l) => {
        // An older daemon answers without what the forms need: its list is read-only.
        const full = { ...l, bots: l.bots ?? [], apps: l.apps ?? [], kinds: l.kinds ?? [] };
        setList(full);
        setLost("");
        return full;
      },
      (x) => {
        setLost(why(x));
        return null;
      },
    );
  useEffect(() => void read(), [st]);
  useEffect(() => () => clearTimeout(later.current), []);
  const done = (s: ChannelsSaved, msg: string) => {
    setList(s.list);
    setRestart(s.restart);
    say(msg);
    // Whether the app takes the bot shows a moment after it connects.
    clearTimeout(later.current);
    if (!s.restart) later.current = window.setTimeout(read, 3000);
  };
  const test = async (key: string) => {
    setBusy(key);
    const lines = await connectTest(key).then(
      (r) => [...r.results, ...(r.error ? [r.error] : [])],
      (x) => ["test: " + why(x)],
    );
    setSent({ key, lines });
    setBusy(null);
  };
  const dropped = (p: Promise<ChannelsSaved>, msg: string) =>
    p.then(
      (s) => done(s, msg),
      async (x) => (say("error: " + why(x)), void (await read())),
    );
  const out = (key: string) =>
    sent?.key === key && (
      <span class="set-result" role="status">
        {sent.lines.length ? sent.lines.map(testLine).join(", ") : "No channel is set up yet, so nothing was sent."}
      </span>
    );
  const can = !!list?.editable;
  const add = () => list && setOpen({ kind: "form", form: formOf(list, null) });
  if (!list && lost) return <Failed what="the channels" err={lost} again={() => void read()} />;
  return (
    <>
      {restart && <p class="set-warn set-pad">Saved. It counts after you restart smithy daemon.</p>}
      {(lost || list?.error) && (
        <p class="set-err" role="alert">
          {lost || list?.error}
        </p>
      )}
      <section class="box" id="set-channels">
        <h2>
          Channels
          <span class="sp" />
          {!!list?.channels.length && (
            <Btn s k="g" i="pulse" load={busy === ""} off={busy !== null && busy !== ""} on={() => void test("")}>
              Test all
            </Btn>
          )}
          {can && (
            <Btn s i="plus" on={add}>
              Add channel
            </Btn>
          )}
        </h2>
        <div>
          {out("")}
          {list && !can && <p class="set-note set-pad">Only the daemon's own machine can change these.</p>}
          {list?.channels.map((c: Channel, i) => {
            const state = channelState(c);
            return (
              <Row
                key={c.key + i}
                lead={<Mark app={c.app} />}
                t={c.name}
                d={
                  <span class="set-wrap">
                    {channelFacts(c).join(", ")}
                    {c.prompt && <span class="cut">Prompt: {c.prompt}</span>}
                    {c.shared && <span>{c.shared}</span>}
                    {c.from && <span>From the setting {c.from}.</span>}
                    {c.error && <span class="set-warn">{c.error}</span>}
                    {out(c.key)}
                  </span>
                }
                right={
                  <>
                    <Badge k={state.s === "ready" ? "ok" : state.s === "needs_you" ? "wait" : ""}>{state.word}</Badge>
                    <Btn
                      i="pulse"
                      label={"Test " + c.name}
                      load={busy === c.key}
                      off={busy !== null && busy !== c.key}
                      on={() => void test(c.key)}
                    >
                      Test
                    </Btn>
                    {can && (
                      <Menu
                        label={"More for " + c.name}
                        of={[
                          ...(c.locked
                            ? []
                            : [["edit", "Edit", () => setOpen({ kind: "form", form: formOf(list, c) })] as const]),
                          [
                            "trash",
                            "Remove",
                            () =>
                              setQ({
                                t: `Remove ${c.name}?`,
                                d: removal(c),
                                verb: "Remove",
                                yes: () => dropped(removeChannel(list.rev, c), `${c.name} removed`),
                              }),
                            true,
                          ] as const,
                        ].map((x) => [...x])}
                      />
                    )}
                  </>
                }
              />
            );
          })}
          {list && !list.channels.length && (
            <Empty
              i="chat"
              t="No channels yet"
              d="A channel is a place on Telegram, Slack or Discord where smithy posts alerts or chats with you."
            >
              {can && (
                <Btn k="p" i="plus" on={add}>
                  Add a channel
                </Btn>
              )}
            </Empty>
          )}
        </div>
      </section>
      {!!list?.bots.length && (
        <section class="box" id="set-bots">
          <h2>Bots</h2>
          <div>
            {list.bots.map((b) => {
              const label = appOf(list, b.app).label;
              return (
                <Row
                  key={b.app + b.name}
                  lead={<Mark app={b.app} />}
                  t={`${label} ${b.name}`}
                  d={
                    <span class="set-wrap">
                      {b.channels ? `${b.channels} ${b.channels === 1 ? "channel" : "channels"}` : "No channel uses it"}
                      {b.error && <span class="set-warn">{b.error}</span>}
                    </span>
                  }
                  right={
                    <>
                      <Badge k={b.error ? "wait" : b.channels ? "ok" : ""}>
                        {b.error ? "off" : b.channels ? "on" : "unused"}
                      </Badge>
                      {can && (
                        <Btn
                          i="key"
                          label={`${b.stored ? "Replace" : "Set"} the token of ${label} ${b.name}`}
                          on={() => setOpen({ kind: "token", bot: b })}
                        >
                          {b.stored ? "Replace token" : "Set token"}
                        </Btn>
                      )}
                      {can && b.stored && !b.channels && (
                        <Btn
                          k="d"
                          i="trash"
                          label={`Remove ${label} ${b.name}`}
                          on={() =>
                            setQ({
                              t: "Remove this bot?",
                              d: "Its token is deleted from smithy's key store.",
                              verb: "Remove",
                              yes: () => dropped(removeBot(b), "Bot removed"),
                            })
                          }
                        />
                      )}
                    </>
                  }
                />
              );
            })}
          </div>
        </section>
      )}
      {list && open?.kind === "form" && (
        <ChannelDialog
          list={list}
          start={open.form}
          onList={setList}
          onReload={read}
          onClose={() => setOpen(null)}
          onSaved={(s, name) => {
            done(s, `${name} saved`);
            setOpen(null);
          }}
        />
      )}
      {list && open?.kind === "token" && (
        <TokenDialog
          list={list}
          bot={open.bot}
          onClose={() => setOpen(null)}
          onSaved={(s) => {
            done(s, "Token saved");
            setOpen(null);
          }}
        />
      )}
      <Ask q={q} close={() => setQ(null)} />
    </>
  );
}
