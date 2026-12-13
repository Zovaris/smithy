import { Button } from "@zovaris/sephiro/button";
import { SegmentedControl } from "@zovaris/sephiro/segmented-control";
import { Toggle } from "@zovaris/sephiro/toggle";
import { Popover } from "@zovaris/sephiro/popover";
import "@zovaris/sephiro/css/popover.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/segmented-control.css";
import "@zovaris/sephiro/css/toggle.css";
import "./switch.css";
import "./services.css";
import { useEffect, useState } from "preact/hooks";
import { loadSettings, setSetting } from "../lib/actions";
import { notify } from "../lib/notify";
import { lazy, Suspense } from "preact/compat";
import { I } from "./icons";
import {
  OFFERED,
  serviceLabel,
  setAuto,
  setTend,
  shouldOffer,
  TEND_MODES,
  type TendMode,
  useServices,
} from "../lib/services";

const CloseGuard = lazy(() => import("./closeguard"));
const fail = (x: unknown) => void notify("error: " + (x instanceof Error ? x.message : String(x)));
const modes = TEND_MODES.map((m) => ({ value: m, label: m }));

// ServiceSwitches is the auto switch and the tend off/watch/fix control. Settings shows them as
// two rows (wide); the header folds them into one button whose popover holds the same pair.
// Nothing renders when the daemon lacks them.
export function ServiceSwitches({ wide = false }: { wide?: boolean }) {
  const s = useServices();
  const guard = wide ? null : (
    <Suspense fallback={null}>
      <CloseGuard />
    </Suspense>
  );
  if (!s) return guard;
  const auto = s.auto.enabled;
  const pair = (
    <div class={"svc" + (wide ? " wide" : " stack")} role="group" aria-label="Background services">
      <span
        class="svc-chip"
        title={
          auto
            ? `auto on: ${s.auto.running} running, up to ${s.auto.max_per_day} a day`
            : "auto off: nothing starts on its own"
        }
      >
        <Toggle size="sm" label="Auto" checked={auto} onCheckedChange={(on) => setAuto(on).catch(fail)} />
        <span class={auto ? "" : "t3"}>auto {auto ? (s.auto.running ? `· ${s.auto.running}` : "on") : "off"}</span>
      </span>
      <span class="svc-chip" title={`tend ${s.tend.mode}: ${s.tend.prs} PR${s.tend.prs === 1 ? "" : "s"} followed`}>
        <span class={s.tend.mode === "off" ? "t3" : ""}>tend</span>
        <SegmentedControl
          ariaLabel="Tend"
          size="sm"
          value={s.tend.mode}
          onValueChange={(m) => setTend(m as TendMode).catch(fail)}
          options={modes}
        />
      </span>
    </div>
  );
  if (wide) return pair;
  const on = auto || s.tend.mode !== "off";
  return (
    <>
      {guard}
      <Popover
        className="svc-pop"
        placement="end"
        ariaLabel="Background services"
        trigger={
          <span class={"svc-btn" + (on ? " on" : "")} title="Background services: auto and tend">
            <I n="bolt" sm />
            <span class="svc-dot" aria-hidden="true" />
            {serviceLabel(auto, s.tend.mode as TendMode)}
          </span>
        }
      >
        <ServiceMenu auto={auto} mode={s.tend.mode as TendMode} running={s.auto.running} />
      </Popover>
    </>
  );
}

// TendButton is the side panel's compact tend control: the mode, opening the header's menu.
export function TendButton() {
  const s = useServices();
  if (!s) return null;
  const mode = s.tend.mode as TendMode;
  return (
    <Popover
      className="svc-pop"
      placement="end"
      ariaLabel="Background services"
      trigger={
        <span class="svc-btn tend-btn" title="Tend: what smithy does with open PRs">
          {mode[0].toUpperCase() + mode.slice(1)}
          <svg class="i sm" viewBox="0 0 24 24" aria-hidden="true">
            <path d="m6 9 6 6 6-6" />
          </svg>
        </span>
      }
    >
      <ServiceMenu auto={s.auto.enabled} mode={mode} running={s.auto.running} />
    </Popover>
  );
}

