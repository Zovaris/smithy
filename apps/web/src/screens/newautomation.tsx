// The one form for a new automation: a prompt that runs now (kept as a workflow when named), on a
// schedule, or as a bot's routine that posts in one of its channels.
import { useEffect, useState } from "preact/hooks";
import type { BotInfo, Channel } from "../lib/api.gen";
import { Btn, Dialog, Seg } from "../kit/kit";
import { Pick, type Choice } from "../components/pick";
import { loadChannels } from "../lib/actions";
import { useLive } from "../lib/live";
import type { ProjectList } from "../lib/projects";
import { projectName } from "../lib/scope";
import { isDefault } from "../lib/setup";
import { agentName } from "../lib/store";
import { budgetText, loadBudget, type Budget } from "../lib/budget";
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
import { nameFrom } from "./day";
import { ModelPick } from "./settings/modelpick";
import "./settings/settings.css";

/** HERE is the channel of a bot that answers in smithy itself, not in a chat app. */
export const HERE = "web";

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

const KINDS: Choice[] = [
  ["now", "Now, once"],
  ["daily", "Every day"],
  ["weekdays", "Weekdays"],
  ["weekly", "Once a week"],
  ["hours", "Every few hours"],
  ["minutes", "Every few minutes"],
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

export function NewAutomation({
  open,
  draft,
  projects,
  bots,
  onClose,
  onRan,
  onSaved,
}: {
  open: boolean;
  draft: Draft;
  projects: ProjectList | null;
  bots: BotInfo[];
  onClose: () => void;
  onRan: (session?: string) => void;
  onSaved: (name: string) => void;
}) {
  const [f, setF] = useState(draft);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [budget, setBudget] = useState<Budget | null>(null);
  const [channels, setChannels] = useState<Channel[]>([]);
  useEffect(() => {
    void loadBudget().then(setBudget, () => {});
    void loadChannels().then(
      (l) => setChannels(l.channels),
      () => {},
    );
  }, []);
  const set = (p: Partial<Draft>) => setF((x) => ({ ...x, ...p }));
  const setW = (p: Partial<When>) => setF((x) => ({ ...x, when: { ...x.when, ...p } }));
  // What no folder means: a chat channel has its own project, the rest goes to the default one, if any.
  const own =
    f.channel && f.channel !== HERE ? "The channel's project" : projects?.default ? "The default project" : "";
  const d =
    projects && !f.dir && !own
      ? projects.projects.length
        ? "Pick a project first."
        : "Add a project first, in Projects."
      : draftOf(f);
  const why = typeof d === "string" ? d : "";
  const now = f.kind === "now";

  // A bot answers here, or posts in one of its channels.
  const of = (b: BotInfo): Choice[] => [
    ...channels
      .filter((c) => !c.error && b.channels.some((x) => x.name === c.name && x.app === c.app))
      .map((c): Choice => [c.key, "#" + c.name]),
    [HERE, "Here, in smithy"],
  ];
  const able = bots.filter((b) => !b.error);
  const chosen = channels.find((c) => c.key === f.channel);
  const bot = f.bot || (f.channel ? (chosen?.as ?? "") : "");
  const mine = able.find((b) => b.name === bot);
  const who = (name: string) => {
    const b = able.find((x) => x.name === name);
    set(b ? { bot: b.name, channel: of(b)[0][0] } : { bot: undefined, channel: undefined });
  };

  const go = async () => {
    if (typeof d === "string") return;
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
  const dirs: Choice[] = (projects?.projects ?? []).map((p) => [p.dir, projectName(p.dir)]);
  if (f.dir && !dirs.some((x) => x[0] === f.dir)) dirs.unshift([f.dir, f.dir]);
  const n = f.kind === "hours" ? f.when.hours : f.when.minutes;
  const spend = budget && budgetText(budget);
  const setup = useLive().setup;
  const agents = (setup?.agents ?? []).filter((a) => a.ready && a.kind === "cli").map((a) => a.name);
  if (f.agent && !agents.includes(f.agent)) agents.unshift(f.agent);
  // Whose models are offered: the agent picked, else the default one.
  const runs = setup?.agents.find((a) => (f.agent ? a.name === f.agent : isDefault(a, setup.default)));
  return (
    <Dialog
      open={open}
      close={onClose}
      t={f.edit ? "Edit " + f.name : "New automation"}
      w={540}
      foot={
        <>
          {why && (
            <span class="t3 auto-why" id="auto-why">
              {why}
            </span>
          )}
          <Btn k="g" on={onClose}>
            Cancel
          </Btn>
          <Btn k="p" i={now ? "play" : "check"} off={!!why} load={busy} on={go}>
            {f.edit ? "Save" : now ? (f.name ? "Save and run" : "Run now") : "Create"}
          </Btn>
        </>
      }
    >
      <label class="lab">
        What to do
        <textarea
          class="inp"
          rows={5}
          placeholder="Tell me what merged yesterday"
          value={f.prompt}
          onInput={(e) => set({ prompt: e.currentTarget.value })}
        />
      </label>
      {spend && <p class={spend.over ? "auto-bad" : "t3"}>Agent spend: {spend.text}</p>}
      <div class="auto-fields">
        <div class="lab">
          When
          <Pick
            v={f.kind}
            label="When"
            i="clock"
            set={(kind) => set({ kind })}
            of={KINDS.filter(([k]) => !f.edit || k !== "now")}
          />
        </div>
        {(f.kind === "daily" || f.kind === "weekdays" || f.kind === "weekly") && (
          <label class="lab">
            At
            <input
              class="inp"
              type="time"
              value={f.when.at ?? ""}
              onInput={(e) => setW({ at: e.currentTarget.value })}
            />
          </label>
        )}
        {f.kind === "weekly" && (
          <div class="lab">
            On
            <Pick
              v={f.when.day ?? "mon"}
              label="Day"
              set={(day) => setW({ day })}
              of={Object.entries(DAY) as Choice[]}
            />
          </div>
        )}
        {(f.kind === "hours" || f.kind === "minutes") && (
          <label class="lab">
            {f.kind === "hours" ? "Hours" : "Minutes"}
            <input
              class="inp"
              type="number"
              min={1}
              max={f.kind === "hours" ? 23 : 59}
              value={String(n ?? "")}
              onInput={(e) =>
                setW(f.kind === "hours" ? { hours: +e.currentTarget.value } : { minutes: +e.currentTarget.value })
              }
            />
          </label>
        )}
        {f.kind === "cron" && (
          <label class="lab">
            Cron
            <input
              class="inp"
              value={f.when.cron ?? ""}
              placeholder="0 9 * * 1-5"
              onInput={(e) => setW({ cron: e.currentTarget.value })}
            />
            <small class="t3">Minute, hour, day, month, weekday, in local time</small>
          </label>
        )}
        {f.kind === "pr" && (
          <label class="lab">
            Repo
            <input
              class="inp"
              value={f.repo}
              placeholder="owner/name"
              onInput={(e) => set({ repo: e.currentTarget.value })}
            />
            <small class="t3">
              Needs{" "}
              <a class="lk" href="#/settings/advanced">
                GitHub webhooks
              </a>
              , in Settings
            </small>
          </label>
        )}
      </div>
      {!now && (able.length > 0 || f.channel) && (
        <div class="auto-fields">
          <div class="lab">
            Who does it
            <Pick
              v={bot}
              label="Who does it"
              i="bot"
              set={who}
              of={[["", "A new session"], ...able.map((b): Choice => [b.name, b.name])]}
            />
          </div>
          {mine && (
            <div class="lab">
              Answers in
              <Pick v={f.channel ?? ""} label="Channel" set={(channel) => set({ channel })} of={of(mine)} />
            </div>
          )}
        </div>
      )}
      <label class="lab">
        Name
        <input
          class="inp"
          value={f.name}
          disabled={f.edit}
          onInput={(e) => set({ name: (e.currentTarget.value = nameFrom(e.currentTarget.value)) })}
          onBlur={() => set({ name: f.name.replace(/-$/, "") })}
        />
        <small class="t3">
          {now
            ? "Optional. With a name you can run it again later."
            : "Small letters, numbers and hyphens, such as morning-prs"}
        </small>
      </label>
      <div class="auto-fields">
        <div class="lab">
          Project
          <Pick
            v={f.dir}
            label="Project"
            i="folder"
            set={(dir) => set({ dir })}
            of={own ? [["", own], ...dirs] : dirs.length ? dirs : [["", "No project yet"]]}
          />
        </div>
      </div>
      {!now && (
        <>
          <div class="auto-fields auto-up">
            <div class="lab">
              Agent
              <Pick
                v={f.agent}
                label="Agent"
                set={(agent) => set({ agent, model: "" })}
                of={[
                  ["", mine ? `As ${mine.name} is set` : "The default agent"],
                  ...agents.map((a): Choice => [a, agentName(a)]),
                ]}
              />
            </div>
            {runs && (
              <div class="lab">
                Model
                <ModelPick agent={runs} value={f.model} label="Model" onChange={(model) => set({ model })} />
              </div>
            )}
          </div>
          <div class="lab">
            Effort
            <Seg
              v={f.effort || "default"}
              of={["default", "low", "medium", "high"]}
              set={(v) => set({ effort: v === "default" ? "" : v })}
            />
          </div>
        </>
      )}
      {typeof d !== "string" && (
        <p class="t3">
          {"run" in d
            ? "Runs once now" + (d.run.save ? ", kept as workflow " + d.run.save : "")
            : "Runs " + (d.task.github ? "when a PR merges in " + d.task.github.repo : words(whenOf(d.task.cron)))}
          .
        </p>
      )}
      {err && (
        <p class="auto-bad" role="alert">
          {err}
        </p>
      )}
    </Dialog>
  );
}
