// Who a bot is: what it does next, where it answers, how it is set up, and its conversations.
import { lazy, Suspense } from "preact/compat";
import { useState } from "preact/hooks";
import { navigate } from "wouter-preact/use-hash-location";
import { split } from "../../components/ui";
import { Badge, Btn, Empty, Face, Grp, I, type Icon, Row, Switch } from "../../kit/kit";
import {
  botPath,
  type BotNow,
  cancelWake,
  comesBack,
  newTopic,
  reloadBots,
  talkPlace,
  talkTitle,
  useBots,
  wakeWhen,
} from "../../lib/bots";
import { fails, notify } from "../../lib/notify";
import { href } from "../../lib/router";
import { ageShort } from "../../lib/sesslist";
import type { Sess } from "../../lib/store";
import { usd } from "../../lib/stats";
import { runTask, setSchedule } from "../../lib/workflows";

const Editor = lazy(() => import("../../components/boteditor"));
const WEEK = 7 * 864e5;
export const Pic = ({ n }: { n: Icon }) => (
  <span class="ic s">
    <I n={n} z={16} />
  </span>
);
const to = (id: string) => href({ name: "session", id });

export function About({ b, s }: { b: BotNow; s: Sess }) {
  const { list } = useBots();
  const [edit, setEdit] = useState<import("../../components/boteditor").Edit | null>(null);
  const wakes = comesBack(b);
  const asks = b.asks.filter((d) => d.session !== s.id);
  const week = b.talks.filter((x) => Date.now() - Date.parse(x.active || x.updated) < WEEK);
  const spent = week.reduce((n, x) => n + (x.usage?.cost_usd ?? 0), 0);
  const next = wakes.length + b.routines.filter((r) => r.enabled).length;
  const act = (what: string, f: () => Promise<unknown>, ok = "") =>
    void f()
      .then(() => (ok && notify(ok), reloadBots()))
      .catch(fails(what));
  const how: [string, string][] = [
    ["Runs on", [b.runs, b.effort].filter(Boolean).join(", ") || "The default model"],
    ["Merges", b.merges === "auto" ? "By itself when green" : "After you say yes"],
    ["Skills", b.skills?.join(", ") ?? ""],
    ["Its file", b.ours ? "Comes with smithy" : b.path.split("/").slice(-2).join("/")],
  ];
  return (
    <>
      <div class="who2">
        <Face n={b.name} z={64} mood={b.state === "working" ? "busy" : b.state === "off" ? "off" : ""} />
        <div class="tx">
          <b>{b.name}</b>
          <span class="d">{b.about}</span>
        </div>
        {list?.editable && (
          <Btn s i="edit" on={() => void import("../../components/boteditor").then((m) => setEdit(m.editOf(b)))}>
            Edit
          </Btn>
        )}
      </div>
      {b.error && (
        <p class="bs-bad" role="alert">
          <I n="warn" z={15} />
          {b.error}
        </p>
      )}
      <div class="nums">
        <span>
          <b>{next}</b>coming up
        </span>
        <span>
          <b>{week.length}</b>
          {week.length === 1 ? "talk" : "talks"} this week
        </span>
        <span>
          <b>{usd(spent)}</b>this week
        </span>
      </div>
      {!!asks.length && (
        <Grp t="Needs you">
          {asks.map((d) => (
            <Row
              key={d.id}
              lead={<Pic n="chat" />}
              t={split(d.question).title}
              d={talkTitle(b.talks.find((x) => x.id === d.session)!)}
              href={to(d.session)}
            />
          ))}
        </Grp>
      )}
      <Grp t="Next">
        {wakes.map((w) => (
          <Row
            key={w.id}
            lead={<Pic n="clock" />}
            t={w.note}
            d={`Comes back ${wakeWhen(w)}`}
            href={w.session === s.id ? undefined : to(w.session)}
            right={
              <Btn
                s
                k="g"
                i="x"
                label={"Do not come back: " + w.note}
                on={() =>
                  act("Could not cancel it", () => cancelWake(w.session, w.id), "It will not come back for that")
                }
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
              (r.last && r.last.status !== "ok"
                ? `, the last run ${r.last.status === "failed" ? "failed" : "was " + r.last.status}`
                : "")
            }
            right={
              <>
                <Btn
                  s
                  k="g"
                  i="play"
                  label={`Run ${r.name} now`}
                  on={() => act("Could not run it", () => runTask(r.name), `${r.name} started`)}
                />
                <Switch
                  on={r.enabled}
                  label={r.name}
                  set={(on) => act("Could not change it", () => setSchedule(r.name, on))}
                />
              </>
            }
          />
        ))}
        {!wakes.length && !b.routines.length && (
          <p class="nil">Nothing yet. Ask for it: every weekday at nine, tell me what merged.</p>
        )}
      </Grp>
      <Grp t="Talks in" r={<Btn s k="g" i="plus" label="Channels" on={() => (location.hash = "#/settings/notify")} />}>
        {b.channels.map((c) => (
          <Row
            key={c.app + c.name}
            lead={<Pic n="chat" />}
            t={"#" + c.name}
            d={c.error || c.app[0].toUpperCase() + c.app.slice(1)}
            right={c.error ? <Badge k="fail">off</Badge> : undefined}
          />
        ))}
        <Row lead={<Pic n="home" />} t="Here" d="Always" />
      </Grp>
      <Grp t="How it works">
        {how
          .filter(([, v]) => v)
          .map(([k, v]) => (
            <Row
              key={k}
              t={k}
              right={
                <span class="bs-v" title={k === "Its file" ? b.path : v}>
                  {v}
                </span>
              }
            />
          ))}
        <details class="told">
          <summary>
            What it is told
            <I n="chev" z={14} />
          </summary>
          <p>{b.text}</p>
        </details>
      </Grp>
      {edit && (
        <Suspense fallback={null}>
          <Editor
            e={edit}
            open
            onClose={() => setEdit(null)}
            onSaved={(n) => (setEdit(null), n || navigate(botPath()))}
          />
        </Suspense>
      )}
    </>
  );
}

