import { Button } from "@zovaris/sephiro/button";
import { Drawer } from "@zovaris/sephiro/drawer";
import { Notice } from "@zovaris/sephiro/notice";
import { Select } from "@zovaris/sephiro/select";
import { TextField } from "@zovaris/sephiro/text-field";
import { Textarea } from "@zovaris/sephiro/textarea";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/drawer.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/select.css";
import "@zovaris/sephiro/css/text-field.css";
import "@zovaris/sephiro/css/textarea.css";
import type { ComponentChildren } from "preact";
import { useState } from "preact/hooks";
import type { ProjectList } from "../lib/projects";
import {
  draftOf,
  runNow,
  saveTask,
  whenOf,
  type Draft,
  type Task,
  type TaskInfo,
  type Template,
  type When,
} from "../lib/workflows";
import "./cron.css";

export const DAY: Record<string, string> = {
  sun: "Sundays",
  mon: "Mondays",
  tue: "Tuesdays",
  wed: "Wednesdays",
  thu: "Thursdays",
  fri: "Fridays",
  sat: "Saturdays",
};

// words says a plain schedule the way the daemon's task list does.
export function words(w: When, event?: string): string {
  if (event) return "when a PR merges";
  if (w.kind === "daily" || w.kind === "weekdays") return `${w.kind} at ${w.at}`;
  if (w.kind === "weekly") return `${DAY[w.day ?? ""] ?? w.day} at ${w.at}`;
  if (w.kind === "hours") return w.hours === 1 ? "every hour" : `every ${w.hours} hours`;
  if (w.kind === "minutes") return w.minutes === 1 ? "every minute" : `every ${w.minutes} minutes`;
  return "cron " + (w.cron ?? "");
}

const KINDS = [
  ["now", "Now, once"],
  ["daily", "Daily at"],
  ["weekdays", "Weekdays at"],
  ["weekly", "Weekly on"],
  ["hours", "Every N hours"],
  ["minutes", "Every N minutes"],
  ["cron", "Cron line"],
  ["pr", "When a PR merges"],
];

export function fromTemplate(t: Template, dir: string): Draft {
  return {
    edit: false,
    agent: "",
    model: "",
    effort: "",
    dir,
    repo: "",
    name: t.id,
    prompt: t.prompt,
    kind: t.event ? "pr" : t.when.kind,
    when: t.when,
    template: t.id,
  };
}

export function fromTask(t: TaskInfo & { task: Task }): Draft {
  const w = whenOf(t.cron);
  const pr = t.github?.event === "pr_merged";
  return {
    edit: true,
    name: t.name,
    prompt: t.task.prompt,
    agent: t.task.agent ?? "",
    model: t.task.model ?? "",
    effort: t.task.effort ?? "",
    dir: t.dir ?? "",
    kind: pr ? "pr" : w.kind,
    when: w,
    repo: t.github?.repo ?? "",
    template: t.task.template,
    tz: t.tz,
    channel: t.task.channel,
    bot: t.task.bot,
  };
}

