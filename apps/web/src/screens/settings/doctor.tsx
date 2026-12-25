// Doctor: smithy doctor on the daemon's machine, what to fix first.
import { useEffect, useRef, useState } from "preact/hooks";
import { Box, Btn, Fold, I, Row } from "../../kit/kit";
import { runDoctor } from "../../lib/actions";
import { type DoctorRow, doctorRows, isBusy } from "../../lib/doctor";
import { copy, why } from "./parts";
import { Failed } from "../failed";

const line = (r: DoctorRow, i: number) => (
  <Row
    key={r.level + i}
    cls="set-check"
    lead={
      <span class={"tick" + (r.level === "ok" ? " done" : r.level === "info" ? "" : " " + r.level)}>
        <I n={r.level === "ok" ? "check" : r.level === "info" ? "info" : "warn"} z={15} />
      </span>
    }
    t={r.text}
    d={r.fix && <span class={r.cmd ? "set-wrap set-mono" : "set-wrap"}>{r.fix}</span>}
    right={
      r.cmd ? (
        <Btn i="copy" label="Copy the command" on={() => copy(r.cmd!, "Command copied")}>
          Copy
        </Btn>
      ) : undefined
    }
  />
);

export default function Doctor() {
  const [doc, setDoc] = useState<string[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [passed, setPassed] = useState(false);
  const [other, setOther] = useState(false);
  const [err, setErr] = useState("");
  const again = useRef(0);
  const gone = useRef(false);
  const run = async () => {
    setBusy(true);
    await runDoctor().then(
      (r) => (setDoc(r.lines), setErr(""), setOther(false), setBusy(false)),
      (x) => {
        if (gone.current) return;
        // Another window started the checks: wait for them, then ask.
        setOther(isBusy(x));
        if (isBusy(x)) again.current = window.setTimeout(run, 2000);
        else (setErr(why(x)), setBusy(false));
      },
    );
  };
  useEffect(() => (void run(), () => ((gone.current = true), clearTimeout(again.current))), []);
  const rows = doc ? doctorRows(doc) : [];
  const bad = rows.filter((r) => r.level === "fail" || r.level === "warn");
  const info = rows.filter((r) => r.level === "info");
  const ok = rows.filter((r) => r.level === "ok");
  const title = other
    ? "Already checking"
    : !doc
      ? "Running the checks"
      : bad.length
        ? `${bad.length} ${bad.length === 1 ? "thing" : "things"} to fix`
        : "Everything is in place";
  if (err)
    return (
      <div id="set-doctor">
        <Failed did="run" what="the checks" err={err} again={() => (setErr(""), setDoc(null), void run())} />
      </div>
    );
  return (
    <div id="set-doctor">
      <div class={"doc2" + (doc && !bad.length ? " ok" : "")}>
        <span class="em">
          <I n={doc && !bad.length ? "check" : doc ? "warn" : "pulse"} z={24} />
        </span>
        <div class="tx">
          <b>{title}</b>
          <span class="d">
            {other
              ? "Another window started the checks. They show here when they end."
              : doc
                ? `${ok.length} checks passed`
                : "On the daemon's machine"}
          </span>
        </div>
        <Btn k="g" i="copy" off={!doc} on={() => copy(doc!.join("\n"), "Doctor output copied")}>
          Copy as text
        </Btn>
        <Btn i="turn" load={busy} on={() => void run()}>
          Check again
        </Btn>
      </div>
      {bad.length > 0 && <Box t="To fix">{bad.map(line)}</Box>}
      {info.length > 0 && <Box t="State">{info.map(line)}</Box>}
      {ok.length > 0 && (
        <>
          <button type="button" class="btn g adv" aria-expanded={passed} onClick={() => setPassed(!passed)}>
            <I n="chev" z={15} />
            {passed ? "Hide the passed checks" : `Show ${ok.length} passed checks`}
          </button>
          <Fold open={passed}>
            <Box>{ok.map(line)}</Box>
          </Fold>
        </>
      )}
    </div>
  );
}
