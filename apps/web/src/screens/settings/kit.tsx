// Session kit: what every agent gets whichever it is, smithy's own tools and skills, and what each
// harness on this machine has installed.
import { useState } from "preact/hooks";
import { Badge, Box, Btn, Harness, Row, Switch } from "../../kit/kit";
import { installSkills, type Kit, setKit, type Setup, toggleSkill } from "../../lib/setup";
import { agentName } from "../../lib/store";
import { say, SRow, why } from "./parts";

export default function SessionKit({ s, reload }: { s: Setup; reload: () => void }) {
  // An agent can be ready and have no folder of its own yet: it makes it the first time it is opened.
  const ready = (h: string) => s.agents.some((a) => a.name === h && a.ready);
  const [kit, put] = useState(s.kit);
  const [busy, setBusy] = useState(false);
  const [out, setOut] = useState("");
  const save = (k: Kit) => {
    const was = kit;
    put(k);
    setKit(k).then(reload, (x) => (put(was), say("error: " + why(x))));
  };
  const install = async () => {
    setBusy(true);
    setOut("Installing smithy skills into every detected agent.");
    setOut(
      await installSkills().then(
        (r) => r.output.trim() || "Done.",
        (x) => "Install failed: " + why(x),
      ),
    );
    setBusy(false);
    reload();
  };
  return (
    <>
      <Box t="Tools">
        <SRow id="set-mcp" t="smithy MCP server" d="The board, cards and decisions as tools.">
          <Switch label="smithy MCP server" on={kit.mcp} set={() => save({ ...kit, mcp: !kit.mcp })} />
        </SRow>
      </Box>
      <section class="box" id="set-skills">
        <h2>
          Skills for every agent
          <span class="sp" />
          <a class="btn sm" href="#/skills">
            Open skills
          </a>
        </h2>
        <div>
          {!!s.skills.length && (
            <p class="set-note set-pad">
              Smithy hands these to agents that do not have them. To stop using a skill, turn it off in Skills.
            </p>
          )}
          {s.skills.map((k) => (
            <SRow key={k} t={k}>
              <Switch label={k} on={kit.skills.includes(k)} set={() => save(toggleSkill(kit, k))} />
            </SRow>
          ))}
          {!s.skills.length && <p class="set-none">No smithy skills installed yet.</p>}
        </div>
      </section>
      <section class="box" id="set-harnesses">
        <h2>
          Installed in each agent
          <span class="sp" />
          <Btn s i="down" load={busy} on={() => void install()}>
            Install or update
          </Btn>
        </h2>
        <div>
          {s.harnesses.map((h) => (
            <Row
              key={h.harness}
              lead={<Harness a={h.harness} z={34} />}
              t={agentName(h.harness)}
              d={
                <span class="set-wrap">
                  {h.present
                    ? `${h.smithy.length} of ${h.smithy.length + h.missing.length} smithy skills, ${h.other.length} other, MCP: ${h.mcp.join(", ") || "none"}`
                    : ready(h.harness)
                      ? `Open ${agentName(h.harness)} once in a terminal, then install the skills here.`
                      : "Not installed on this machine."}
                  {h.present && !!h.missing.length && <span>Missing: {h.missing.join(", ")}</span>}
                  {h.present && h.mcp_error && <span class="set-warn">{h.mcp_error}</span>}
                </span>
              }
              right={
                <Badge k={!h.present ? "" : h.missing.length ? "wait" : "ok"}>
                  {!h.present
                    ? ready(h.harness)
                      ? "not opened yet"
                      : "not installed"
                    : h.missing.length
                      ? "needs skills"
                      : "ready"}
                </Badge>
              }
            />
          ))}
        </div>
      </section>
      {out && (
        <pre class="set-out" role="status">
          {out}
        </pre>
      )}
    </>
  );
}
