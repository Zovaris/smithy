// Agents: the programs that do the work. Install one, set its key, or pick the one new sessions
// start with and its model (ctrl+l in the TUI).
import { useState } from "preact/hooks";
import { Badge, Box, Btn, Fold, Harness, Row } from "../../kit/kit";
import { choice, installAgent, isDefault, type Ready, setDefault, type Setup } from "../../lib/setup";
import { agentName } from "../../lib/store";
import { ModelPick } from "./modelpick";
import { Ask, copy, type Question, say, why } from "./parts";

function Agent({ r, s, reload, ask }: { r: Ready; s: Setup; reload: () => void; ask: (q: Question) => void }) {
  const cur = s.chosen && isDefault(r, s.default);
  const [open, setOpen] = useState(false);
  const [model, setModel] = useState(
    cur ? (r.kind === "api" ? s.default.agent.split("/").slice(1).join("/") : (s.default.model ?? "")) : "",
  );
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const name = r.display || agentName(r.name);
  const use = async () => {
    const c = choice(r, model);
    if (!c) return setErr("An API agent needs a model.");
    setBusy(true);
    setErr("");
    try {
      await setDefault(c);
      setOpen(false);
      reload();
    } catch (x) {
      setErr(why(x));
    }
    setBusy(false);
  };
  // The daemon runs only the catalog's own command, once it has been read here. A CLI on a PATH the
  // daemon lacks stays missing, and the user is told so.
  const install = async () => {
    setBusy(true);
    setErr("");
    await installAgent(r.name).then(
      (x) => {
        if (!x.found)
          say(`${name} installed, but this smithy can't find it on its PATH yet. Add its folder and restart smithy.`);
        reload();
      },
      (x) => setErr(why(x)),
    );
    setBusy(false);
  };
  const command = r.fix || r.detail;
  return (
    <>
      <Row
        cls={"set-agent" + (r.ready ? "" : " set-off")}
        lead={<Harness a={r.name} z={36} />}
        t={
          <>
            {name} {cur && <Badge>{"default" + (s.default.model ? ", " + s.default.model : "")}</Badge>}
          </>
        }
        d={
          <span class="set-mono" title={command}>
            {r.ready ? r.detail : command}
          </span>
        }
        right={
          <>
            <Badge k={r.ready ? "ok" : ""}>{r.ready ? "ready" : r.kind === "api" ? "no key" : "not installed"}</Badge>
            {r.ready ? (
              <Btn on={() => setOpen(!open)}>{cur ? "Change model" : "Use"}</Btn>
            ) : r.kind === "api" ? (
              <a class="btn" href="#/setup/keys">
                Set key
              </a>
            ) : r.installable ? (
              <>
                <Btn
                  load={busy}
                  on={() =>
                    ask({
                      t: "Install " + name + "?",
                      d: "This runs on this machine: " + r.fix,
                      verb: "Install",
                      yes: () => void install(),
                    })
                  }
                >
                  Install
                </Btn>
                <Btn
                  k="g"
                  i="copy"
                  label={"Copy the install command for " + name}
                  on={() => copy(command, "Install command copied")}
                />
              </>
            ) : (
              <Btn i="copy" off={!r.fix} on={() => copy(command, "Install command copied")}>
                Copy install
              </Btn>
            )}
          </>
        }
      />
      {err && !open && (
        <p class="set-err" role="alert">
          {err}
        </p>
      )}
      <Fold open={open && r.ready}>
        <div class="set-use">
          <ModelPick agent={r} value={model} onChange={setModel} label={"Model for " + name} />
          <Btn k="p" load={busy} on={() => void use()}>
            Use for new sessions
          </Btn>
          {err && (
            <p class="set-err" role="alert">
              {err}
            </p>
          )}
        </div>
      </Fold>
    </>
  );
}

export default function Agents({ s, reload }: { s: Setup; reload: () => void }) {
  const [q, setQ] = useState<Question | null>(null);
  const ready = s.agents.filter((a) => a.ready).length;
  const box = (t: string, kind: "cli" | "api") => (
    <Box t={t}>
      {s.agents
        .filter((a) => a.kind === kind)
        .map((r) => (
          <Agent key={r.name} r={r} s={s} reload={reload} ask={setQ} />
        ))}
    </Box>
  );
  return (
    <div id="set-agents">
      <p class="set-lead">
        {ready} of {s.agents.length} agents ready.{" "}
        {s.chosen
          ? `New sessions start with ${agentName(s.default.agent)}${s.default.model ? ", " + s.default.model : ""}.`
          : "Pick the one new sessions start with."}
      </p>
      {box("On this machine", "cli")}
      {box("By API", "api")}
      <Ask q={q} close={() => setQ(null)} />
    </div>
  );
}
