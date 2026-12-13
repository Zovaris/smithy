// /cut, loaded on first use (ADR 0011): the daemon starts a session from the open one's compact
// summary (making one first when there is none) and the web opens it. The old session keeps its
// history and links to the new one.
import { cutSession } from "../../lib/actions";
import { notify } from "../../lib/notify";
import { go } from "../../lib/router";
import type { Sess } from "../../lib/store";

export async function cut(
  id: string,
  start: (id: string) => Promise<Sess> = cutSession,
  open: (s: string) => unknown = (s: string) => go({ name: "session", id: s }),
): Promise<Sess | undefined> {
  try {
    const s = await start(id);
    open(s.id);
    return s;
  } catch (e) {
    void notify("Could not cut: " + (e instanceof Error ? e.message : String(e)));
  }
}
