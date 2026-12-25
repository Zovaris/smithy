import { Btn } from "../kit/kit";
import { go } from "../lib/router";
import { startTask } from "../lib/starttask";
import type { TaskCard } from "../lib/tasks";

/** Start opens a new session in project with the task written for it; its card moves once you send it. */
export const Start = ({ t, project }: { t: TaskCard; project: string }) => (
  <Btn i="play" label={"Start task " + t.nn} on={() => (startTask(t, project), go({ name: "new" }))}>
    Start
  </Btn>
);
