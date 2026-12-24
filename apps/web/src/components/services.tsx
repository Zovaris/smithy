// What the chat shows of the background services (lib/services): tend's mode in the side panel, and
// the one-time offer to let tend fix a new PR.
import { useEffect, useState } from "preact/hooks";
import { Btn, Select } from "../kit/kit";
import { loadSettings, setSetting } from "../lib/actions";
import { notify } from "../lib/notify";
import { OFFERED, setTend, shouldOffer, type TendMode, useServices } from "../lib/services";
import "./services.css";

const fail = (x: unknown) => void notify("error: " + (x instanceof Error ? x.message : String(x)));

const MODES: [TendMode, string, string][] = [
  ["off", "Off", "Leave open PRs alone"],
  ["watch", "Watch", "Report red CI and review comments"],
  ["fix", "Fix", "Fix red CI, conflicts and comments"],
];

// TendButton is the side panel's tend control; nothing when the daemon has no services.
export function TendButton() {
  const s = useServices();
  if (!s) return null;
  return (
    <Select
      label="Tend: what smithy does with open PRs"
      v={MODES.find((m) => m[0] === s.tend.mode)?.[1] ?? "Off"}
      of={MODES.map((m) => [m[1], m[2]])}
      set={(t) => void setTend(MODES.find((m) => m[1] === t)![0]).catch(fail)}
      w={270}
    />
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
    <div class="svc-offer" role="status">
      <span>This session opened PR #{pr}. Let tend fix red CI, conflicts and review comments?</span>
      <Btn s on={() => void answer(true)}>
        Let tend fix it
      </Btn>
      <Btn s k="g" on={() => void answer(false)}>
        Dismiss
      </Btn>
    </div>
  );
}