// NewAutomation is the one way to make an automation: a prompt that runs now (kept as a workflow
// when named) or on a schedule. aside is shown under the prompt (today's spend and cap).
export function NewAutomation({
  open = true,
  draft,
  projects,
  aside,
  onClose,
  onRan,
  onSaved,
}: {
  open?: boolean;
  draft: Draft;
  projects: ProjectList | null;
  aside?: ComponentChildren;
  onClose: () => void;
  onRan: (session?: string) => void;
  onSaved: (name: string) => void;
}) {
  const [f, setF] = useState(draft);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const set = (p: Partial<Draft>) => setF({ ...f, ...p });
  const setW = (p: Partial<When>) => setF({ ...f, when: { ...f.when, ...p } });
  const d = draftOf(f);
  const why = typeof d === "string" ? d : "";
  const now = f.kind === "now";
  const go = async () => {
    if (typeof d === "string") return setErr(d);
    setBusy(true);
    setErr("");
    try {
      if ("run" in d) onRan((await runNow(d.run)).session);
      else {
        await saveTask(d.task);
        onSaved(d.task.name);
      }
    } catch (e) {
      setErr(String((e as Error)?.message ?? e));
    }
    setBusy(false);
  };
  const dirs = projects?.projects.map((p) => ({ value: p.dir, label: p.name })) ?? [];
  if (f.dir && !dirs.some((x) => x.value === f.dir)) dirs.unshift({ value: f.dir, label: f.dir });
  const n = f.kind === "hours" ? f.when.hours : f.when.minutes;
  const label = f.edit ? "Save" : now ? (f.name ? "Save and run" : "Run now") : "Put on cron";
  return (
    <Drawer
      open={open}
      onClose={onClose}
      side="right"
      size="md"
      title={f.edit ? "Edit " + f.name : "New automation"}
      description="A prompt that opens a session now, or on its schedule; you get a notification and the run lands in its history."
      footer={
        <div class="auto-foot">
          <span class="btns">
            <Button
              variant="primary"
              disabled={busy || !!why}
              aria-describedby={why ? "auto-why" : undefined}
              onClick={go}
            >
              {label}
            </Button>
            <Button variant="quiet" onClick={onClose}>
              Cancel
            </Button>
          </span>
          {why && (
            <p class="hint" id="auto-why">
              {why}
            </p>
          )}
        </div>
      }
    >
      <div class="sched-form">
        <label class="sched-label">
          Prompt
          <Textarea
            rows={8}
            value={f.prompt}
            onInput={(e) => set({ prompt: (e.target as HTMLTextAreaElement).value })}
          />
        </label>
        {aside}
        <label class="sched-label">
          When
          <Select
            value={f.kind}
            ariaLabel="When"
            onValueChange={(v) => set({ kind: v })}
            options={KINDS.filter(([k]) => !f.edit || k !== "now").map(([value, label]) => ({ value, label }))}
          />
        </label>
        <div class="sched-row">
          {(f.kind === "daily" || f.kind === "weekdays" || f.kind === "weekly") && (
            <TextField
              label="At"
              type="time"
              value={f.when.at ?? ""}
              onInput={(e) => setW({ at: (e.target as HTMLInputElement).value })}
            />
          )}
          {f.kind === "weekly" && (
            <label class="sched-label">
              On
              <Select
                value={f.when.day ?? "mon"}
                ariaLabel="Day"
                onValueChange={(v) => setW({ day: v })}
                options={Object.entries(DAY).map(([value, label]) => ({ value, label }))}
              />
            </label>
          )}
          {(f.kind === "hours" || f.kind === "minutes") && (
            <TextField
              label={f.kind === "hours" ? "Hours" : "Minutes"}
              type="number"
              min={1}
              max={f.kind === "hours" ? 23 : 59}
              value={String(n ?? "")}
              onInput={(e) =>
                setW(
                  f.kind === "hours"
                    ? { hours: +(e.target as HTMLInputElement).value }
                    : { minutes: +(e.target as HTMLInputElement).value },
                )
              }
            />
          )}
          {f.kind === "cron" && (
            <TextField
              label="Cron"
              value={f.when.cron ?? ""}
              placeholder="0 9 * * 1-5"
              onInput={(e) => setW({ cron: (e.target as HTMLInputElement).value })}
              hint="minute hour day month weekday, local time"
            />
          )}
          {f.kind === "pr" && (
            <TextField
              label="Repo"
              value={f.repo}
              placeholder="owner/name"
              onInput={(e) => set({ repo: (e.target as HTMLInputElement).value })}
              hint="Needs GitHub webhooks (webhooks.github_forward); the session gets the PR's URL."
            />
          )}
        </div>
        <TextField
          label="Name"
          value={f.name}
          disabled={f.edit}
          onInput={(e) => set({ name: (e.target as HTMLInputElement).value })}
          hint={now ? "optional: a name keeps it as a workflow" : "a-z, 0-9 and -"}
        />
        <label class="sched-label">
          Project
          <Select
            value={f.dir}
            ariaLabel="Project"
            placeholder="the default project"
            onValueChange={(v) => set({ dir: v })}
            options={[{ value: "", label: "the default project" }, ...dirs]}
          />
        </label>
        {!now && (
          <div class="sched-row">
            <TextField
              label="Agent"
              value={f.agent}
              placeholder="default"
              onInput={(e) => set({ agent: (e.target as HTMLInputElement).value })}
            />
            <TextField
              label="Model"
              value={f.model}
              placeholder="default"
              onInput={(e) => set({ model: (e.target as HTMLInputElement).value })}
            />
            <label class="sched-label">
              Effort
              <Select
                value={f.effort}
                ariaLabel="Effort"
                placeholder="default"
                onValueChange={(v) => set({ effort: v })}
                options={[
                  { value: "", label: "default" },
                  { value: "low", label: "low" },
                  { value: "medium", label: "medium" },
                  { value: "high", label: "high" },
                ]}
              />
            </label>
          </div>
        )}
        {typeof d !== "string" && (
          <p class="hint">
            {"run" in d
              ? "Runs once now" + (d.run.save ? ", kept as workflow " + d.run.save : "")
              : "Runs " + (d.task.github ? "when a PR merges in " + d.task.github.repo : words(whenOf(d.task.cron)))}
            .
          </p>
        )}
        {err && <Notice variant="danger">{err}</Notice>}
      </div>
    </Drawer>
  );
}
