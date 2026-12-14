import { PageHead } from "../components/pagehead";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import "@zovaris/sephiro/css/section-header.css";
import { useEffect, useState } from "preact/hooks";
import { useLive } from "../lib/live";
import { sessions } from "../lib/store";
import { StatsCharts } from "../components/charts";
import { Spend } from "../components/spend";
import { Limits } from "../components/limits";
import { Loading } from "../components/loading";
import { Scope } from "../components/scope";
import { stats } from "../lib/stats";
import { current, inside } from "../lib/scope";

// Lifetime loads as its own chunk once the page is open.
function Lifetime() {
  const [C, setC] = useState<(() => preact.JSX.Element) | null>(null);
  useEffect(() => void import("../features/lifetime/lifetime").then((m) => setC(() => m.default)), []);
  return C ? <C /> : <Loading page={false} label="Reading the events log" />;
}

// Usage is what the agents cost and used: today's spend against the daily cap, each agent's plan
// limits, the stats charts and lifetime tokens. It is global; the project filter narrows the charts to this project's
// sessions. The sessions themselves are on the Sessions page (#/sessions), the agents in Settings.
export default function Usage() {
  const l = useLive();
  const [all, setAll] = useState(true);
  const [gen, setGen] = useState(0);
  const cur = current();
  const st =
    all || !cur
      ? l.store
      : { ...l.store, order: l.store.order.filter((id) => inside(l.store.sessions[id]?.dir ?? "", cur)) };
  return (
    <section class="page agents-page" aria-label="Usage">
      <PageHead
        title="Usage"
        sub={
          <>
            Spend, tokens and activity across {sessions(st).length} sessions. <Spend />
          </>
        }
        range="last 24 h"
        onReload={async () => setGen(gen + 1)}
      >
        <Scope all={all} onChange={setAll} label="Project filter" />
      </PageHead>
      <div>
        <SectionHeader as="h3" title="Plan limits" meta="each agent's own report" />
        <Limits key={gen} />
      </div>
      <div>
        <SectionHeader as="h3" title="Stats" meta="smithy stats" />
        {l.synced ? <StatsCharts s={stats(st)} /> : <Loading page={false} label="Reading the sessions" />}
      </div>
      <div>
        <SectionHeader as="h3" title="Lifetime" meta="/usage · every project" />
        <Lifetime key={gen} />
      </div>
    </section>
  );
}
