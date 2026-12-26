// The prompt the refine skill ends with: copy it, or start a new session with it.
import { useState } from "preact/hooks";
import { Btn, I } from "../../kit/kit";
import { copyText } from "../../lib/copy";
import { startSession } from "../../lib/live";
import { notifyError } from "../../lib/notify";
import { refined } from "../../lib/refine";
import { go } from "../../lib/router";
import type { Item, Sess } from "../../lib/store";

export default function Refined({ s, items = [] }: { s: Sess; items?: Item[] }) {
  const text = s.status === "working" ? "" : refined(items);
  const [busy, setBusy] = useState(false);
  if (!text) return null;
  const open = () => {
    setBusy(true);
    startSession({ agent: s.agent, model: s.model ?? "", effort: s.effort, dir: s.dir, message: text }).then(
      (n) => go({ name: "session", id: n.id }),
      (e) => (setBusy(false), void notifyError("Could not start the session", e)),
    );
  };
  return (
    <div class="did" role="group" aria-label="Refined prompt">
      <I n="spark" z={15} />
      The refined prompt is ready
      <Btn s i="plus" load={busy} on={open}>
        New session with it
      </Btn>
      <Btn s k="g" i="copy" label="Copy the refined prompt" on={() => copyText(text)} />
    </div>
  );
}
