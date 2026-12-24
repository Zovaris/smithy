import { AlertDialog } from "@zovaris/sephiro/alert-dialog";
import { Button } from "@zovaris/sephiro/button";
import { Drawer } from "@zovaris/sephiro/drawer";
import { Field } from "@zovaris/sephiro/field";
import { Notice } from "@zovaris/sephiro/notice";
import { Select } from "@zovaris/sephiro/select";
import { TextField } from "@zovaris/sephiro/text-field";
import { Textarea } from "@zovaris/sephiro/textarea";
import "@zovaris/sephiro/css/alert-dialog.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/dialog.css";
import "@zovaris/sephiro/css/drawer.css";
import "@zovaris/sephiro/css/field.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/select.css";
import "@zovaris/sephiro/css/text-field.css";
import "@zovaris/sephiro/css/textarea.css";
import { useState } from "preact/hooks";
import { BOT_NAME, newBotEdit, places, removeBotFile, saveBotFile, setBots, useBots, type NewBot } from "../lib/bots";
import type { BotInfo } from "../lib/api.gen";
import "./boteditor.css";

const err = (x: unknown) => String((x as Error)?.message ?? x);
/** Edit is the file being written, own whether it can be deleted; "new" is a bot there is not yet. */
export type Edit = { name: string; text: string; own: boolean } | "new";
export const newBot: Edit = "new";
export const editOf = (b: BotInfo): Edit => ({ name: b.name, text: b.text, own: !b.ours });

const APP: Record<string, string> = { discord: "Discord", slack: "Slack", telegram: "Telegram" };
const MERGES = [
  { value: "", label: "As smithy is set" },
  { value: "auto", label: "By itself, once the checks pass" },
  { value: "manual", label: "After you say yes" },
];

type Props = { open: boolean; onClose: () => void; onSaved: (name: string) => void };

// BotEditor creates a bot, or writes and deletes the file of one there is.
export default function BotEditor({ e, ...p }: Props & { e: Edit }) {
  return e === "new" ? <Create {...p} /> : <EditFile e={e} {...p} />;
}

