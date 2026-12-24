// CloseGuard asks before the tab closes, and says so in the bar, while this is a client of an
// attached daemon with sessions working: closing does not stop them, the daemon exits after.
import { createPortal } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { closeWarning, useCloseGuard } from "../lib/closing";
import { getJSON } from "../lib/client";
import { useLive } from "../lib/live";
import { sessions } from "../lib/store";
import "./closeguard.css";

export default function CloseGuard() {
  const l = useLive();
  const [mode, setMode] = useState("");
  useEffect(
    () =>
      void getJSON<{ mode?: string }>("/v1/state").then(
        (x) => setMode(x?.mode ?? ""),
        () => {},
      ),
    [],
  );
  const n = sessions(l.store).filter((x) => x.status === "working" || x.status === "needs_you").length;
  const warn = closeWarning(mode, n);
  useCloseGuard(warn);
  const bar = warn ? document.querySelector(".bar .l") : null;
  return bar
    ? createPortal(
        <span class="badge wait cg-note" role="status" title={warn}>
          {n} {n === 1 ? "keeps" : "keep"} running after you close
        </span>,
        bar,
      )
    : null;
}
