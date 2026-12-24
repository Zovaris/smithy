// A command the agent proposes (a ```bash run fence). Nothing runs until you press Run; it runs in the
// session's folder and its result goes back to the agent.
import { useState } from "preact/hooks";
import { Btn } from "../kit/kit";
import { copyText } from "../lib/copy";
import { notifyError } from "../lib/notify";
import { runSuggestion } from "../lib/suggest";
import "./runblock.css";

export default function RunBlock({ sid, code }: { sid: string; code: string }) {
  const [cmd, setCmd] = useState(code);
  const [edit, setEdit] = useState(false);
  const [gone, setGone] = useState(false);
  const [state, setState] = useState<"" | "busy" | "sent">("");
  if (gone) return null;
  const run = () => {
    if (!cmd.trim() || state === "busy") return;
    setState("busy");
    runSuggestion(sid, cmd).then(
      () => (setState("sent"), setEdit(false)),
      (e) => (setState(""), void notifyError("Could not run it", e)),
    );
  };
  return (
    <div class="cmd" role="group" aria-label={"Suggested command: " + cmd}>
      {edit ? (
        <textarea
          class="inp runb"
          aria-label="Edit the command"
          ref={(e) => void (e && document.activeElement !== e && !e.dataset.on && ((e.dataset.on = "1"), e.focus()))}
          rows={Math.min(8, cmd.split("\n").length)}
          value={cmd}
          onInput={(e) => setCmd(e.currentTarget.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) (e.preventDefault(), run());
            else if (e.key === "Escape") (e.preventDefault(), e.stopPropagation(), setEdit(false));
          }}
        />
      ) : (
        <code class="runb-c">{cmd}</code>
      )}
      <div>
        {state === "sent" ? (
          <span class="runb-s" role="status">
            Sent. The result goes to the agent
          </span>
        ) : (
          <Btn s k="p" i="play" load={state === "busy"} off={!cmd.trim()} on={run}>
            Run
          </Btn>
        )}
        <Btn s k="g" i={edit ? "check" : "edit"} label={edit ? "Done" : "Edit"} on={() => setEdit(!edit)} />
        <Btn s k="g" i="copy" label="Copy" on={() => copyText(cmd)} />
        <Btn s k="g" i="x" label="Dismiss" on={() => setGone(true)} />
      </div>
    </div>
  );
}
