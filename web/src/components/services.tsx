import { Button } from "@zovaris/sephiro/button";
import { SegmentedControl } from "@zovaris/sephiro/segmented-control";
import { Toggle } from "@zovaris/sephiro/toggle";
import { Popover } from "@zovaris/sephiro/popover";
import "@zovaris/sephiro/css/popover.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/segmented-control.css";
import "@zovaris/sephiro/css/toggle.css";
import "./services.css";
import { useEffect, useState } from "preact/hooks";
import { loadSettings, setSetting } from "../lib/actions";
import { notify } from "../lib/notify";
import { lazy, Suspense } from "preact/compat";
import { OFFERED, setAuto, setTend, shouldOffer, TEND_MODES, type TendMode, useServices } from "../lib/services";

const CloseGuard = lazy(() => import("./closeguard"));
const fail = (x: unknown) => void notify("error: " + (x instanceof Error ? x.message : String(x)));
const modes = TEND_MODES.map((m) => ({ value: m, label: m }));

// ServiceSwitches is the auto switch and the tend off/watch/fix control. Settings shows them as
// two rows (wide); the header folds them into one button whose popover holds the same pair.
// Nothing renders when the daemon lacks them.
export function ServiceSwitches({ wide = false }: { wide?: boolean }) {
  const s = useServices();
  const guard = wide ? null : <Suspense fallback={null}><CloseGuard /></Suspense>;
  if (!s) return guard;
  const auto = s.auto.enabled;
  const pair = (
    <div class={"svc" + (wide ? " wide" : " stack")} role="group" aria-label="Background services">
      <span class="svc-chip" title={auto ? `auto on: ${s.auto.running} running, up to ${s.auto.max_per_day} a day` : "auto off: nothing starts on its own"}>
        <Toggle size="sm" label="Auto" checked={auto} onCheckedChange={(on) => setAuto(on).catch(fail)} />
        <span class={auto ? "" : "t3"}>auto {auto ? (s.auto.running ? `· ${s.auto.running}` : "on") : "off"}</span>
      </span>
      <span class="svc-chip" title={`tend ${s.tend.mode}: ${s.tend.prs} PR${s.tend.prs === 1 ? "" : "s"} followed`}>
        <span class={s.tend.mode === "off" ? "t3" : ""}>tend</span>
        <SegmentedControl ariaLabel="Tend" size="sm" value={s.tend.mode} onValueChange={(m) => setTend(m as TendMode).catch(fail)} options={modes} />
      </span>
    </div>
  );
  if (wide) return pair;
  const on = auto || s.tend.mode !== "off";
  return (
    <>{guard}<Popover className="svc-pop" placement="end" ariaLabel="Background services"
      trigger={<span class={"svc-btn" + (on ? " on" : "")} title="Background services: auto and tend">
        <span class="svc-dot" />{"auto " + (auto ? "on" : "off") + " · tend " + s.tend.mode}</span>}>
      {pair}
      <p class="svc-note t3">auto starts sessions on its own; tend watches or fixes your open PRs.</p>
    </Popover></>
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

