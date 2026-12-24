import { PageHead } from "../components/pagehead";
import { Scope, useScope } from "../components/scope";
import { Button } from "@zovaris/sephiro/button";
import "@zovaris/sephiro/css/button.css";
import { useEffect, useState } from "preact/hooks";
import { navigate, useHashLocation } from "wouter-preact/use-hash-location";
import { canonical, tabIn, tabPath, type Tab } from "../lib/canonical";
import { loadProjects, type ProjectList } from "../lib/projects";
import { href } from "../lib/router";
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
  const [all, setAll] = useScope();
  const loc = useHashLocation()[0];
  useEffect(() => {
    const to = canonical(loc);
    if (to) navigate(to, { replace: true });
  }, [loc]);
  const tab: Tab = tabIn(loc);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [shown, setShown] = useState(0);
  const [projects, setProjects] = useState<ProjectList | null>(null);
  useEffect(() => {
    loadProjects()
      .then(setProjects)
      .catch(() => {});
  }, []);
  const def = projects?.default ?? "";
  // shown counts opens (a fresh form each time) and is negative while the drawer plays its exit.
  const open = (d?: Draft) => {
    setDraft(d ?? blank(def, tab === "cron" ? "daily" : "now"));
    setShown(Math.abs(shown) + 1);
  };
  const close = () => setShown(-Math.abs(shown));
  return (
    <section class="page narrow" aria-label="Automations">
      <PageHead
        title="Automations"
        sub="Prompts and workflows that run now or on their own."
        tabs={{
          label: "Automations",
          value: tab,
          onChange: (t) => navigate(tabPath(t as Tab)),
          items: [
            { value: "workflows", label: "Workflows" },
            { value: "cron", label: "Cron" },
          ],
        }}
      >
        <Scope all={all} onChange={setAll} />
        <Button variant="primary" size="sm" onClick={() => open()}>
          New automation
        </Button>
      </PageHead>
      <div class="tab-panel" role="tabpanel" aria-label={tab === "workflows" ? "Workflows" : "Cron"}>
        <Suspense fallback={null}>
          {tab === "workflows" ? (
            <Workflows key={String(all)} all={all} />
          ) : (
            <Cron key={String(all)} all={all} projects={projects} onEdit={open} />
          )}
        </Suspense>
      </div>
      {draft && (
        <Suspense fallback={null}>
          <NewAutomation
            key={Math.abs(shown)}
            open={shown > 0}
            draft={draft}
            projects={projects}
            aside={<Spend />}
            onClose={close}
            onRan={(s) => {
              close();
              if (s) navigate(href({ name: "session", id: s }));
            }}
            onSaved={() => {
              close();
              navigate(tabPath("cron"));
            }}
          />
        </Suspense>
      )}
    </section>
  );
}
