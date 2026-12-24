// What runs by itself: each cron entry (a bot's routine, a prompt or a workflow on a trigger) with
// its last runs, run now, pause, history, edit and delete, and the templates to start from.
import { useEffect, useState } from "preact/hooks";
import { Badge, Box, Btn, Face, Fold, Harness, I, Menu, Row, Search, Switch } from "../kit/kit";
import { Confirm } from "../components/pick";
import { abroad, moment, went } from "../lib/automations";
import { fails, notify } from "../lib/notify";
import { projectName } from "../lib/scope";
import {
  removeTask,
  runBlock,
  runTask,
  setSchedule,
  type RunRecord,
  type TaskInfo,
  type Template,
} from "../lib/workflows";
import { words } from "./newautomation";
import { Runs } from "./workflows";

export const Who = ({ t, bot, z = 38 }: { t: TaskInfo; bot?: string; z?: number }) =>
  bot ? (
    <Face n={bot} z={z} mood={t.enabled ? "" : "off"} />
  ) : t.task?.agent ? (
    <Harness a={t.task.agent} z={z} />
  ) : (
    <span class="ic" style={{ width: z, height: z }}>
      <I n={t.github ? "merge" : t.task ? "clock" : "layers"} />
    </span>
  );

/** Squares are the last 14 runs, the newest at the right. */
function Squares({ runs }: { runs: RunRecord[] }) {
  const last = runs.slice(0, 14).reverse();
  const bad = last.filter((r) => went(r) === "bad").length;
  const label = last.length ? `Last ${last.length} runs, ${bad} failed` : "No runs yet";
  return (
    <span class="runs" role="img" aria-label={label} title={label}>
      {Array.from({ length: 14 - last.length }, () => (
        <i />
      ))}
      {last.map((r) => (
        <i class={went(r) === "bad" ? "bad" : "ok"} title={`${moment(r.started)}, ${r.status}`} />
      ))}
    </span>
  );
}

