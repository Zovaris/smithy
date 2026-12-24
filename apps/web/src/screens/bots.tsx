import { AlertDialog } from "@zovaris/sephiro/alert-dialog";
import { Badge } from "@zovaris/sephiro/badge";
import { Button } from "@zovaris/sephiro/button";
import { Drawer } from "@zovaris/sephiro/drawer";
import { Notice } from "@zovaris/sephiro/notice";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import { TextField } from "@zovaris/sephiro/text-field";
import { Textarea } from "@zovaris/sephiro/textarea";
import "@zovaris/sephiro/css/alert-dialog.css";
import "@zovaris/sephiro/css/badge.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/dialog.css";
import "@zovaris/sephiro/css/drawer.css";
import "@zovaris/sephiro/css/field.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/section-header.css";
import "@zovaris/sephiro/css/text-field.css";
import "@zovaris/sephiro/css/textarea.css";
import { useEffect, useState } from "preact/hooks";
import { navigate, useHashLocation } from "wouter-preact/use-hash-location";
import AskPanel from "../components/askpanel";
import { Face, facesOf } from "../components/face";
import { Loading } from "../components/loading";
import { PageHead } from "../components/pagehead";
import { St } from "../components/ui";
import type { BotInfo, BotList } from "../lib/api.gen";
import {
  BOT_NAME,
  botAt,
  botFacts,
  botPath,
  botState,
  loadBots,
  NEW_BOT_FILE,
  removeBotFile,
  saveBotFile,
} from "../lib/bots";
import { useLive, watch } from "../lib/live";
import { href } from "../lib/router";
import { ageShort } from "../lib/sesslist";
import { open, sessions } from "../lib/store";
import { runTask, setSchedule } from "../lib/workflows";
import "./sessions.css";
import "./bots.css";

const err = (x: unknown) => String((x as Error)?.message ?? x);
const RUN: Record<string, string> = { ok: "ok", failed: "failed", skipped: "skipped" };
type Edit = { name: string; text: string; was: string; isNew: boolean };

// Bots is who answers in your chat channels: the list at #/bots, and at #/bots/<name> one bot with what
// waits on you, its conversations, its routines and the file that makes it what it is.
export default function Bots() {
  const l = useLive();
  const loc = useHashLocation()[0];
  const name = botAt(loc);
  const [list, setList] = useState<BotList | null>(null);
  const [lost, setLost] = useState("");
  const [edit, setEdit] = useState<Edit | null>(null);
  const [shown, setShown] = useState(false);
  const read = () =>
    loadBots().then(
      (x) => (setList(x), setLost("")),
      (e) => setLost(err(e)),
    );
  // Any session or question that moves may be a bot's.
  const live = sessions(l.store);
  const stamp =
    open(l.store).length + ":" + live.length + ":" + live.map((s) => s.updated).reduce((a, b) => (a > b ? a : b), "");
  useEffect(() => {
    const t = setTimeout(read, list ? 300 : 0);
    return () => clearTimeout(t);
  }, [stamp]);
  useEffect(() => watch("workflows", read), []);
  useEffect(() => setShown(false), [loc]);
  const start = (e: Edit) => (setEdit(e), setShown(true));
  const faces = facesOf(list?.bots ?? []);
  const bot = list?.bots.find((b) => b.name === name);
  const waiting = list?.bots.reduce((n, b) => n + b.waiting.length, 0) ?? 0;
  return (
    <section class="page bots-page" aria-label="Bots">
      <PageHead
        title="Bots"
        sub={
          waiting
            ? `${waiting} ${waiting === 1 ? "question waits" : "questions wait"} on you.`
            : "Who answers in your chat channels, and what each one is doing."
        }
        onReload={read}
      >
        {list?.editable && !bot && (
          <Button
            variant="primary"
            size="sm"
            onClick={() => start({ name: "", text: NEW_BOT_FILE, was: "", isNew: true })}
          >
            New bot
          </Button>
        )}
        {list?.editable && bot && (
          <Button size="sm" onClick={() => start({ name: bot.name, text: bot.text, was: bot.text, isNew: false })}>
            Edit
          </Button>
        )}
      </PageHead>
      {lost && <Notice variant="danger">Could not read the bots: {lost}</Notice>}
      {!list && !lost && <Loading page={false} label="Reading the bots" />}
      {list && name && !bot && (
        <p class="hint">
          There is no bot {name}. <a href={"#" + botPath()}>See all of them</a>.
        </p>
      )}
      {list && !name && (
        <div class="bot-list">
          {list.bots.map((b) => (
            <Row b={b} face={faces.get(b.name)} />
          ))}
        </div>
      )}
      {bot && (
        <One
          b={bot}
          face={faces.get(bot.name)}
          key={bot.name}
          editable={!!list?.editable}
          onList={setList}
          onRead={read}
        />
      )}
      {edit && (
        <Editor
          key={edit.name + edit.was}
          e={edit}
          open={shown}
          onClose={() => setShown(false)}
          onSaved={(x, n) => (setList(x), setShown(false), navigate(botPath(n)))}
        />
      )}
    </section>
  );
}

