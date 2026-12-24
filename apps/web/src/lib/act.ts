// Runs a smithy command (/model, /tend…) from the composer or the palette. The code of the commands
// loads on first use. An open chat runs them on itself: it leaves its own runner in pane.
import type { Info } from "../components/info";
import type { Ctx } from "../features/chat/slash";
import { showBeside } from "./chatstate";
import type { Detail } from "./detail";
import { live } from "./live";
import { notify, notifyError } from "./notify";
import { pref, setPref } from "./prefs";
import { open } from "./store";

export const pane: { run?: (name: string, arg?: string) => void } = {};
export const INFO = "smithy:info";

export const act = (name: string, arg: string, of: Partial<Ctx>): void =>
  void import("../features/chat/slash").then(
    (m) => {
      const { store } = live();
      m.run(name, arg, {
        pend: open(store),
        log: store.log,
        detail: pref("detail", "expandable") as Detail,
        setDetail: (d) => setPref("detail", d),
        setNote: (t) => void (t && notify(t)),
        setInfo: (i: Info) => dispatchEvent(new CustomEvent(INFO, { detail: i })),
        setPick: () => {},
        show: showBeside,
        shimmer: () => {},
        openContext: () => showBeside("Context"),
        ...of,
      });
    },
    () => void notifyError(`/${name} did not load`, "The machine does not answer. Try again in a moment"),
  );
