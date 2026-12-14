// RunBlock is a command the agent proposed in a ```bash run fence: a code block in the chat's
// shell look with Copy and Run, and Edit / Dismiss on hover or focus. Nothing runs until the user
// presses Run; the daemon runs it in the session folder, the run lands in the transcript and its
// result goes back to the agent as a message. It reuses the shell block's styles and the
// first-load IconButton, so it adds no chunk names to the first load's preload map (ADR 0011).
import { useState } from "preact/hooks";
import { IconButton } from "@zovaris/sephiro/icon-button";
import { runSuggestion } from "../lib/suggest";
import "../features/chat/shellblock.css";
import { fails } from "../lib/notify";

const G = ({ d, fill }: { d: string; fill?: boolean }) => (
  <svg
    viewBox="0 0 24 24"
    width="16"
    height="16"
    aria-hidden="true"
    fill={fill ? "currentColor" : "none"}
    stroke={fill ? "none" : "currentColor"}
    stroke-width="1.5"
  >
    <path d={d} />
  </svg>
);

export default function RunBlock({ sid, code }: { sid: string; code: string }) {
  const [cmd, setCmd] = useState(code);
  const [edit, setEdit] = useState(false);
  const [gone, setGone] = useState(false);
  const [copied, setCopied] = useState(false);
  const [state, setState] = useState("");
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
  const copy = () =>
    navigator.clipboard?.writeText(cmd).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    }, fails("Could not copy"));
  return (
    <div class="shell runb" role="group" aria-label={"Suggested command: " + cmd}>
      <header>
        <span class="c t3">bash</span>
        <span class="sp" />
        <IconButton
          className="runb-hover"
          size="sm"
          variant="ghost"
          icon={<G d="M12 20h9M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z" />}
          label="Edit"
          aria-pressed={edit}
          onClick={() => setEdit(!edit)}
        />
        <IconButton
          className="runb-hover"
          size="sm"
          variant="ghost"
          icon={<G d="M18 6 6 18M6 6l12 12" />}
          label="Dismiss"
          onClick={() => setGone(true)}
        />
        <IconButton
          size="sm"
          variant="ghost"
          icon={<G d={copied ? "m5 12 5 5 9-10" : "M9 9h11v11H9zM5 15H4V4h11v1"} />}
          label={copied ? "Copied" : "Copy"}
          onClick={copy}
        />
        <IconButton
          size="sm"
          variant="ghost"
          icon={<G d="M7 4.5v15l12-7.5z" fill />}
          label="Run"
          loading={state === "busy"}
          disabled={!cmd.trim() || state === "busy"}
          onClick={run}
        />
      </header>
      {edit ? (
        <textarea
          class="runb-edit"
          aria-label="Edit the command"
          value={cmd}
          rows={Math.min(8, cmd.split("\n").length + 1)}
          onInput={(e) => setCmd((e.target as HTMLTextAreaElement).value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
              e.preventDefault();
              void run();
            }
          }}
        />
      ) : (
        <pre class="out runb-code">{cmd}</pre>
      )}
      {state && state !== "busy" && (
        <p class="runb-note t3" role="status">
          {state === "sent" ? "Running; the result goes back to the agent." : state}
        </p>
      )}
    </div>
  );
}
