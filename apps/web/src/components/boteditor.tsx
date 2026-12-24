import { AlertDialog } from "@zovaris/sephiro/alert-dialog";
import { Button } from "@zovaris/sephiro/button";
import { Drawer } from "@zovaris/sephiro/drawer";
import { Notice } from "@zovaris/sephiro/notice";
import { TextField } from "@zovaris/sephiro/text-field";
import { Textarea } from "@zovaris/sephiro/textarea";
import "@zovaris/sephiro/css/alert-dialog.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/dialog.css";
import "@zovaris/sephiro/css/drawer.css";
import "@zovaris/sephiro/css/field.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/text-field.css";
import "@zovaris/sephiro/css/textarea.css";
import { useState } from "preact/hooks";
import { BOT_NAME, NEW_BOT_FILE, removeBotFile, saveBotFile, setBots } from "../lib/bots";
import type { BotInfo } from "../lib/api.gen";
import "./boteditor.css";

const err = (x: unknown) => String((x as Error)?.message ?? x);
/** Edit is the file being written: was is what it said when it was opened, own whether it can be deleted. */
export type Edit = { name: string; text: string; was: string; isNew: boolean; own: boolean };
export const newBot: Edit = { name: "", text: NEW_BOT_FILE, was: "", isNew: true, own: false };
export const editOf = (b: BotInfo): Edit => ({ name: b.name, text: b.text, was: b.text, isNew: false, own: !b.ours });

// BotEditor writes a bot's file, a new one or the one it has, and deletes it.
export default function BotEditor({
  e,
  open,
  onClose,
  onSaved,
}: {
  e: Edit;
  open: boolean;
  onClose: () => void;
  onSaved: (name: string) => void;
}) {
  const [name, setName] = useState(e.name);
  const [text, setText] = useState(e.text);
  const [bad, setBad] = useState("");
  const [busy, setBusy] = useState(false);
  const [drop, setDrop] = useState(false);
  const named = !e.isNew || BOT_NAME.test(name);
  const save = () => {
    setBusy(true);
    saveBotFile(name, { text, was: e.was })
      .then(
        (l) => (setBots(l), onSaved(name)),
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
