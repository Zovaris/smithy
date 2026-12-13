// "Fork from here" in an answer's action row, loaded on the first click (ADR 0011): the daemon
// starts a session with the conversation up to that message, and the web opens it. The parent
// stays as it was.
import { forkSession } from "../../lib/actions";
import { notify } from "../../lib/notify";
import { go } from "../../lib/router";
import type { Sess } from "../../lib/store";

export async function fork(
  id: string,
  at: number,
  start: (id: string, at: number) => Promise<Sess> = forkSession,
  open: (s: string) => unknown = (s: string) => go({ name: "session", id: s }),
): Promise<Sess | undefined> {
  try {
    const s = await start(id, at);
    open(s.id);
    return s;
  } catch (e) {
    void notify("Could not fork: " + (e instanceof Error ? e.message : String(e)));
  }
}
