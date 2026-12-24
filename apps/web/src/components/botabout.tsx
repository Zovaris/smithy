import { Button } from "@zovaris/sephiro/button";
import { IconButton } from "@zovaris/sephiro/icon-button";
import { Notice } from "@zovaris/sephiro/notice";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/icon-button.css";
import "@zovaris/sephiro/css/notice.css";
import type { ComponentChildren } from "preact";
import { lazy, Suspense } from "preact/compat";
import { useState } from "preact/hooks";
import { navigate } from "wouter-preact/use-hash-location";
import {
  botPath,
  cancelWake,
  comesBack,
  reloadBots,
  talkPlace,
  talkTitle,
  useBots,
  wakeWhen,
  type BotNow,
} from "../lib/bots";
import { fails } from "../lib/notify";
import { href } from "../lib/router";
import { ageShort } from "../lib/sesslist";
import { runTask, setSchedule } from "../lib/workflows";
import { G } from "./glyphs";
import { St, split } from "./ui";
import "./ledger.css";
import "./botabout.css";

const BotEditor = lazy(() => import("./boteditor"));
const SHOWN = 5;

const Part = ({
  title,
  n,
  act,
  children,
}: {
  title: string;
  n?: number;
  act?: ComponentChildren;
  children: ComponentChildren;
}) => (
  <section aria-label={title}>
    <h3 class="lg-h">
      {title}
      {!!n && <span class="n">{n}</span>}
      <span class="sp" />
      {act}
    </h3>
    {children}
  </section>
);

// BotAbout is what stands beside a conversation with a bot: what waits on you in its other ones, its
// routines, its conversations wherever they happen, where it answers and how it is set up.
export default function BotAbout({ b, cur = "" }: { b: BotNow; cur?: string }) {
  const { list } = useBots();
  const [all, setAll] = useState(false);
  const [edit, setEdit] = useState<import("./boteditor").Edit | null>(null);
  const asks = b.asks.filter((d) => d.session !== cur);
  const wakes = comesBack(b);
  const talks = b.talks.filter((s) => s.id !== cur);
  const act = (what: string, f: () => Promise<unknown>) => () => void f().then(reloadBots).catch(fails(what));
  const how: [string, string][] = [
    ["Runs on", [b.runs, b.effort].filter(Boolean).join(", ") || "the default model"],
    ["Merges", b.merges === "auto" ? "by itself, once the checks pass" : "after you say yes"],
    ["Skills", b.skills?.join(", ") ?? ""],
    ["File", b.ours ? "comes with smithy" : b.path],
  ];
  return (
    <div class="bot-about">
      {b.error && <Notice variant="danger">{b.error}</Notice>}
      {!!asks.length && (
        <Part title="Waiting on you" n={asks.length}>
          {asks.map((d) => (
            <a class="lg-r" href={href({ name: "session", id: d.session })}>
              <i class="mk need" />
              <span class="t">{split(d.question).title}</span>
            </a>
          ))}
        </Part>
      )}
      {!!wakes.length && (
        <Part title="Comes back" n={wakes.length}>
          {wakes.map((w) => (
            <div class="bot-rt">
              <a class="t" href={href({ name: "session", id: w.session })}>
                <b>{w.note}</b>
                <small>{wakeWhen(w)}</small>
              </a>
              <IconButton
                size="sm"
                icon={<G n="x" />}
                label={"Do not come back: " + w.note}
                title="Do not come back"
                onClick={act("Could not cancel it", () => cancelWake(w.session, w.id))}
              />
            </div>
          ))}
        </Part>
      )}
      <Part title="Routines" n={b.routines.length}>
        {b.routines.map((r) => (
          <div class={"bot-rt" + (r.enabled ? "" : " off")}>
            <span class="t">
              <b>{r.name}</b>
              <small>
                {r.enabled ? r.every : "paused"}
                {r.last && r.last.status !== "ok" ? " · last run " + r.last.status : ""}
              </small>
            </span>
            <IconButton
              size="sm"
              icon={<G n="play" />}
              label={"Run " + r.name + " now"}
              title="Run now"
              onClick={act("Could not run it", () => runTask(r.name))}
            />
            <Button
              size="sm"
              variant="quiet"
              onClick={act("Could not change it", () => setSchedule(r.name, !r.enabled))}
              aria-label={(r.enabled ? "Pause " : "Resume ") + r.name}
            >
              {r.enabled ? "Pause" : "Resume"}
            </Button>
          </div>
        ))}
        {!b.routines.length && <p class="lg-p">None. Ask for one: “every weekday at nine, tell me what merged”.</p>}
      </Part>
      <Part title="Conversations" n={talks.length}>
        {talks.slice(0, all ? undefined : SHOWN).map((s) => (
          <a class="lg-r" href={href({ name: "session", id: s.id })} title={talkTitle(s)}>
            <St s={b.asks.some((d) => d.session === s.id) ? "needs_you" : s.status} word="" />
            <span class="t">{talkTitle(s)}</span>
            <span class="c">{talkPlace(s, b)}</span>
            <span class="c">{ageShort(s.updated)}</span>
          </a>
        ))}
        {talks.length > SHOWN && !all && (
          <Button size="sm" variant="quiet" onClick={() => setAll(true)}>
            Show all {talks.length}
          </Button>
        )}
        {!talks.length && <p class="lg-p">{cur ? "Only this one." : "None yet."}</p>}
      </Part>
      <Part title="Answers in" act={<a href="#/settings/notify">Channels</a>}>
        {b.channels.map((c) => (
          <div class="lg-r">
            <span class="t">#{c.name}</span>
            <span class={"c" + (c.error ? " lg-w fail" : "")} title={c.error}>
              {c.app}
              {c.error ? ", off" : ""}
            </span>
          </div>
        ))}
        <div class="lg-r">
          <span class="t">Here</span>
          <span class="c">always</span>
        </div>
      </Part>
      <Part
        title="How it works"
        act={
          list?.editable && (
            <button type="button" onClick={() => void import("./boteditor").then((m) => setEdit(m.editOf(b)))}>
              Edit
            </button>
          )
        }
      >
        <dl>
          {how
            .filter(([, v]) => v)
            .map(([k, v]) => (
              <div>
                <dt>{k}</dt>
                <dd>{v}</dd>
              </div>
            ))}
        </dl>
        <details>
          <summary>What it is told</summary>
          <pre>{b.text}</pre>
        </details>
      </Part>
      {edit && (
        <Suspense fallback={null}>
          <BotEditor
            e={edit}
            open
            onClose={() => setEdit(null)}
            onSaved={(n) => (setEdit(null), n || navigate(botPath()))}
          />
        </Suspense>
      )}
    </div>
  );
}
