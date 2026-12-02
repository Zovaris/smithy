import { Button } from "@zovaris/sephiro/button";
import { Tabs } from "@zovaris/sephiro/tabs";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/tabs.css";
import { useEffect, useState } from "preact/hooks";
import { navigate, useHashLocation } from "wouter-preact/use-hash-location";
import { canonical } from "../lib/canonical";
import { loadProjects, type ProjectList } from "../lib/projects";
import { go, href, useView, type Tab } from "../lib/router";
import type { Draft } from "../lib/workflows";
import { blank } from "./blank";
import { Spend } from "../components/spend";
import { lazy, Suspense } from "preact/compat";
import "./automations.css";

// The tabs and the form load in a second step, so the first load's preload map lists none of
// their chunks.
const Workflows = lazy(() => import("./workflows"));
const Cron = lazy(() => import("./cronpage"));
const NewAutomation = lazy(() => import("./newautomation").then((m) => ({ default: m.NewAutomation })));

// Automations is one page for what runs without you typing: the Workflows tab (step files you
// run here) and the Cron tab (prompts and workflows on a schedule), at #/automations/<tab>.
// Everything new starts from the one New automation form.
export default function Automations() {
  const v = useView();
  const loc = useHashLocation()[0];
  useEffect(() => {
    const to = canonical(loc);
    if (to) navigate(to, { replace: true });
  }, [loc]);
  const tab: Tab = "tab" in v && v.tab ? v.tab : "workflows";
  const [draft, setDraft] = useState<Draft | null>(null);
  const [projects, setProjects] = useState<ProjectList | null>(null);
  useEffect(() => {
    loadProjects().then(setProjects).catch(() => {});
  }, []);
  const def = projects?.default ?? "";
  const open = (d?: Draft) => setDraft(d ?? blank(def, tab === "cron" ? "daily" : "now"));
  return (
    <section class="page" aria-label="Automations">
      <header class="sched-top">
        <div>
          <h2>Automations</h2>
          <p>Prompts and workflows that run now or on their own.</p>
        </div>
        <Button variant="primary" onClick={() => open()}>New automation</Button>
      </header>
      <Tabs ariaLabel="Automations" value={tab} onValueChange={(t) => go({ name: "automations", tab: t as Tab })}
        items={[{ value: "workflows", label: "Workflows" }, { value: "cron", label: "Cron" }]}>
        <Suspense fallback={null}>
          {tab === "workflows" ? <Workflows /> : <Cron projects={projects} onEdit={open} />}
        </Suspense>
      </Tabs>
      {draft && <Suspense fallback={null}><NewAutomation draft={draft} projects={projects} aside={<Spend />} onClose={() => setDraft(null)}
        onRan={(s) => { setDraft(null); if (s) navigate(href({ name: "session", id: s })); }}
        onSaved={() => { setDraft(null); go({ name: "automations", tab: "cron" }); }} /></Suspense>}
    </section>
  );
}
