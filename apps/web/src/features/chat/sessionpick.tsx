import type { JSX } from "preact";
import { Popover } from "@zovaris/sephiro/popover";
import "@zovaris/sephiro/css/popover.css";
import { useState } from "preact/hooks";
import { setSessionModel } from "../../lib/actions";
import { notify } from "../../lib/notify";
import { effortMax, effortOptions, modelEditable } from "../../lib/parity";
import type { Sess } from "../../lib/store";
import { ModelMenu } from "./modelmenu";

// SessionPick is /model and /effort: a popover on the composer's agent chip with the open
// session's model and effort for its next turns. A pick applies at once. An API session's model
// is part of its agent, so only effort can change there.
export default function SessionPick({
  s,
  open,
  onOpen,
  onTop,
  trigger,
}: {
  s: Sess;
  open: boolean;
  onOpen: (o: boolean) => void;
  onTop?: () => void;
  trigger: JSX.Element;
}) {
  const [model, setModel] = useState(s.model ?? "");
  const [effort, setEffort] = useState(s.effort ?? "");
  const efforts = effortOptions(s.agent);
  const save = (m: string, e: string) => {
    setModel(m);
    setEffort(e);
    setSessionModel(s.id, m, efforts.length ? e : "").then(
      () => efforts.length && e === effortMax() && e !== effort && onTop?.(),
      (x) => void notify(String((x as Error).message ?? x)),
    );
  };
  return (
    <Popover
      className="sess-pick"
      ariaLabel="Model and effort"
      placement="start"
      open={open}
      onOpenChange={onOpen}
      asChild
      trigger={trigger}
    >
      {modelEditable(s.agent) ? (
        <ModelMenu
          agent={s.agent.replace(/^acp:/, "")}
          model={model}
          efforts={efforts}
          effort={effort}
          onModel={(m) => (save(m, effort), onOpen(false))}
          onEffort={(e) => save(model, e)}
        />
      ) : (
        <p class="t3 small">An API session's model is part of its agent.</p>
      )}
    </Popover>
  );
}