export default function Routines({
  list,
  all,
  history,
  running,
  bots,
  open,
  setOpen,
  onEdit,
  onFlow,
  reload,
  tools,
}: {
  list: TaskInfo[];
  all: number;
  history: Record<string, RunRecord[]>;
  running: string[];
  bots: Record<string, string>;
  open: string;
  setOpen: (name: string) => void;
  onEdit: (t: TaskInfo) => void;
  onFlow: (name: string) => void;
  reload: () => void;
  tools: preact.ComponentChildren;
}) {
  const [drop, setDrop] = useState<TaskInfo | null>(null);
  const run = (t: TaskInfo) =>
    runTask(t.name).then(() => (void notify(t.name + " started"), reload()), fails("Could not run " + t.name));
  const turn = (t: TaskInfo, on: boolean) =>
    setSchedule(t.name, on).then(reload, fails(`Could not ${on ? "resume" : "pause"} ${t.name}`));
  return (
    <>
      <Box t="Routines" r={tools}>
        {list.map((t) => {
          const bot = bots[t.name] ?? t.task?.bot;
          const live = running.includes(t.name);
          const on = open === t.name;
          const active = t.enabled && !t.changed;
          const edit = () => (t.task ? onEdit(t) : onFlow(t.workflow));
          const why = runBlock(t, live);
          const state = live ? (
            <Badge k="ember">running</Badge>
          ) : t.error ? (
            <Badge k="fail">error</Badge>
          ) : t.changed ? (
            <Badge k="wait">changed</Badge>
          ) : !t.enabled ? (
            "Paused"
          ) : t.last && went(t.last) === "bad" ? (
            <Badge k="fail">failed</Badge>
          ) : t.next ? (
            moment(t.next)
          ) : (
            "Waiting"
          );
          return (
            <>
              <Row
                key={t.name}
                cls="cols auto-rt"
                lead={<Who t={t} bot={bot} />}
                t={t.name}
                d={
                  <>
                    <span class="auto-state">{state}</span>
                    {[bot, t.every, t.dir && projectName(t.dir)].filter(Boolean).join(", ")}
                  </>
                }
                on={() => setOpen(on ? "" : t.name)}
                right={
                  <>
                    <Squares runs={history[t.name] ?? []} />
                    <span class="auto-next t3">{state}</span>
                    <Btn s k="g" i="play" off={!!why} label={why || `Run ${t.name} now`} on={() => void run(t)} />
                    <Switch
                      on={active}
                      label={(active ? "Pause " : "Resume ") + t.name}
                      set={(v) => !t.error && void turn(t, v)}
                    />
                    <Menu
                      label={"More for " + t.name}
                      of={[
                        ["clock", on ? "Close history" : "History", () => setOpen(on ? "" : t.name)],
                        ["edit", t.task ? "Edit" : "Edit the workflow", edit],
                        ["trash", "Delete", () => setDrop(t), true],
                      ]}
                    />
                  </>
                }
              />
              <Fold open={on}>
                <div class="auto-open">
                  <p class="auto-prompt">{t.task?.prompt ?? "Runs the workflow " + t.workflow}</p>
                  <p class="t3">
                    {[
                      t.next && active && "Next " + moment(t.next) + (abroad(t.tz, t.next) ? " your time" : ""),
                      t.last && `Last run ${t.last.status} ${moment(t.last.started)}`,
                      t.task && (t.dir ? "in " + projectName(t.dir) : "in the default project"),
                      t.task?.agent,
                      t.task?.model,
                      t.task?.effort && t.task.effort + " effort",
                      t.task?.template && "from " + t.task.template,
                      t.tz,
                    ]
                      .filter(Boolean)
                      .join(", ")}
                  </p>
                  {t.error && <p class="auto-bad">{t.error}</p>}
                  {t.changed && <p class="t3">Its file changed since you turned it on. Turn it on again to run it.</p>}
                  <h3>Runs</h3>
                  <Runs runs={history[t.name] ?? []} />
                  <div class="acts2">
                    <Btn i="edit" on={edit}>
                      {t.task ? "Edit" : "Edit the workflow"}
                    </Btn>
                    <Btn k="g" i="trash" on={() => setDrop(t)}>
                      Delete
                    </Btn>
                  </div>
                </div>
              </Fold>
            </>
          );
        })}
        {!list.length && <p class="auto-nil">{all ? "No routine matches." : "No routines yet."}</p>}
      </Box>
      <Confirm
        open={!!drop}
        close={() => setDrop(null)}
        t={`Delete ${drop?.name}?`}
        act="Delete"
        keep="Keep it"
        on={() => drop && void removeTask(drop.name).then(reload, fails("Could not delete " + drop.name))}
      >
        It stops running. Its past runs stay on disk.
      </Confirm>
    </>
  );
}

export function Templates({
  list,
  onUse,
  onRun,
}: {
  list: Template[];
  onUse: (t: Template) => void;
  onRun: (t: Template) => void;
}) {
  const [more, setMore] = useState(false);
  const [q, setQ] = useState("");
  const s = q.trim().toLowerCase();
  const found = list.filter((t) => !s || (t.title + " " + t.description).toLowerCase().includes(s));
  const shown = more || s ? found : found.slice(0, 4);
  return (
    <Box t="Templates" r={more && <Search v={q} set={setQ} label="Search templates" />}>
      <ul class="auto-tmpl">
        {shown.map((t) => (
          <li key={t.id}>
            <b>{t.title}</b>
            <p>{t.description}</p>
            <span class="t3">{words(t.when, t.event)}</span>
            <span class="auto-acts">
              <Btn s i="plus" on={() => onUse(t)}>
                Use
              </Btn>
              <Btn s k="g" i="play" on={() => onRun(t)}>
                Run once
              </Btn>
            </span>
          </li>
        ))}
      </ul>
      {!shown.length && <p class="auto-nil">No template matches.</p>}
      {list.length > 4 && !s && (
        <button type="button" class="auto-all" aria-expanded={more} onClick={() => setMore(!more)}>
          {more ? "Show fewer" : `Show all ${list.length}`}
        </button>
      )}
    </Box>
  );
}
