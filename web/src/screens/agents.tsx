import { CopyButton } from "@zovaris/sephiro/copy-button";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import "@zovaris/sephiro/css/copy-button.css";
import "@zovaris/sephiro/css/section-header.css";
import { useEffect, useState } from "preact/hooks";
import { useLive } from "../lib/live";
import { groupAgents, projectOf } from "../lib/projects";
import { href } from "../lib/router";
import type { Ready } from "../lib/setup";
import { agentName, ago, sessions } from "../lib/store";
import { StatsCharts } from "../components/charts";
import { stats } from "../lib/stats";
import { plural } from "../lib/text";
import { St } from "../components/ui";
import { Work } from "../components/work";
import { Empty } from "../components/empty";

// Lifetime loads as its own chunk once the page is open.
function Lifetime() {
  const [C, setC] = useState<(() => preact.JSX.Element) | null>(null);
  useEffect(() => void import("../features/lifetime/lifetime").then((m) => setC(() => m.default)), []);
  return C ? <C /> : <p class="hint">Reading the events log…</p>;
}


const Ready1 = ({ r }: { r: Ready }) => (
  <div class="row1">
    <b>{agentName(r.name)}</b>
    <span class="mono t3 path">{r.detail}</span>
    <span class="sp" />
    <St s="ready" />
  </div>
);

// Usage is what the agents cost and did: stats, lifetime usage, sessions and the agents that are
// ready. The ones not set up (with the command that sets each up) come first only while none is ready.
export default function Usage() {
  const l = useLive();
  const g = groupAgents(l.setup?.agents ?? [], sessions(l.store));
  const fix = g.missing.map((r) => r.fix ?? "").find((f) => f && !f.startsWith("see ")) ?? "";
  const working = g.sessions.filter((s) => s.status === "working").length;
  const ready = g.clis.length + g.apis.length > 0;
  const missing = !!g.missing.length && (
    <div id="not-set-up">
      <SectionHeader as="h3" title="Not set up" meta={g.missing.length} actions={<span class="t3 small">run the command on this machine</span>} />
      <div class="card">
        {g.missing.map((r) => (
          <div class="row1 miss">
            <b>{agentName(r.name)}</b>
            <code class="mono path">{r.fix || r.detail}</code>
            <span class="sp" />
            {r.fix && !r.fix.startsWith("see ") && <CopyButton variant="outline" size="sm" text={r.fix} label={"Copy " + r.fix} />}
          </div>
        ))}
      </div>
    </div>
  );
  return (
    <section class="page agents-page" aria-label="Usage">
      <header>
        <h2>Usage</h2>
        <p>{working} working · {g.sessions.length} sessions · {plural(g.clis.length + g.apis.length, "agent", "agents")} set up · {g.missing.length} not set up</p>
      </header>

      {!ready && missing}

      <div>
        <SectionHeader as="h3" title="Stats" meta="smithy stats" />
        <StatsCharts s={stats(l.store)} />
      </div>
      <div>
        <SectionHeader as="h3" title="Lifetime" meta="/usage" />
        <Lifetime />
      </div>
      <div>
        <SectionHeader as="h3" title="Sessions" actions={<a class="t3 small" href="#/new">New session</a>} />
        <div class="card">
          {!g.sessions.length && <p class="hint">No sessions yet. <a href="#/new">Start one</a>.</p>}
          {g.sessions.map((s) => (
            <a class="row1" href={href({ name: "session", id: s.id })}>
              <St s={s.status} />
              <span class="title">{s.title}</span>
              <span class="sp" />
              <span class="t3 small hide-xs">{projectOf({ projects: [] }, s.dir)} · {agentName(s.agent)}{s.model ? " · " + s.model : ""}</span>
              <span class="mono t3 small">{ago(s.updated)}</span>
            </a>
          ))}
        </div>
      </div>

      <Work />

      <div class="cols2">
        <div>
          <SectionHeader as="h3" title="CLIs set up" meta={g.clis.length} />
          <div class="card">
            {!g.clis.length && (fix
              ? <Empty title="No agent CLI found" action="Set up agents" onAction={() => { location.hash = "#/settings/agents"; }} command={fix}>
                  Smithy runs the agent CLIs on this machine. Install one, or set one up in Settings.
                </Empty>
              : <p class="hint">None found on this machine.</p>)}
            {g.clis.map((r) => <Ready1 r={r} />)}
          </div>
        </div>
        <div>
          <SectionHeader as="h3" title="API agents set up" meta={g.apis.length} />
          <div class="card">
            {!g.apis.length && <p class="hint">No API key saved. <a href="#/setup">Settings</a></p>}
            {g.apis.map((r) => <Ready1 r={r} />)}
          </div>
        </div>
      </div>

      {ready && missing}

      {!!l.auto.sessions.length && (
        <div>
          <SectionHeader as="h3" title="Background runs" />
          <div class="card">
            {l.auto.sessions.map((s) => (
              <div class="row1"><span class="mono">{s.id}</span><span class="t3">{s.kind}</span><span class="sp" /><span class="mono t3 small">{s.at}</span></div>
            ))}
          </div>
        </div>
      )}
    </section>
  );
}
