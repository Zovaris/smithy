// The one question about keeping pull requests green: asked the first time a session has one while
// nobody looks after them. Either answer is kept, the same one the terminal reads.
import { useEffect, useState } from "preact/hooks";
import { Btn, I } from "../../kit/kit";
import { loadSettings, setSetting } from "../../lib/actions";
import { fails } from "../../lib/notify";
import { OFFERED, setTend, shouldOffer, useServices } from "../../lib/services";

export default function Offer({ pr }: { pr?: number }) {
  const s = useServices();
  const [offered, setOffered] = useState<string | undefined>("true");
  useEffect(() => {
    if (pr == null) return;
    loadSettings().then(
      (st) => setOffered(st.settings.find((r) => r.key === OFFERED)?.value ?? ""),
      () => {},
    );
  }, [pr]);
  if (!shouldOffer(s, pr != null, offered)) return null;
  const answer = async (yes: boolean) => {
    setOffered("true");
    try {
      if (yes) await setTend("fix");
      await setSetting(OFFERED, "true");
    } catch (e) {
      fails("Could not change it")(e);
    }
  };
  return (
    <div class="cm-line" role="status">
      <I n="merge" z={15} />
      <span>Fix what fails on pull request {pr} by itself?</span>
      <span class="sp" />
      <Btn s i="check" on={() => void answer(true)}>
        Yes, fix it
      </Btn>
      <Btn s k="g" i="x" label="No" on={() => void answer(false)} />
    </div>
  );
}
