// Missing is the center of a session link the store does not know (yet).
import { Button } from "@zovaris/sephiro/button";
import { EmptyState } from "@zovaris/sephiro/empty-state";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/empty-state.css";
import { go } from "../../lib/router";

export default function Missing({ loaded }: { loaded: boolean }) {
  return (
    <EmptyState
      className="empty"
      title={loaded ? "No such session" : "Loading…"}
      action={loaded ? <Button onClick={() => go({ name: "new" })}>New session</Button> : undefined}
    />
  );
}
