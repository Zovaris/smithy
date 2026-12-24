// Notifications: this device (the browser's or the desktop app's), sounds, and what smithy tells you about.
import type { ComponentType } from "preact";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { Box, Switch } from "../../kit/kit";
import type { Settings } from "../../lib/actions";
import { isDesktop } from "../../lib/homeart";
import { type PushState, pushState, turnOff, turnOn } from "../../lib/push";
import { desktopNotify } from "../../lib/servers";
import { partsOf } from "../../lib/settingsnav";
import { ConfigBoxes, type Ctx } from "./config";
import { failed, say, SRow, why } from "./parts";

// The Sounds group is sounds.tsx beside this file (export default function Sounds): it shows here as
// soon as the file is there.
const found = import.meta.glob<{ default: ComponentType }>("./sounds.tsx");
const Sounds = found["./sounds.tsx"] && lazy(found["./sounds.tsx"]);

const PUSH_HINT: Record<PushState, string> = {
  unsupported:
    "Not available here: browser alerts need an https address; on iPhone and iPad, add smithy to the Home Screen first.",
  denied: "Notifications are blocked for this site. Allow them in the browser's site settings, then turn this on.",
  off: "Decisions, ready PRs and blocked work reach this device even with the tab closed. Only the title is sent.",
  on: "This device gets this server's notifications. Run smithy push list to see every device that does.",
};

function Device() {
  const d = desktopNotify(window as Parameters<typeof desktopNotify>[0]);
  const [on, setOn] = useState<boolean | null>(null);
  const [push, setPush] = useState<PushState | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => void d?.get().then(setOn, () => setOn(true)), []);
  useEffect(() => {
    if (!isDesktop(window)) void pushState().then(setPush, () => setPush("unsupported"));
  }, []);
  const flip = (v: boolean) => d!.set(v).then(() => setOn(v), failed("Could not change desktop notifications"));
  const subscribe = async (v: boolean) => {
    setBusy(true);
    try {
      const s = await (v ? turnOn() : turnOff());
      setPush(s);
      if (s !== "on" && s !== "off") say("Warning: notifications blocked");
    } catch (x) {
      say("error: " + why(x));
    }
    setBusy(false);
  };
  const blocked = push === "unsupported" || push === "denied";
  if (on === null && !push) return null;
  return (
    <Box t="This device">
      <div id="set-device">
        {d && on !== null && (
          <SRow
            t="Desktop notifications"
            d="A session done or failed and a decision waiting show as system notices while this window is in the background."
          >
            <Switch label="Desktop notifications" on={on} set={(v) => void flip(v)} />
          </SRow>
        )}
        {push && (
          <SRow t="Notify this device" d={PUSH_HINT[push]}>
            {blocked || busy ? (
              <span class="badge">{busy ? "one moment" : "not available"}</span>
            ) : (
              <Switch label="Notify this device" on={push === "on"} set={(v) => void subscribe(v)} />
            )}
          </SRow>
        )}
      </div>
    </Box>
  );
}

export default function Notifications({ st, ctx, open }: { st: Settings; ctx: Ctx; open?: boolean }) {
  return (
    <>
      <Device />
      {Sounds && (
        <Suspense fallback={null}>
          <Sounds />
        </Suspense>
      )}
      <ConfigBoxes parts={partsOf("notifications", st.settings)} ctx={ctx} open={open} />
    </>
  );
}
