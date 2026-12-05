import { Button } from "@zovaris/sephiro/button";
import { SegmentedControl } from "@zovaris/sephiro/segmented-control";
import { Toggle } from "@zovaris/sephiro/toggle";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/segmented-control.css";
import "@zovaris/sephiro/css/toggle.css";
import { useEffect, useState } from "preact/hooks";
import { loadSettings, setSetting } from "../lib/actions";
import { notify } from "../lib/notify";
import { closeWarning, useCloseGuard } from "../lib/closing";
import { useLive } from "../lib/live";
import { sessions } from "../lib/store";
import { OFFERED, setAuto, setTend, shouldOffer, TEND_MODES, type TendMode, useServices } from "../lib/services";

const fail = (x: unknown) => void notify("error: " + (x instanceof Error ? x.message : String(x)));
const modes = TEND_MODES.map((m) => ({ value: m, label: m }));

// ServiceSwitches is the auto switch and the tend off/watch/fix control, each as a chip with its
// state; the header and Settings show the same pair. Nothing renders when the daemon lacks them.
export function ServiceSwitches({ wide = false }: { wide?: boolean }) {
  const s = useServices();
  const guard = wide ? null : <CloseGuard />;
  if (!s) return guard;
  const auto = s.auto.enabled;
  return (
    <>{guard}<div class={"svc" + (wide ? " wide" : "")} role="group" aria-label="Background services">
      <span class="svc-chip" title={auto ? `auto on: ${s.auto.running} running, up to ${s.auto.max_per_day} a day` : "auto off: nothing starts on its own"}>
        <Toggle size="sm" label="Auto" checked={auto} onCheckedChange={(on) => setAuto(on).catch(fail)} />
        <span class={auto ? "" : "t3"}>auto {auto ? (s.auto.running ? `· ${s.auto.running}` : "on") : "off"}</span>
      </span>
      <span class="svc-chip" title={`tend ${s.tend.mode}: ${s.tend.prs} PR${s.tend.prs === 1 ? "" : "s"} followed`}>
        <span class={s.tend.mode === "off" ? "t3" : ""}>tend</span>
        <SegmentedControl ariaLabel="Tend" size="sm" value={s.tend.mode} onValueChange={(m) => setTend(m as TendMode).catch(fail)} options={modes} />
      </span>
    </div></>
  );
}

// TendOffer asks once, the first time a session has a PR while tend is off, whether tend should
// fix it. Either answer sets tend.offered, the same key the TUI reads, so it is never asked again.
export function TendOffer({ hasPR }: { hasPR: boolean }) {
  const s = useServices();
  const [offered, setOffered] = useState<string | undefined>("true");
  useEffect(() => {
    if (hasPR) loadSettings().then((st) => setOffered(st.settings.find((r) => r.key === OFFERED)?.value ?? ""), () => {});
  }, [hasPR]);
  if (!shouldOffer(s, hasPR, offered)) return null;
  const answer = async (yes: boolean) => {
    setOffered("true");
    try {
      if (yes) await setTend("fix");
      await setSetting(OFFERED, "true");
    } catch (x) {
      fail(x);
    }
  };
  return (
    <div class="tend-offer" role="status">
      <span>This session opened a PR. Let tend fix red CI, conflicts and review comments on it?</span>
      <span class="sp" />
      <Button size="sm" variant="primary" onClick={() => answer(true)}>Set tend to fix</Button>
      <Button size="sm" variant="quiet" onClick={() => answer(false)}>No</Button>
    </div>
  );
}

// CloseGuard is the header badge and the leave-page confirm while this tab is a client of an
// attached daemon with sessions working: closing it does not stop them, the daemon exits after.
export function CloseGuard() {
  const l = useLive();
  const warn = closeWarning(l.mode, sessions(l.store).filter((x) => x.status === "working" || x.status === "needs_you").length);
  useCloseGuard(warn);
  return warn ? <span class="tag close-warn" role="status" title={warn}><span>{warn}</span></span> : null;
}
