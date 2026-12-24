// What you see while the machine does not answer: smithy sleeps and it keeps trying by itself.
import { useEffect, useState } from "preact/hooks";
import { Btn, Face } from "../kit/kit";
import { sock } from "../lib/live";
import { host } from "./host";

/** Cold stands where the composer is in a chat, and under the bar on a page. */
export function Cold() {
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (!busy) return;
    const t = setTimeout(() => setBusy(false), 1500);
    return () => clearTimeout(t);
  }, [busy]);
  return (
    <div class="coldb" role="status">
      <Face n="smithy" z={38} mood="off" />
      <div class="tx">
        <b>{host()} is not answering</b>
        <span class="d">What was running keeps going. Trying again by itself</span>
      </div>
      <Btn
        s
        i="turn"
        load={busy}
        on={() => {
          setBusy(true);
          sock?.now();
        }}
      >
        {busy ? "Trying" : "Try now"}
      </Btn>
    </div>
  );
}
