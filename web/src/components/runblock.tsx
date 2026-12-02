// RunBlock is a command the agent proposed in a ```bash run fence: an ordinary code block with a
// Run action next to Copy, and Edit / Dismiss on hover or focus. Nothing runs until the user
// presses Run; the daemon runs it in the session folder, the run lands in the transcript and its
// result goes back to the agent as a message.
import { useState } from "preact/hooks";
import { CodeBlock } from "@zovaris/sephiro/code-block";
import { IconButton } from "@zovaris/sephiro/icon-button";
import { Icon } from "@zovaris/sephiro/icon";
import "@zovaris/sephiro/css/code-block.css";
import "@zovaris/sephiro/css/icon-button.css";
import "@zovaris/sephiro/css/icon.css";
import { runSuggestion } from "../lib/suggest";
import "./runblock.css";

const Play = () => (
  <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true"><path d="M7 4.5v15l12-7.5z" fill="currentColor" /></svg>
);

export default function RunBlock({ sid, code }: { sid: string; code: string }) {
  const [cmd, setCmd] = useState(code);
  const [edit, setEdit] = useState(false);
  const [gone, setGone] = useState(false);
  const [state, setState] = useState<"" | "busy" | "sent" | string>("");
  if (gone) return null;
  const run = async () => {
    setState("busy");
    try {
      await runSuggestion(sid, cmd);
      setState("sent");
      setEdit(false);
    } catch (e) {
      setState((e as Error).message);
    }
  };
  return (
    <div class="runb">
      {edit ? (
        <textarea class="runb-edit" aria-label="Edit the command" value={cmd} rows={Math.min(8, cmd.split("\n").length + 1)}
          onInput={(e) => setCmd((e.target as HTMLTextAreaElement).value)}
          onKeyDown={(e) => { if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) { e.preventDefault(); void run(); } }} />
      ) : (
        <CodeBlock code={cmd} language="bash" wrap />
      )}
      <div class="runb-acts">
        <IconButton className="runb-hover" size="sm" variant="ghost" icon={<Icon name="pen" />} label="Edit" aria-pressed={edit} onClick={() => setEdit(!edit)} />
        <IconButton className="runb-hover" size="sm" variant="ghost" icon={<Icon name="x" />} label="Dismiss" onClick={() => setGone(true)} />
        <IconButton size="sm" variant="ghost" icon={<Play />} label="Run" loading={state === "busy"} disabled={!cmd.trim() || state === "busy"} onClick={run} />
      </div>
      {state && state !== "busy" && (
        <p class="runb-note t3" role="status">{state === "sent" ? "Running; the result goes back to the agent." : state}</p>
      )}
    </div>
  );
}
