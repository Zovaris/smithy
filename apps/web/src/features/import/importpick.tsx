// /import: pick a session another harness left on this machine, choose the agent that continues it,
// and it opens as a smithy session. Its own chunk, mounted on first use (the first load does not grow).
import { render } from "preact";
import { useEffect, useState } from "preact/hooks";
import { Dialog } from "@zovaris/sephiro/dialog";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import { Select } from "@zovaris/sephiro/select";
import "@zovaris/sephiro/css/dialog.css";
import "@zovaris/sephiro/css/section-header.css";
import "@zovaris/sephiro/css/select.css";
import type { ImportableSession, ImportedSession } from "../../lib/api.gen";
import { getJSON, postJSON } from "../../lib/client";
import { ago } from "../../lib/commits";
import { notify } from "../../lib/notify";
import { go } from "../../lib/router";
import type { Setup } from "../../lib/setup";
import { groups, targets } from "./importlist";
import "./importpick.css";

function Picker({ to: first, onClose }: { to: string; onClose: () => void }) {
  const [list, setList] = useState<ImportableSession[] | null>(null);
  const [agents, setAgents] = useState(targets([]));
  const [to, setTo] = useState(first);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState("");
  useEffect(() => {
    getJSON<{ sessions: ImportableSession[] }>("/v1/migrate/sessions?limit=30").then(
      (r) => setList(r.sessions ?? []),
      (e) => setErr(String((e as Error).message ?? e)),
    );
    getJSON<Setup>("/v1/setup").then(
      (s) => setAgents(targets(s.agents)),
      () => {},
    );
  }, []);
  const pick = (s: ImportableSession) => {
    setBusy(s.id);
    setErr("");
    postJSON<ImportedSession>("/v1/migrate/import", { harness: s.harness, ref: s.id, to }).then(
      (r) => {
        onClose();
        go({ name: "session", id: r.session });
        notify("Imported from " + s.harness + "; resume it there with: " + r.resume);
      },
      (e) => (setBusy(""), setErr(String((e as Error).message ?? e))),
    );
  };
  const opts = agents.some((a) => a.value === to) ? agents : [...agents, { value: to, label: to }];
  return (
    <Dialog
      open
      onClose={onClose}
      title="Import a session"
      description="Continue a conversation from Claude Code, Codex or OpenCode here, with a short summary of it as the first message."
      keys={[{ key: "esc", label: "close" }]}
    >
      <div class="imp">
        <label class="imp-to">
          <span class="t3">Start it on</span>
          <Select size="sm" ariaLabel="Agent to start the session on" value={to} options={opts} onValueChange={setTo} />
        </label>
        {err && (
          <p class="imp-err" role="alert">
            {err}
          </p>
        )}
        {!list && !err && <p class="t3">Reading the sessions…</p>}
        {list && !list.length && <p class="t3">No sessions from Claude Code, Codex or OpenCode on this machine.</p>}
        {list &&
          groups(list).map((g) => (
            <section>
              <SectionHeader as="h3" title={g.name} />
              {g.rows.map((s) => (
                <button
                  type="button"
                  class="imp-row"
                  disabled={!!busy}
                  aria-busy={busy === s.id}
                  onClick={() => pick(s)}
                >
                  <span class="imp-title">{s.title || s.id}</span>
                  <span class="imp-dir mono t3">{s.dir}</span>
                  <span class="imp-age t3">{ago(s.updated)}</span>
                </button>
              ))}
            </section>
          ))}
      </div>
    </Dialog>
  );
}

let host: HTMLElement | null = null;

// open shows the picker; to is the agent to start on ("": the usual one).
export function open(to = "") {
  if (!host) document.body.appendChild((host = document.createElement("div")));
  const close = () => render(null, host!);
  render(<Picker to={to} onClose={close} />, host);
}