const icon = (s: Sess): Icon =>
  s.parent ? "bot" : s.routine ? "clock" : s.channel && s.channel !== "web" ? "chat" : "home";
export function Talks({ b, cur }: { b: BotNow; cur: string }) {
  const [all, setAll] = useState(false);
  const asks = (x: Sess) => b.asks.some((d) => d.session === x.id);
  const now = b.talks.filter((x) => asks(x) || x.status === "working" || x.id === cur);
  const old = b.talks.filter((x) => !now.includes(x));
  const row = (x: Sess) => (
    <Row
      key={x.id}
      cls={x.id === cur ? "cur" : ""}
      lead={<Pic n={icon(x)} />}
      t={talkTitle(x)}
      d={talkPlace(x, b).replace(/^./, (c) => c.toUpperCase())}
      href={to(x.id)}
      right={
        asks(x) ? (
          <Badge k="wait">needs you</Badge>
        ) : (
          <span class="t3">{x.status === "working" ? "now" : ageShort(x.updated)}</span>
        )
      }
    />
  );
  return (
    <>
      <Grp
        t="Open"
        r={
          <Btn s k="g" i="plus" on={() => (location.hash = "#" + newTopic(b.name))}>
            New topic
          </Btn>
        }
      >
        {now.map(row)}
      </Grp>
      {old.length ? (
        <Grp t="Earlier">
          {old.slice(0, all ? undefined : 12).map(row)}
          {old.length > 12 && !all && (
            <Btn s k="g" on={() => setAll(true)}>
              Show all {old.length}
            </Btn>
          )}
        </Grp>
      ) : (
        !now.length && (
          <Empty i="chat" t="No talks yet" d="Every conversation with it shows here, wherever it happens." />
        )
      )}
    </>
  );
}