function Row({ b, face }: { b: BotInfo; face?: string }) {
  const st = botState(b);
  const last = b.sessions[0];
  return (
    <a class="bot-row" href={"#" + botPath(b.name)}>
      <Face face={face} size={44} busy={b.state === "working"} />
      <span class="bot-t">
        <strong>{b.name}</strong>
        <span class="t3">{b.error || b.about}</span>
      </span>
      <span class="bot-m">
        <St s={st.s} word={st.word} />
        <span class="t3">
          {botFacts(b).join(" · ")}
          {last ? " · " + ageShort(last.updated) : ""}
        </span>
      </span>
    </a>
  );
}

function One({
  b,
  face,
  editable,
  onList,
  onRead,
}: {
  b: BotInfo;
  face?: string;
  editable: boolean;
  onList: (l: BotList) => void;
  onRead: () => void;
}) {
  const l = useLive();
  const [bad, setBad] = useState("");
  const [drop, setDrop] = useState(false);
  const st = botState(b);
  const asks = open(l.store).filter((d) => b.waiting.some((w) => w.id === d.id));
  const act = (f: () => Promise<unknown>) =>
    f().then(
      () => (setBad(""), onRead()),
      (x) => setBad(err(x)),
    );
  const facts: [string, string][] = [
    ["Answers in", b.channels.map((c) => c.name + (c.error ? " (off: " + c.error + ")" : ` on ${c.app}`)).join(", ")],
    ["Runs on", [b.runs, b.effort].filter(Boolean).join(", ") || "the default model"],
    ["Merges", b.merges === "auto" ? "by itself, once the checks pass" : "after you say yes"],
    ["Skills", b.skills?.join(", ") ?? ""],
    ["File", b.ours ? "comes with smithy" : b.path],
  ];
  return (
    <>
      <a class="t3 bot-back" href={"#" + botPath()}>
        ← All bots
      </a>
      <div class="bot-head">
        <Face face={face} size={72} busy={b.state === "working"} />
        <div>
          <h2>{b.name}</h2>
          <p class="t3">{b.about}</p>
        </div>
        <St s={st.s} word={st.word} />
      </div>
      {b.error && <Notice variant="danger">{b.error}</Notice>}
      {bad && <Notice variant="danger">{bad}</Notice>}
      {!!asks.length && (
        <div class="bot-asks">
          <SectionHeader as="h3" title="Waiting on you" />
          {asks.map((d) => (
            <AskPanel d={d} solo />
          ))}
        </div>
      )}
      <div>
        <SectionHeader as="h3" title="Conversations" />
        {b.sessions.length ? (
          <div class="card">
            {b.sessions.map((s) => (
              <a class="kv bot-kv" href={href({ name: "session", id: s.id })}>
                <St s={asks.some((d) => d.session === s.id) ? "needs_you" : (s.status as "done")} />
                <span class="bot-l">{s.title}</span>
                {s.routine && <Badge>{s.routine}</Badge>}
                <span class="t3">{ageShort(s.updated)}</span>
              </a>
            ))}
          </div>
        ) : (
          <p class="hint">
            None yet. {b.channels.length ? "Write to it in its channel." : "Name it in a chat channel first."}
          </p>
        )}
      </div>
      <div>
        <SectionHeader as="h3" title="Routines" />
        {b.routines.length ? (
          <div class="card">
            {b.routines.map((r) => (
              <div class="kv bot-kv">
                <Badge variant={r.enabled ? "success" : undefined}>{r.enabled ? "on" : "paused"}</Badge>
                <span class="bot-l">
                  {r.name} <span class="t3">{r.every}</span>
                </span>
                {r.last && <span class="t3">last run {RUN[r.last.status] ?? r.last.status}</span>}
                <span class="btns">
                  <Button size="sm" onClick={() => act(() => runTask(r.name))}>
                    Run now
                  </Button>
                  <Button size="sm" variant="quiet" onClick={() => act(() => setSchedule(r.name, !r.enabled))}>
                    {r.enabled ? "Pause" : "Resume"}
                  </Button>
                </span>
              </div>
            ))}
          </div>
        ) : (
          <p class="hint">
            None. Ask it in the chat for something regular, such as “every weekday at nine, tell me what merged”.
          </p>
        )}
      </div>
      <div>
        <SectionHeader as="h3" title="Settings" />
        <dl class="card bot-facts">
          {facts
            .filter(([, v]) => v)
            .map(([k, v]) => (
              <div class="kv">
                <dt class="t3">{k}</dt>
                <dd>{v}</dd>
              </div>
            ))}
        </dl>
        <p class="hint">
          Channels are in <a href="#/settings">Settings</a>, Notifications.
        </p>
      </div>
      <div>
        <SectionHeader as="h3" title="What it is told" />
        <pre class="card bot-text">{b.text}</pre>
        {editable && !b.ours && (
          <Button size="sm" variant="quiet" onClick={() => setDrop(true)}>
            Delete its file
          </Button>
        )}
      </div>
      <AlertDialog
        open={drop}
        onClose={() => setDrop(false)}
        title={"Delete the file of " + b.name + "?"}
        description="A bot that comes with smithy goes back to its own instructions; any other is gone. Its conversations stay."
        confirmLabel="Delete"
        cancelLabel="Keep"
        tone="danger"
        onConfirm={() =>
          (setDrop(false), removeBotFile(b.name)).then(
            (x) => (onList(x), x.bots.some((o) => o.name === b.name) || navigate(botPath())),
            (x) => setBad(err(x)),
          )
        }
      />
    </>
  );
}