const TEND_ROWS: { mode: TendMode; title: string; desc: string }[] = [
  { mode: "off", title: "Off", desc: "Leave open PRs alone" },
  { mode: "watch", title: "Watch", desc: "Report red CI and review comments" },
  { mode: "fix", title: "Fix", desc: "Fix red CI, conflicts and comments" },
];

// Up and Down move between the menu's rows, Home and End jump to its ends; the Popover closes on Esc.
// focusIn puts the keyboard on the checked tend mode (else the first row) when the menu opens: the
// auto row is a checkbox and may be checked too, so only a radio row counts. The popover has put
// focus on its first row by then, so this moves it on regardless.
const focusIn = (el: HTMLElement | null) =>
  void (
    el &&
    setTimeout(
      () =>
        (
          el.querySelector<HTMLElement>("[role=menuitemradio][aria-checked=true]") ??
          el.querySelector<HTMLElement>("[role^=menuitem]")
        )?.focus(),
      60,
    )
  );

function rove(e: KeyboardEvent) {
  const rows = [...(e.currentTarget as HTMLElement).querySelectorAll<HTMLElement>("[role^=menuitem]")];
  const i = rows.indexOf(document.activeElement as HTMLElement);
  const to =
    e.key === "ArrowDown"
      ? (i + 1) % rows.length
      : e.key === "ArrowUp"
        ? (i - 1 + rows.length) % rows.length
        : e.key === "Home"
          ? 0
          : e.key === "End"
            ? rows.length - 1
            : -1;
  if (to < 0) return;
  e.preventDefault();
  rows[to].focus();
}

// ServiceMenu is the header popover: the auto switch row, then tend's three modes as checkable rows.
function ServiceMenu({ auto, mode, running }: { auto: boolean; mode: TendMode; running: number }) {
  return (
    <div class="svc-menu" role="menu" aria-label="Background services" onKeyDown={rove} ref={focusIn}>
      <div class="svc-h" aria-hidden="true">
        Auto
      </div>
      <button
        type="button"
        class="svc-row"
        role="menuitemcheckbox"
        aria-checked={auto}
        onClick={() => setAuto(!auto).catch(fail)}
      >
        <span class="svc-tx">
          <span>Start sessions on their own</span>
          <span class="svc-d">
            {auto ? (running ? `${running} running now` : "On: picks up new work") : "Off: nothing starts unasked"}
          </span>
        </span>
        <span class={"svc-sw" + (auto ? " on" : "")} aria-hidden="true" />
      </button>
      <hr class="svc-hr" />
      <div class="svc-h" aria-hidden="true">
        Tend PRs
      </div>
      {TEND_ROWS.map((r) => (
        <button
          type="button"
          key={r.mode}
          class="svc-row"
          role="menuitemradio"
          aria-checked={mode === r.mode}
          onClick={() => mode !== r.mode && setTend(r.mode).catch(fail)}
        >
          <span class="svc-tx">
            <span>{r.title}</span>
            <span class="svc-d">{r.desc}</span>
          </span>
          <svg class="svc-ck" viewBox="0 0 24 24" aria-hidden="true">
            <path d="M5 12.5l4.5 4.5L19 7.5" />
          </svg>
        </button>
      ))}
    </div>
  );
}

// TendOffer asks once, the first time a session has a PR while tend is off, whether tend should
// fix it. Either answer sets tend.offered, the same key the TUI reads, so it is never asked again.
export function TendOffer({ pr }: { pr?: number }) {
  const hasPR = pr != null;
  const s = useServices();
  const [offered, setOffered] = useState<string | undefined>("true");
  useEffect(() => {
    if (hasPR)
      loadSettings().then(
        (st) => setOffered(st.settings.find((r) => r.key === OFFERED)?.value ?? ""),
        () => {},
      );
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
    <div class="note" role="status">
      <span class="t">This session opened PR #{pr}. Let tend fix red CI, conflicts and review comments?</span>
      <Button variant="secondary" size="sm" onClick={() => answer(true)}>
        Let tend fix it
      </Button>
      <Button size="sm" variant="quiet" onClick={() => answer(false)}>
        Dismiss
      </Button>
    </div>
  );
}
