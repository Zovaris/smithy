import { useEffect, useState } from "preact/hooks";
import { closeWarning, useCloseGuard } from "../lib/closing";
import { getJSON } from "../lib/client";
import { useLive } from "../lib/live";
import { sessions } from "../lib/store";

// CloseGuard is the header badge and the leave-page confirm while this tab is a client of an
// attached daemon with sessions working: closing it does not stop them, the daemon exits after.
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
  const warn = closeWarning(
    mode,
    sessions(l.store).filter((x) => x.status === "working" || x.status === "needs_you").length,
  );
  useCloseGuard(warn);
  return warn ? (
    <span class="tag close-warn" role="status" title={warn} style="flex-shrink:1;color:var(--t-wait-text)">
      <span>{warn}</span>
    </span>
  ) : null;
}