function Editor({
  e,
  open,
  onClose,
  onSaved,
}: {
  e: Edit;
  open: boolean;
  onClose: () => void;
  onSaved: (l: BotList, name: string) => void;
}) {
  const [name, setName] = useState(e.name);
  const [text, setText] = useState(e.text);
  const [bad, setBad] = useState("");
  const [busy, setBusy] = useState(false);
  const named = !e.isNew || BOT_NAME.test(name);
  const save = () => {
    setBusy(true);
    saveBotFile(name, { text, was: e.was })
      .then(
        (l) => onSaved(l, name),
        (x) => setBad(err(x)),
      )
      .finally(() => setBusy(false));
  };
  return (
    <Drawer
      open={open}
      onClose={onClose}
      side="right"
      size="md"
      title={e.isNew ? "New bot" : "Edit " + e.name}
      description="New conversations use what you save. The ones that are open keep what they started with."
      footer={
        <span class="btns">
          <Button variant="primary" disabled={busy || !named || text === e.was} onClick={save}>
            Save
          </Button>
          <Button variant="quiet" onClick={onClose}>
            Cancel
          </Button>
        </span>
      }
    >
      <div class="bot-form">
        {e.isNew && (
          <TextField
            label="Name"
            hint="Lowercase letters, digits, - and _. A channel names it to have it answer there."
            value={name}
            message={name && !named ? "Up to 32 lowercase letters, digits, - and _." : undefined}
            messageType="error"
            onInput={(x) => setName(x.currentTarget.value)}
          />
        )}
        <label class="bot-file">
          Its file
          <Textarea rows={24} value={text} spellcheck={false} onInput={(x) => setText(x.currentTarget.value)} />
        </label>
        <p class="hint">
          Between the two lines of dashes: about, model or role, effort, skills, face and autonomy (auto merges by
          itself, manual asks you). Below them, what it is told.
        </p>
        {bad && <Notice variant="danger">{bad}</Notice>}
      </div>
    </Drawer>
  );
}
