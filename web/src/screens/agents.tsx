import { SectionHeader } from "@zovaris/sephiro/section-header";
import "@zovaris/sephiro/css/section-header.css";
import { useEffect, useState } from "preact/hooks";
import { useLive } from "../lib/live";
import { sessions } from "../lib/store";
import { StatsCharts } from "../components/charts";
import { Spend } from "../components/spend";
import { stats } from "../lib/stats";

// Lifetime loads as its own chunk once the page is open.
function Lifetime() {
  const [C, setC] = useState<(() => preact.JSX.Element) | null>(null);
  useEffect(() => void import("../features/lifetime/lifetime").then((m) => setC(() => m.default)), []);
  return C ? <C /> : <p class="hint">Reading the events log…</p>;
}

// Usage is what the agents cost and used: today's spend against the daily cap, the stats charts
// and lifetime tokens. The sessions themselves are on the Sessions page (#/sessions), the agents in
// Settings.
export default function Usage() {
  const l = useLive();
  return (
    <section class="page agents-page" aria-label="Usage">
      <header>
        <h2>Usage</h2>
        <p>Spend, tokens and activity across {sessions(l.store).length} sessions. <Spend /></p>
      </header>
      <div>
        <SectionHeader as="h3" title="Stats" meta="smithy stats" />
        <StatsCharts s={stats(l.store)} />
      </div>
      <div>
        <SectionHeader as="h3" title="Lifetime" meta="/usage" />
        <Lifetime />
      </div>
    </section>
  );
}
