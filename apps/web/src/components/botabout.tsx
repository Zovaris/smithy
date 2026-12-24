// What there is to know about a bot, beside a conversation with it (cur) or on its page: what waits on you
// in its other ones, what it does by itself, where it talks and how it works. Beside a conversation the
// others have a tab of their own.
import { useState } from "preact/hooks";
import { Btn, Face, Grp, I, type Icon, Menu, Row, Switch, Who } from "../kit/kit";
import {
  type BotNow,
  cancelWake,
  comesBack,
  editBot,
  reloadBots,
  talkPlace,
  talkTitle,
  useBots,
  wakeWhen,
} from "../lib/bots";
import { runsOn } from "../lib/botfile";
import { APP } from "../lib/channels";
import { useModelName } from "../lib/modelname";
import { fails, tell } from "../lib/notify";
import { href } from "../lib/router";
import { ageShort } from "../lib/sesslist";
import { agentName } from "../lib/store";
import { runTask, setSchedule } from "../lib/workflows";
import { look } from "../shell/list";
import { split } from "./ui";
import "./botabout.css";

const SHOWN = 5;
const Pic = ({ n }: { n: Icon }) => (
  <span class="ic s">
    <I n={n} z={16} />
  </span>
);
const talk = (id: string) => href({ name: "session", id });