// Create asks what a new bot is for and where it answers. The rest of its file is under Edit afterwards.
function Create({ open, onClose, onSaved }: Props) {
  const { free, apps } = places(useBots().list?.bots ?? []);
  const [f, setF] = useState<NewBot>({
    name: "",
    about: "",
    told: "",
    merges: "",
    at: "",
    app: apps[0] ?? "",
    channel: "",
  });
  const [bad, setBad] = useState("");
  const [said, setSaid] = useState("");
  const [busy, setBusy] = useState(false);
  const set = (x: Partial<NewBot>) => setF({ ...f, ...x });
  const named = BOT_NAME.test(f.name);
  const ready = named && !!f.told.trim() && (f.at !== "+" || !!f.channel.trim());
  const save = () => {
    setBusy(true);
    setBad("");
    saveBotFile(f.name, newBotEdit(f))
      .then(
        (l) => {
          setBots(l);
          // It has its channel when it is listed with one; else what is missing stays in view.
          if (!l.said || l.bots.some((b) => b.name === f.name && b.channels.length)) onSaved(f.name);
          else setSaid(l.said);
        },
        (x) => setBad(err(x)),
      )
      .finally(() => setBusy(false));
  };
  return (
    <Drawer
      open={open}
      onClose={() => (said ? onSaved(f.name) : onClose())}
      side="right"
      size="md"
      title="New bot"
      description="You can also ask any bot in a chat for a new one."
      footer={
        <span class="btns">
          {said ? (
            <Button variant="primary" onClick={() => onSaved(f.name)}>
              Open it
            </Button>
          ) : (
            <>
              <Button variant="primary" disabled={busy || !ready} onClick={save}>
                {busy ? "Creating…" : "Create bot"}
              </Button>
              <Button variant="quiet" onClick={onClose}>
                Cancel
              </Button>
            </>
          )}
        </span>
      }
    >
      {said ? (
        <Notice variant="warning">{said}</Notice>
      ) : (
        <div class="bot-form">
          <TextField
            label="Name"
            placeholder="reviewer"
            value={f.name}
            message={f.name && !named ? "Up to 32 lowercase letters, digits, - and _." : undefined}
            messageType="error"
            onInput={(x) => set({ name: x.currentTarget.value })}
          />
          <TextField
            label="What it is for"
            placeholder="Reviews the pull requests people paste here"
            value={f.about}
            onInput={(x) => set({ about: x.currentTarget.value })}
          />
          <Field label="What it does" htmlFor="bot-told">
            <Textarea
              id="bot-told"
              rows={9}
              placeholder="What it does when somebody writes, how it answers, and what it never does."
              value={f.told}
              onInput={(x) => set({ told: x.currentTarget.value })}
            />
          </Field>
          <Field
            label="Where it answers"
            htmlFor="bot-at"
            description={
              !apps.length
                ? "Connect Discord, Slack or Telegram in Settings to give it a channel."
                : f.at && f.at !== "+"
                  ? "smithy answers there now. This bot takes its place."
                  : "A channel has one bot."
            }
          >
            <Select
              id="bot-at"
              ariaLabel="Where it answers"
              value={f.at}
              onValueChange={(at) => set({ at })}
              options={[
                { value: "", label: "Only here" },
                ...free.map((c) => ({ value: c, label: "Here and in #" + c })),
                ...(apps.length ? [{ value: "+", label: "Here and in a new channel" }] : []),
              ]}
            />
          </Field>
          {f.at === "+" && (
            <div class="bot-new">
              <TextField
                label="New channel"
                placeholder="reviews"
                value={f.channel}
                onInput={(x) => set({ channel: x.currentTarget.value })}
              />
              <Field label="On" htmlFor="bot-app">
                <Select
                  id="bot-app"
                  ariaLabel="App"
                  value={f.app}
                  onValueChange={(app) => set({ app })}
                  options={apps.map((a) => ({ value: a, label: APP[a] ?? a }))}
                />
              </Field>
            </div>
          )}
          <Field label="Merges what it builds" htmlFor="bot-merges">
            <Select
              id="bot-merges"
              ariaLabel="Merges what it builds"
              value={f.merges}
              onValueChange={(v) => set({ merges: v as NewBot["merges"] })}
              options={MERGES}
            />
          </Field>
          {bad && <Notice variant="danger">{bad}</Notice>}
        </div>
      )}
    </Drawer>
  );
}

// EditFile writes the whole file of a bot, and deletes it.
function EditFile({ e, open, onClose, onSaved }: Props & { e: Exclude<Edit, "new"> }) {
  const [text, setText] = useState(e.text);
  const [bad, setBad] = useState("");
  const [busy, setBusy] = useState(false);
  const [drop, setDrop] = useState(false);
  const save = () => {
    setBusy(true);
    saveBotFile(e.name, { text, was: e.text })
      .then(
        (l) => (setBots(l), onSaved(e.name)),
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
      title={"Edit " + e.name}
      description="New conversations use what you save. The ones that are open keep what they started with."
      footer={
        <span class="btns">
          <Button variant="primary" disabled={busy || text === e.text} onClick={save}>
            Save
          </Button>
          <Button variant="quiet" onClick={onClose}>
            Cancel
          </Button>
          <span class="sp" />
          {e.own && (
            <Button variant="quiet" onClick={() => setDrop(true)}>
              Delete its file
            </Button>
          )}
        </span>
      }
    >
      <div class="bot-form">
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
      <AlertDialog
        open={drop}
        onClose={() => setDrop(false)}
        title={"Delete the file of " + e.name + "?"}
        description="A bot that comes with smithy goes back to its own instructions; any other is gone. Its conversations stay."
        confirmLabel="Delete"
        cancelLabel="Keep"
        tone="danger"
        onConfirm={() => (
          setDrop(false),
          removeBotFile(e.name).then(
            (l) => (setBots(l), onSaved(l.bots.some((b) => b.name === e.name) ? e.name : "")),
            (x) => setBad(err(x)),
          )
        )}
      />
    </Drawer>
  );
}