export default function BotAbout({ b, cur = "" }: { b: BotNow; cur?: string }) {
  const { list } = useBots();
  const [all, setAll] = useState(false);
  const asks = b.asks.filter((d) => d.session !== cur);
  const wakes = comesBack(b);
  const { talks } = b;
  const on = b.routines.filter((r) => r.enabled);
  const spent = b.talks.reduce((n, s) => n + (s.usage?.cost_usd ?? 0), 0);
  const act = (what: string, f: () => Promise<unknown>, done?: string) => () =>
    void f().then(() => (done && tell({ k: "ok", bot: b.name, tile: b.name, t: done }), reloadBots()), fails(what));
  const pause = act(
    on.length ? "Could not pause it" : "Could not resume it",
    () => Promise.all((on.length ? on : b.routines).map((r) => setSchedule(r.name, !on.length))),
    on.length ? `The routines of ${b.name} are paused` : `The routines of ${b.name} are on again`,
  );
  const more: Parameters<typeof Menu>[0]["of"] = [
    ...(list?.editable
      ? [["edit", "Edit", () => void (location.hash = editBot(b.name))] as [Icon, string, () => void]]
      : []),
    ...(b.routines.length
      ? [
          [on.length ? "pause" : "play", on.length ? "Pause its routines" : "Resume its routines", pause] as [
            Icon,
            string,
            () => void,
          ],
        ]
      : []),
  ];
  const role = /^role (.+)/.exec(b.runs ?? "")?.[1];
  const run = runsOn(role ? "" : (b.runs ?? ""));
  const model = useModelName(run.agent, run.model, !!run.model);
  const runs = role ? `The ${role} role` : run.agent ? agentName(run.agent) : "The default agent";
  const how: [string, string][] = [
    ["Runs on", [runs, model, b.effort && b.effort + " effort"].filter(Boolean).join(", ")],
    ["Merges", b.merges === "auto" ? "By itself, once the checks pass" : "After you say yes"],
    ["Skills", b.skills?.join(", ") ?? ""],
    ["File", b.ours ? "Comes with smithy" : b.path.replace(/^\/(Users|home)\/[^/]+/, "~")],
  ];
  return (
    <div class="botabout">
      <div class="who2">
        <Face n={b.name} z={64} mood={b.state === "working" ? "busy" : b.state === "off" ? "off" : ""} />
        <div class="tx">
          <b>{b.name}</b>
          <span class="d">{b.about}</span>
        </div>
        {more.length > 0 && <Menu of={more} label={"More about " + b.name} />}
      </div>
      {b.error && (
        <p class="botabout-err" role="alert">
          <I n="warn" z={16} />
          It is off: {b.error}
        </p>
      )}
      <div class="nums">
        <span>
          <b>{on.length + wakes.length}</b>coming up
        </span>
        <span>
          <b>{b.talks.length}</b>
          {b.talks.length === 1 ? "conversation" : "conversations"}
        </span>
        <span>
          <b>${spent.toFixed(2)}</b>spent in them
        </span>
      </div>
      {asks.length > 0 && (
        <Grp t="Waiting on you">
          {asks.map((d) => (
            <Row key={d.id} lead={<Pic n="chat" />} t={split(d.question).title.split("\n")[0]} href={talk(d.session)} />
          ))}
        </Grp>
      )}
      <Grp t="Next">
        {wakes.map((w) => (
          <Row
            key={w.id}
            lead={<Pic n="clock" />}
            t={w.note}
            d={"Comes back " + wakeWhen(w)}
            href={talk(w.session)}
            right={
              <Btn
                s
                k="g"
                i="x"
                label={"Do not come back: " + w.note}
                on={act("Could not cancel it", () => cancelWake(w.session, w.id), "It will not come back for that")}
              />
            }
          />
        ))}
        {b.routines.map((r) => (
          <Row
            key={r.name}
            lead={<Pic n="cal" />}
            t={r.name}
            d={
              (r.enabled ? r.every : "Paused") +
              (r.last && r.last.status !== "ok" ? ", the last run " + r.last.status : "")
            }
            right={
              <>
                <Btn
                  s
                  k="g"
                  i="play"
                  label={"Run " + r.name + " now"}
                  on={act("Could not run it", () => runTask(r.name), r.name + " started")}
                />
                <Switch
                  on={r.enabled}
                  label={r.name}
                  set={(v) => act("Could not change it", () => setSchedule(r.name, v))()}
                />
              </>
            }
          />
        ))}
        {!wakes.length && !b.routines.length && (
          <p class="nil">Nothing yet. Ask for it: “every weekday at nine, tell me what merged”.</p>
        )}
      </Grp>
      {!cur && (
        <Grp t="Conversations">
          {talks.slice(0, all ? undefined : SHOWN).map((s) => (
            <Row
              key={s.id}
              lead={<Who bot={b.name} z={28} state={look(s)} />}
              t={talkTitle(s)}
              d={[
                talkPlace(s, b).replace(/^./, (c) => c.toUpperCase()),
                asks.some((d) => d.session === s.id) && "needs you",
                s.status === "failed" && "failed",
              ]
                .filter(Boolean)
                .join(", ")}
              href={talk(s.id)}
              right={<span class="t3">{ageShort(s.updated)}</span>}
            />
          ))}
          {talks.length > SHOWN && !all && (
            <div class="foot">
              <Btn s k="g" on={() => setAll(true)}>
                Show all {talks.length}
              </Btn>
            </div>
          )}
          {!talks.length && <p class="nil">None yet.</p>}
        </Grp>
      )}
      <Grp
        t="Talks in"
        r={
          <a class="btn sm g sq" href="#/settings/channels" aria-label="Channels" title="Channels">
            <I n="settings" z={15} />
          </a>
        }
      >
        {b.channels.map((c) => (
          <Row
            key={c.app + c.name}
            lead={<Pic n={c.error ? "warn" : "hash"} />}
            t={c.name}
            d={(APP[c.app] ?? c.app) + (c.error ? ", off: " + c.error : "")}
          />
        ))}
        <Row lead={<Pic n="home" />} t="Here" d="Always" />
      </Grp>
      <Grp t="How it works">
        {how
          .filter(([, v]) => v)
          .map(([k, v]) => (
            <Row key={k} t={k} right={<span class="botabout-v">{v}</span>} />
          ))}
        <details class="told">
          <summary>
            What it is told
            <I n="chev" z={14} />
          </summary>
          <pre>{b.text}</pre>
        </details>
      </Grp>
    </div>
  );
}
